import { app, BrowserWindow, ipcMain, Tray, Menu, nativeImage, Notification, powerMonitor } from 'electron';
import { spawn, ChildProcess, exec, execSync } from 'child_process';
import path from 'path';
import os from 'os';
import fs from 'fs';
import net from 'net';
import { promisify } from 'util';
import { initAutoUpdater } from './auto-updater';

const execAsync = promisify(exec);

// 扩展App类型
declare global {
  namespace Electron {
    interface App {
      isQuiting: boolean;
    }
  }
}

let mainWindow: BrowserWindow | null = null;
let tray: Tray | null = null;
let backendProcess: ChildProcess | null = null;
let isConnected: boolean = false;
let currentServerName: string = '';
let lastConnectionErrorMessage: string = '';
// 关闭到托盘：true=点击X最小化到托盘，false=直接退出
let closeToTray: boolean = true;
// 是否由本应用设置了系统代理（用于启动时清理残留判断）
let didSetSystemProxy: boolean = false;
// 最后一次系统代理配置值（断开恢复用）
let lastProxyPort: number = 7890;
let lastProxyType: 'http' | 'socks5' = 'http';
// 清理互斥锁，避免重复并发清理
let cleanupRunning: boolean = false;

const isDev = !app.isPackaged;

(app as any).isQuiting = false;

function createWindow() {
  // Hide the top menu bar in packaged builds; keep it in dev for easier debugging
  if (!isDev) {
    Menu.setApplicationMenu(null);
  }

  // Resolve renderer index.html path:
  //   Dev layout:    <project>/dist/main/index.js  →  ../renderer/index.html
  //   Packaged:      app/resources/app/index.js     →  ./index.html (flat layout)
  const htmlInDev = path.join(__dirname, '../renderer/index.html');
  const htmlPackaged = path.join(__dirname, 'index.html');
  const rendererHtml = fs.existsSync(htmlPackaged) ? htmlPackaged : htmlInDev;

  // Resolve window icon: try packaged first (icon.png next to index.js), fall back to dev path
  const iconInDev = path.join(__dirname, '../renderer/public/icon.png');
  const iconPackaged = path.join(__dirname, 'icon.png');
  const windowIcon = fs.existsSync(iconPackaged) ? iconPackaged : iconInDev;

  mainWindow = new BrowserWindow({
    width: 1200,
    height: 800,
    minWidth: 900,
    minHeight: 600,
    frame: true,
    titleBarStyle: 'default',
    backgroundColor: '#1a1a2e',
    webPreferences: {
      nodeIntegration: false,
      contextIsolation: true,
      preload: path.join(__dirname, 'preload.js'),
    },
    icon: fs.existsSync(windowIcon) ? windowIcon : undefined,
  });

  if (isDev) {
    mainWindow.loadURL('http://localhost:5173');
    mainWindow.webContents.openDevTools();
  } else {
    mainWindow.loadFile(rendererHtml);
  }

  mainWindow.on('close', (event) => {
    if (closeToTray && !(app as any).isQuiting) {
      // Minimize to tray instead of exiting
      event.preventDefault();
      mainWindow?.hide();
    }
    // When closeToTray=false or quit is requested via tray menu, exit normally
  });

  mainWindow.on('closed', () => {
    mainWindow = null;
  });
}

function updateTrayMenu() {
  if (!tray) return;
  const contextMenu = Menu.buildFromTemplate([
    {
      label: 'Show Window',
      click: () => {
        mainWindow?.show();
      },
    },
    {
      label: isConnected ? `Status: Connected (${currentServerName})` : 'Status: Disconnected',
      enabled: false,
    },
    { type: 'separator' },
    {
      label: 'Quit',
      click: () => {
        (app as any).isQuiting = true;
        stopBackend();
        app.quit();
      },
    },
  ]);
  tray.setContextMenu(contextMenu);
  const base = 'Aldux Proxy';
  let tip: string;
  if (isConnected) {
    tip = `${base} - Connected${currentServerName ? ` to ${currentServerName}` : ''}`;
  } else if (lastConnectionErrorMessage) {
    // Keep tray tooltip compact — Windows tooltip has a soft limit of ~128 chars
    const clipped = lastConnectionErrorMessage.length > 96
      ? lastConnectionErrorMessage.slice(0, 96) + '...'
      : lastConnectionErrorMessage;
    tip = `${base} - Disconnected (Last error: ${clipped})`;
  } else {
    tip = `${base} - Disconnected`;
  }
  tray.setToolTip(tip);
}

function createTray() {
  let trayIcon: Electron.NativeImage;

  // Try packaged icon first (flat layout), fall back to dev layout
  const iconPackaged = path.join(__dirname, 'icon.png');
  const iconInDev = path.join(__dirname, '../renderer/public/icon.png');
  const trayIconPackagedSmall = path.join(__dirname, 'tray-icon.png');
  const trayIconDevSmall = path.join(__dirname, '../renderer/public/tray-icon.png');

  let iconPath = '';
  let traySize = 16;
  if (fs.existsSync(trayIconPackagedSmall)) {
    iconPath = trayIconPackagedSmall;
  } else if (fs.existsSync(trayIconDevSmall)) {
    iconPath = trayIconDevSmall;
  } else if (fs.existsSync(iconPackaged)) {
    iconPath = iconPackaged;
    traySize = 32;
  } else if (fs.existsSync(iconInDev)) {
    iconPath = iconInDev;
    traySize = 32;
  }

  if (iconPath) {
    trayIcon = nativeImage.createFromPath(iconPath).resize({ width: traySize, height: traySize });
  } else {
    // Build a simple default icon: 16x16 solid blue square
    trayIcon = nativeImage.createEmpty();
    const size = 16;
    const buffer = Buffer.alloc(size * size * 4);

    for (let i = 0; i < size * size; i++) {
      // RGBA, blue
      buffer[i * 4] = 66;     // R
      buffer[i * 4 + 1] = 133;  // G
      buffer[i * 4 + 2] = 244;  // B
      buffer[i * 4 + 3] = 255;  // A
    }

    trayIcon = nativeImage.createFromBuffer(buffer, { width: size, height: size });
  }
  
  tray = new Tray(trayIcon);
  updateTrayMenu();
  
  tray.on('click', () => {
    if (mainWindow?.isVisible()) {
      mainWindow.hide();
    } else {
      mainWindow?.show();
    }
  });
}

const DEFAULT_BACKEND_PORT = 18080;
const MAX_RETRY = 3;
const RETRY_DELAY = 2000;

// Config persisted in userData/config.json. Currently holds the backend API port.
interface BackendConfig {
  backendPort: number;
}

let backendPort: number = DEFAULT_BACKEND_PORT;

function getConfigPath(): string {
  return path.join(app.getPath('userData'), 'config.json');
}

function loadBackendConfig(): BackendConfig {
  try {
    const cfgPath = getConfigPath();
    if (fs.existsSync(cfgPath)) {
      const raw = fs.readFileSync(cfgPath, 'utf8');
      const parsed = JSON.parse(raw);
      if (typeof parsed.backendPort === 'number' && parsed.backendPort > 0 && parsed.backendPort < 65536) {
        return { backendPort: parsed.backendPort };
      }
    }
  } catch (e) {
    console.warn('[Config] Failed to load backend config:', e);
  }
  return { backendPort: DEFAULT_BACKEND_PORT };
}

function saveBackendConfig(cfg: BackendConfig): void {
  try {
    const cfgPath = getConfigPath();
    fs.mkdirSync(path.dirname(cfgPath), { recursive: true });
    fs.writeFileSync(cfgPath, JSON.stringify(cfg, null, 2), 'utf8');
    console.log('[Config] Saved backend config:', cfg);
  } catch (e) {
    console.error('[Config] Failed to save backend config:', e);
  }
}

// Read port synchronously at startup
backendPort = loadBackendConfig().backendPort;

async function waitForBackend(): Promise<boolean> {
  return new Promise((resolve) => {
    let attempts = 0;
    const checkInterval = setInterval(() => {
      attempts++;
      const socket = net.createConnection(backendPort, '127.0.0.1', () => {
        socket.destroy();
        clearInterval(checkInterval);
        resolve(true);
      });
      
      socket.on('error', () => {
        if (attempts >= MAX_RETRY) {
          clearInterval(checkInterval);
          resolve(false);
        }
      });
    }, RETRY_DELAY);
  });
}

function bundledBinaryName(baseName: string): string {
  return os.platform() === 'win32' ? `${baseName}.exe` : baseName;
}

function findBackendPath(): string {
  const backendName = bundledBinaryName('aldux-proxy-backend');
  const possiblePaths = [
    path.join(process.resourcesPath, 'go-backend', backendName),
    path.join(process.resourcesPath, 'app', 'go-backend', backendName),
    path.join(path.dirname(process.execPath), 'resources', 'go-backend', backendName),
    path.join(path.dirname(process.execPath), 'go-backend', backendName),
    path.join(__dirname, 'go-backend', backendName),
    path.join(__dirname, '..', 'go-backend', backendName),
    path.join(__dirname, '..', '..', backendName),
    path.join(__dirname, backendName),
    path.join(process.cwd(), backendName),
  ];

  for (const p of possiblePaths) {
    if (fs.existsSync(p)) {
      console.log('[Backend] Found backend at:', p);
      return p;
    }
    console.log('[Backend] Checking path:', p);
  }

  return '';
}

async function startBackend(): Promise<boolean> {
  let backendPath: string;
  const backendName = bundledBinaryName('aldux-proxy-backend');
  
  if (isDev) {
    backendPath = path.join(__dirname, '..', '..', backendName);
  } else {
    backendPath = findBackendPath();
  }
  
  console.log('[Backend] Starting backend from:', backendPath);
  
  if (!backendPath || !fs.existsSync(backendPath)) {
    console.error('[Backend] Backend executable not found');
    new Notification({
      title: 'Aldux Proxy',
      body: `后端服务文件不存在，请确保 ${backendName} 在正确位置`,
    }).show();
    return false;
  }
  
  for (let retry = 0; retry < MAX_RETRY; retry++) {
    try {
      backendProcess = spawn(backendPath, ['-port', `:${backendPort}`], {
        detached: false,
        stdio: 'pipe',
        cwd: path.dirname(backendPath),
      });
      
      backendProcess.stdout?.on('data', (data) => {
        const output = data.toString().trim();
        console.log('[Backend]', output);
        
        if (output.includes('API server started')) {
          console.log('[Backend] Backend API server is ready');
        }
      });
      
      backendProcess.stderr?.on('data', (data) => {
        const output = data.toString().trim();
        console.error('[Backend] stderr:', output);
      });
      
      backendProcess.on('error', (err) => {
        console.error('[Backend] Failed to start backend:', err);
      });
      
      backendProcess.on('close', (code) => {
        console.log(`[Backend] Process exited with code ${code}`);
        if (code !== 0 && !app.isQuiting) {
          console.log('[Backend] Restarting backend...');
          startBackend();
        }
      });
      
      console.log('[Backend] Waiting for backend to be ready...');
      const ready = await waitForBackend();
      
      if (ready) {
        console.log('[Backend] Backend started successfully');
        return true;
      } else {
        console.error('[Backend] Backend failed to start after waiting');
        if (backendProcess) {
          backendProcess.kill();
          backendProcess = null;
        }
      }
    } catch (err) {
      console.error('[Backend] Error starting backend:', err);
    }
    
    if (retry < MAX_RETRY - 1) {
      console.log(`[Backend] Retrying... (${retry + 1}/${MAX_RETRY})`);
      await new Promise(resolve => setTimeout(resolve, RETRY_DELAY));
    }
  }
  
  console.error('[Backend] Failed to start backend after all retries');
  new Notification({
    title: 'Aldux Proxy',
    body: '后端服务启动失败，请检查日志',
  }).show();
  return false;
}

function stopBackend() {
  if (backendProcess) {
    const processToStop = backendProcess;
    const pid = processToStop.pid;
    console.log(`Stopping backend and child processes (PID: ${pid})...`);
    backendProcess = null;
    if (pid) {
      try {
        if (os.platform() === 'win32') {
          execSync(`taskkill /PID ${pid} /T /F`, { stdio: 'ignore' });
        } else {
          processToStop.kill('SIGTERM');
        }
        console.log(`[Backend] Process stopped (PID: ${pid})`);
      } catch (e) {
        console.error('[Backend] Failed to kill process tree:', e);
      }
    }
  }
}

// 统一清理系统代理：不管当前是否"连接"只要 set 过就还原，避免关机/掉电残留
async function cleanupSystemProxy(): Promise<boolean> {
  if (cleanupRunning) return false;
  cleanupRunning = true;
  try {
    const platform = os.platform();
    if (platform === 'win32') {
      try {
        const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
        let proxyEnable = false;
        let proxyServer = '';
        try {
          const { stdout: out1 } = await execAsync(`reg query "${regBase}" /v ProxyEnable`);
          const m = out1.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
          proxyEnable = m ? m[1] === '1' : false;
        } catch {}
        try {
          const { stdout: out2 } = await execAsync(`reg query "${regBase}" /v ProxyServer`);
          const m2 = out2.match(/ProxyServer\s+REG_SZ\s+(.+)/i);
          proxyServer = m2 ? m2[1].trim() : '';
        } catch {}

        // 仅当是指向本机(本应用客户端)的代理才清理，避免破坏用户原本的公司代理等设置
        const isOurProxy = proxyEnable && /^(127\.0\.0\.1|localhost):\d+$/i.test(proxyServer);
        if (isOurProxy || didSetSystemProxy) {
          await setWindowsProxy(false, lastProxyPort, lastProxyType);
          didSetSystemProxy = false;
          console.log('[Proxy] Cleaned residual system proxy settings');
          return true;
        } else if (proxyEnable) {
          console.log('[Proxy] Detected existing system proxy (not ours), skip:', proxyServer);
        }
      } catch (e) {
        console.warn('[Proxy] cleanupSystemProxy error:', e);
      }
    } else {
      await setSystemProxy(false, lastProxyPort, lastProxyType);
      didSetSystemProxy = false;
      return true;
    }
    return false;
  } finally {
    cleanupRunning = false;
  }
}

// 启动时：检测上次关机/睡眠遗留的 ProxyEnable=1，如果是指向本机的就自动清理
async function autoFixStaleProxyOnStartup() {
  const platform = os.platform();
  if (platform !== 'win32') return;
  try {
    const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
    let proxyEnable = false;
    let proxyServer = '';
    try {
      const { stdout: out1 } = await execAsync(`reg query "${regBase}" /v ProxyEnable`);
      const m = out1.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
      proxyEnable = m ? m[1] === '1' : false;
    } catch {}
    try {
      const { stdout: out2 } = await execAsync(`reg query "${regBase}" /v ProxyServer`);
      const m2 = out2.match(/ProxyServer\s+REG_SZ\s+(.+)/i);
      proxyServer = m2 ? m2[1].trim() : '';
    } catch {}

    const isLocalProxy = proxyEnable && /^(127\.0\.0\.1|localhost):\d+$/i.test(proxyServer);
    if (isLocalProxy) {
      console.warn('[Proxy] Stale local proxy detected on startup (ProxyEnable=1, server=', proxyServer, '). Auto-fixing.');
      await setWindowsProxy(false, 7890, 'http');
      new Notification({
        title: 'Aldux Proxy',
        body: '检测到上次未关闭的系统代理残留，已自动修复',
      }).show();
    }
  } catch (e) {
    console.warn('[Proxy] autoFixStaleProxyOnStartup error:', e);
  }
}

// 证书相关开关：服务端(www.aldus.cn:8443)使用自签名证书，
// 无论开发还是生产都必须忽略证书校验，否则渲染进程的 HTTPS API 调用
// (登录/用户信息/节点列表等)会被 Chromium 拒绝，表现为 "network error"。
// 这与 Go 代理客户端使用 -tls-skip-verify 的行为保持一致。
app.commandLine.appendSwitch('ignore-certificate-errors');
app.commandLine.appendSwitch('allow-insecure-localhost');
app.commandLine.appendSwitch('disable-features', 'CertificateTransparency');

if (isDev) {
  // 仅开发模式需要的宽松安全设置（不影响证书问题）
  app.commandLine.appendSwitch('unsafely-treat-insecure-origin-as-secure', 'https://www.aldus.cn');
  app.commandLine.appendSwitch('disable-web-security');
}

app.whenReady().then(async () => {
  console.log('[App] Starting application...');

  // 启动第一时间先尝试修复上一次关机/睡眠留下的脏代理
  await autoFixStaleProxyOnStartup();

  // Electron 28's macOS power monitor can crash on newer macOS releases
  // while registering its native NetworkConfigWatcher.
  if (os.platform() !== 'darwin') {
    try {
      powerMonitor.on('suspend', async () => {
        console.log('[Power] System will sleep, cleaning proxy');
        await cleanupSystemProxy();
      });
      powerMonitor.on('lock-screen', async () => {
        if (!isConnected) await cleanupSystemProxy();
      });
      powerMonitor.on('resume', async () => {
        console.log('[Power] System resumed, re-checking proxy state');
        if (!isConnected) await cleanupSystemProxy();
      });
    } catch (e) {
      console.warn('[Power] monitor register failed:', e);
    }
  }

  const backendStarted = await startBackend();

  if (backendStarted) {
    console.log('[App] Backend ready, creating window...');
    createWindow();
    if (mainWindow) {
      initAutoUpdater(mainWindow);
    }
  } else {
    console.error('[App] Failed to start backend, exiting...');
    setTimeout(() => {
      app.quit();
    }, 3000);
    return;
  }

  createTray();

  app.on('activate', () => {
    if (BrowserWindow.getAllWindows().length === 0) {
      createWindow();
    }
  });
});

app.on('window-all-closed', () => {
  if (process.platform !== 'darwin') {
    app.quit();
  }
});

app.on('before-quit', (e) => {
  (app as any).isQuiting = true;
  // 防止退出还没异步清理完就被干掉
  if (!(app as any)._quitHeld) {
    e.preventDefault();
    (app as any)._quitHeld = true;
    // 后台执行清理，完成后退出
    (async () => {
      try {
        await cleanupSystemProxy();
      } catch (err) {
        console.warn('[Exit] cleanupSystemProxy error:', err);
      }
      stopBackend();
      if (tray) {
        tray.destroy();
        tray = null;
      }
      // 真正退出
      app.quit();
    })();
  }
});

// IPC Handlers
ipcMain.handle('get-app-version', () => {
  return app.getVersion();
});

// Cross-platform desktop notification (native system toast).
// Renderer triggers this explicitly for connection errors / generic hints.
ipcMain.handle('show-notification', (_event, title: unknown, body: unknown) => {
  try {
    const safeTitle = typeof title === 'string' && title.length > 0 ? title : 'Aldux Proxy';
    const safeBody = typeof body === 'string' ? body : '';
    new Notification({ title: safeTitle, body: safeBody }).show();
    return true;
  } catch (e: any) {
    console.warn('[show-notification] failed to show native notification:', e?.message || e);
    return false;
  }
});

// Returns the backend API port currently in use (read from config.json at startup)
ipcMain.handle('get-backend-port', () => {
  return backendPort;
});

// Updates the backend API port in config.json and returns whether restart is needed
ipcMain.handle('set-backend-port', (_event, port: number) => {
  const newPort = Number(port);
  if (!Number.isInteger(newPort) || newPort < 1024 || newPort > 65535) {
    return { success: false, message: 'Invalid port (must be 1024-65535)', needsRestart: false };
  }
  if (newPort === backendPort) {
    return { success: true, message: 'Port unchanged', needsRestart: false };
  }
  // Persist for next launch; running backend keeps old port until app restart
  saveBackendConfig({ backendPort: newPort });
  const previous = backendPort;
  backendPort = newPort;
  console.log(`[Config] Backend port updated: ${previous} -> ${newPort} (restart required)`);
  return {
    success: true,
    message: `Backend port set to ${newPort}. Restart the app to apply.`,
    needsRestart: true,
  };
});

ipcMain.handle('minimize-window', () => {
  mainWindow?.minimize();
});

ipcMain.handle('maximize-window', () => {
  if (mainWindow?.isMaximized()) {
    mainWindow.unmaximize();
  } else {
    mainWindow?.maximize();
  }
});

ipcMain.handle('close-window', () => {
  mainWindow?.close();
});

ipcMain.handle('set-close-to-tray', (event, enabled: boolean) => {
  closeToTray = enabled;
  console.log(`[Settings] closeToTray = ${closeToTray}`);
});

ipcMain.handle('update-connection-status', (event, connected: boolean, serverName: string, errorMessage?: string, notifyOnError: boolean = true) => {
  isConnected = connected;
  currentServerName = connected ? (serverName || '') : '';

  if (connected) {
    // New successful connection → clear the persisted last error so tray
    // tooltip / future "disconnected" banners don't show stale errors.
    lastConnectionErrorMessage = '';
    updateTrayMenu();
    try {
      new Notification({
        title: 'Aldux Proxy',
        body: currentServerName ? `已连接到 ${currentServerName}` : '已连接',
      }).show();
    } catch {}
    return;
  }

  // Disconnected path: if an error was supplied, remember it for tray tooltip
  // and (optionally) push a native "failure" notification right away.
  const hasError = typeof errorMessage === 'string' && errorMessage.trim().length > 0;
  if (hasError) {
    lastConnectionErrorMessage = errorMessage;
    if (notifyOnError) {
      try {
        new Notification({
          title: 'Aldux Proxy - 连接失败',
          body: errorMessage.length > 240 ? `${errorMessage.slice(0, 240)}...` : errorMessage,
        }).show();
      } catch {}
    }
  } else {
    lastConnectionErrorMessage = '';
    try {
      new Notification({
        title: 'Aldux Proxy',
        body: '已断开连接',
      }).show();
    } catch {}
  }

  updateTrayMenu();
});

// Windows 系统代理配置
async function setWindowsProxy(enabled: boolean, port: number, proxyType: 'http' | 'socks5'): Promise<boolean> {
  try {
    const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';

    console.log(`[DEBUG] setWindowsProxy: enabled=${enabled}, port=${port}, proxyType=${proxyType}`);

    if (enabled) {
      // 统一使用 HTTP 格式，混合代理端口自动检测 SOCKS5/HTTP 协议
      const proxyServerValue = `127.0.0.1:${port}`;
      console.log(`[DEBUG] ProxyServer value: ${proxyServerValue} (type=${proxyType})`);

      // 设置 ProxyEnable=1
      await execAsync(`reg add "${regBase}" /v ProxyEnable /t REG_DWORD /d 1 /f`);
      // 设置 ProxyServer（使用正确的格式）
      await execAsync(`reg add "${regBase}" /v ProxyServer /t REG_SZ /d "${proxyServerValue}" /f`);
      // 设置代理绕过列表
      await execAsync(`reg add "${regBase}" /v ProxyOverride /t REG_SZ /d "localhost;127.0.0.1;<local>" /f`);
      // 清理之前错误设置的非标准键（忽略错误，键可能不存在）
      try { await execAsync(`reg delete "${regBase}" /v SocksEnable /f`); } catch {}
      try { await execAsync(`reg delete "${regBase}" /v SocksServer /f`); } catch {}
      // 刷新系统设置
      await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
      console.log(`[DEBUG] System proxy enabled (${proxyType}: ${proxyServerValue})`);
    } else {
      // 禁用代理
      await execAsync(`reg add "${regBase}" /v ProxyEnable /t REG_DWORD /d 0 /f`);
      await execAsync(`reg add "${regBase}" /v ProxyServer /t REG_SZ /d "" /f`);
      try { await execAsync(`reg delete "${regBase}" /v SocksEnable /f`); } catch {}
      try { await execAsync(`reg delete "${regBase}" /v SocksServer /f`); } catch {}
      await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
      console.log('[DEBUG] System proxy disabled');
    }

    return true;
  } catch (error: any) {
    console.error('Failed to set Windows system proxy:', error.message || error);
    return false;
  }
}

// macOS 系统代理配置
async function setMacOSProxy(enabled: boolean, port: number, proxyType: 'http' | 'socks5'): Promise<boolean> {
  try {
    // 获取主要网络服务
    const { stdout: networkServices } = await execAsync('networksetup -listallnetworkservices');
    const services = networkServices.split('\n').filter((s: string) => s && !s.includes('*'));
    
    if (services.length === 0) {
      console.error('No network services found on macOS');
      return false;
    }

    for (const service of services) {
      const serviceName = service.trim();
      if (!serviceName) continue;

      try {
        if (enabled) {
          if (proxyType === 'http') {
            // 设置 HTTP 代理
            await execAsync(`networksetup -setwebproxy "${serviceName}" 127.0.0.1 ${port}`);
            await execAsync(`networksetup -setwebproxystate "${serviceName}" on`);
            
            // 设置 HTTPS 代理
            await execAsync(`networksetup -setsecurewebproxy "${serviceName}" 127.0.0.1 ${port}`);
            await execAsync(`networksetup -setsecurewebproxystate "${serviceName}" on`);
          } else {
            // 设置 SOCKS 代理
            await execAsync(`networksetup -setsocksfirewallproxy "${serviceName}" 127.0.0.1 ${port}`);
            await execAsync(`networksetup -setsocksfirewallproxystate "${serviceName}" on`);
          }
          
          // 设置绕过代理的域名
          await execAsync(`networksetup -setproxybypassdomains "${serviceName}" "localhost" "127.0.0.1" "*.local"`);
        } else {
          // 关闭 HTTP/HTTPS 代理
          await execAsync(`networksetup -setwebproxystate "${serviceName}" off`);
          await execAsync(`networksetup -setsecurewebproxystate "${serviceName}" off`);
          
          // 关闭 SOCKS 代理
          await execAsync(`networksetup -setsocksfirewallproxystate "${serviceName}" off`);
        }
      } catch (err) {
        console.warn(`Failed to set proxy for service ${serviceName}:`, err);
      }
    }
    
    console.log(`macOS system proxy ${enabled ? 'enabled' : 'disabled'} successfully`);
    return true;
  } catch (error) {
    console.error('Failed to set macOS system proxy:', error);
    return false;
  }
}

// Linux 系统代理配置 (GNOME/KDE)
async function setLinuxProxy(enabled: boolean, port: number, proxyType: 'http' | 'socks5'): Promise<boolean> {
  try {
    const proxyURL = `http://127.0.0.1:${port}`;
    const socksURL = `socks://127.0.0.1:${port}`;
    const selectedProxy = proxyType === 'http' ? proxyURL : socksURL;
    
    if (enabled) {
      // 尝试设置 GNOME 代理
      try {
        await execAsync(`gsettings set org.gnome.system.proxy mode 'manual'`);
        await execAsync(`gsettings set org.gnome.system.proxy.http host '127.0.0.1'`);
        await execAsync(`gsettings set org.gnome.system.proxy.http port ${port}`);
        await execAsync(`gsettings set org.gnome.system.proxy.https host '127.0.0.1'`);
        await execAsync(`gsettings set org.gnome.system.proxy.https port ${port}`);
        await execAsync(`gsettings set org.gnome.system.proxy.socks host '127.0.0.1'`);
        await execAsync(`gsettings set org.gnome.system.proxy.socks port ${port}`);
        await execAsync(`gsettings set org.gnome.system.proxy ignore-hosts "['localhost', '127.0.0.0/8', '*.local']"`);
        console.log('GNOME proxy settings applied');
      } catch (err) {
        console.log('GNOME settings not available, trying KDE');
      }
      
      // 尝试设置 KDE 代理
      try {
        await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 1`);
        await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'httpProxy' '${proxyURL}'`);
        await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'httpsProxy' '${proxyURL}'`);
        await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'socksProxy' '${socksURL}'`);
        console.log('KDE proxy settings applied');
      } catch (err) {
        console.log('KDE settings not available');
      }
      
      // 设置环境变量 (当前会话)
      process.env.HTTP_PROXY = proxyURL;
      process.env.HTTPS_PROXY = proxyURL;
      process.env.SOCKS_PROXY = socksURL;
      process.env.NO_PROXY = 'localhost,127.0.0.1,*.local';
      
    } else {
      // 禁用 GNOME 代理
      try {
        await execAsync(`gsettings set org.gnome.system.proxy mode 'none'`);
        console.log('GNOME proxy settings disabled');
      } catch (err) {
        console.log('GNOME settings not available');
      }
      
      // 禁用 KDE 代理
      try {
        await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 0`);
        console.log('KDE proxy settings disabled');
      } catch (err) {
        console.log('KDE settings not available');
      }
      
      // 清除环境变量
      delete process.env.HTTP_PROXY;
      delete process.env.HTTPS_PROXY;
      delete process.env.SOCKS_PROXY;
      delete process.env.NO_PROXY;
    }
    
    console.log(`Linux system proxy ${enabled ? 'enabled' : 'disabled'} successfully`);
    return true;
  } catch (error) {
    console.error('Failed to set Linux system proxy:', error);
    return false;
  }
}

// 跨平台系统代理配置
async function setSystemProxy(enabled: boolean, port: number, proxyType: 'http' | 'socks5'): Promise<boolean> {
  const platform = os.platform();
  
  switch (platform) {
    case 'win32':
      return await setWindowsProxy(enabled, port, proxyType);
    case 'darwin':
      return await setMacOSProxy(enabled, port, proxyType);
    case 'linux':
      return await setLinuxProxy(enabled, port, proxyType);
    default:
      console.log(`System proxy configuration is not supported on ${platform}`);
      return false;
  }
}

// 获取 Windows 代理状态
async function getWindowsProxyStatus(): Promise<{ enabled: boolean; supported: boolean }> {
  try {
    const { stdout } = await execAsync(`reg query "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable`);
    const match = stdout.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
    const enabled = match ? match[1] === '1' : false;
    return { enabled, supported: true };
  } catch (error) {
    console.error('Failed to get Windows proxy status:', error);
    return { enabled: false, supported: true };
  }
}

// 获取 macOS 代理状态
async function getMacOSProxyStatus(): Promise<{ enabled: boolean; supported: boolean }> {
  try {
    const { stdout } = await execAsync('networksetup -listallnetworkservices');
    const services = stdout.split('\n').filter((s: string) => s && !s.includes('*'));
    
    if (services.length === 0) {
      return { enabled: false, supported: true };
    }

    // 检查第一个服务的代理状态
    const serviceName = services[0].trim();
    const { stdout: proxyStatus } = await execAsync(`networksetup -getwebproxy "${serviceName}"`);
    const enabled = proxyStatus.includes('Enabled: Yes');
    return { enabled, supported: true };
  } catch (error) {
    console.error('Failed to get macOS proxy status:', error);
    return { enabled: false, supported: true };
  }
}

// 获取 Linux 代理状态
async function getLinuxProxyStatus(): Promise<{ enabled: boolean; supported: boolean }> {
  try {
    // 检查 GNOME 代理设置
    try {
      const { stdout } = await execAsync('gsettings get org.gnome.system.proxy mode');
      const enabled = stdout.includes('manual');
      return { enabled, supported: true };
    } catch (err) {
      console.log('GNOME settings not available');
    }
    
    // 检查环境变量
    const enabled = !!process.env.HTTP_PROXY || !!process.env.HTTPS_PROXY;
    return { enabled, supported: true };
  } catch (error) {
    console.error('Failed to get Linux proxy status:', error);
    return { enabled: false, supported: true };
  }
}

// 获取系统代理状态
async function getSystemProxyStatus(): Promise<{ enabled: boolean; supported: boolean }> {
  const platform = os.platform();
  
  switch (platform) {
    case 'win32':
      return await getWindowsProxyStatus();
    case 'darwin':
      return await getMacOSProxyStatus();
    case 'linux':
      return await getLinuxProxyStatus();
    default:
      return { enabled: false, supported: false };
  }
}

ipcMain.handle('set-system-proxy', async (event, enabled: boolean, port: number, proxyType: 'http' | 'socks5') => {
  // 记录最后一次使用的端口/类型，便于清理时用
  lastProxyPort = port || 7890;
  lastProxyType = proxyType || 'http';
  const ok = await setSystemProxy(enabled, lastProxyPort, lastProxyType);
  if (ok && enabled) didSetSystemProxy = true;
  if (ok && !enabled) didSetSystemProxy = false;
  return ok;
});

ipcMain.handle('get-system-proxy-status', async () => {
  return await getSystemProxyStatus();
});

// ========================================================================
// 网络诊断工具：返回逐条检测结果
// ========================================================================
export interface NetworkCheckItem {
  id: string;
  name: string;
  status: 'success' | 'warning' | 'error' | 'info';
  value?: string;
  message?: string;
  durationMs?: number;
}

export interface NetworkCheckRequest {
  // 要测试的节点列表：{ id, name, address, port }
  nodes?: Array<{ id?: string; name?: string; address: string; port?: number }>;
  managerApiUrl?: string;
  nodeApiUrl?: string;
  // DNS 测试域名列表
  testDomains?: string[];
  // 是否使用代理(HTTP/SOCKS)环境测试 DNS/TCP（默认 false，用直连测）
}

// 读取 Windows 代理注册表完整信息
async function readWindowsProxyRegistry(): Promise<NetworkCheckItem[]> {
  const items: NetworkCheckItem[] = [];
  const platform = os.platform();
  if (platform !== 'win32') {
    items.push({
      id: 'registry',
      name: '系统代理注册表 (Windows only)',
      status: 'info',
      message: `当前系统为 ${platform}，跳过 Windows 注册表检查`,
    });
    return items;
  }

  const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
  let proxyEnable = false;
  let proxyServer = '';
  let proxyOverride = '';
  const started = Date.now();
  try {
    try {
      const { stdout } = await execAsync(`reg query "${regBase}" /v ProxyEnable`);
      const m = stdout.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
      proxyEnable = m ? m[1] === '1' : false;
    } catch {}
    try {
      const { stdout } = await execAsync(`reg query "${regBase}" /v ProxyServer`);
      const m2 = stdout.match(/ProxyServer\s+REG_SZ\s+(.+)/i);
      proxyServer = m2 ? m2[1].trim() : '';
    } catch {}
    try {
      const { stdout } = await execAsync(`reg query "${regBase}" /v ProxyOverride`);
      const m3 = stdout.match(/ProxyOverride\s+REG_SZ\s+(.+)/i);
      proxyOverride = m3 ? m3[1].trim() : '';
    } catch {}

    const isLocal = /^(127\.0\.0\.1|localhost):\d+$/i.test(proxyServer);
    const status: NetworkCheckItem['status'] = !proxyEnable ? 'success'
      : (isLocal ? 'warning' : 'info');
    const msg = !proxyEnable ? '系统代理已关闭 ✅'
      : isLocal ? `系统代理指向本机 ${proxyServer}，若未连接代理则可能导致无法上网 ⚠️`
      : `系统代理已启用: ${proxyServer}`;
    items.push({
      id: 'registry',
      name: '注册表: ProxyEnable / ProxyServer',
      status,
      value: `ProxyEnable=${proxyEnable ? 1 : 0}; ProxyServer="${proxyServer}"; Override="${proxyOverride}"`,
      message: msg,
      durationMs: Date.now() - started,
    });
  } catch (e: any) {
    items.push({
      id: 'registry',
      name: '注册表: ProxyEnable / ProxyServer',
      status: 'error',
      message: `读取失败: ${e.message || e}`,
      durationMs: Date.now() - started,
    });
  }
  return items;
}

// DNS 解析：返回解析到的 IP 和耗时
// 优先使用 dns.lookup (getaddrinfo, 和系统 ping/浏览器一致)
// dns.resolve4 使用 c-ares 库，可能读不到正确的 DNS 配置导致超时
async function resolveDNS(domain: string): Promise<{ ok: boolean; ips: string[]; durationMs: number; error?: string }> {
  const dns = require('dns') as typeof import('dns');
  const started = Date.now();

  // 方案1: dns.lookup (getaddrinfo) — 和系统 ping/浏览器使用相同的解析器
  const lookupResult = await new Promise<{ ok: boolean; ips: string[]; error?: string }>((resolve) => {
    const timer = setTimeout(() => {
      resolve({ ok: false, ips: [], error: 'dns.lookup timeout (5s)' });
    }, 5000);

    dns.lookup(domain, { family: 4, all: true }, (err, addresses) => {
      clearTimeout(timer);
      if (err) {
        resolve({ ok: false, ips: [], error: err.message });
      } else {
        const ips = Array.isArray(addresses)
          ? addresses.map((a: any) => typeof a === 'string' ? a : a.address).filter(Boolean)
          : [typeof addresses === 'string' ? addresses : (addresses as any)?.address].filter(Boolean);
        resolve({ ok: ips.length > 0, ips, error: ips.length > 0 ? undefined : 'No addresses returned' });
      }
    });
  });

  if (lookupResult.ok && lookupResult.ips.length > 0) {
    return { ok: true, ips: lookupResult.ips, durationMs: Date.now() - started };
  }

  // 方案2: dns.resolve4 (c-ares) — 作为补充，可能拿到更多记录
  const resolveResult = await new Promise<{ ok: boolean; ips: string[]; error?: string }>((resolve) => {
    const timer = setTimeout(() => {
      resolve({ ok: false, ips: [], error: 'dns.resolve4 timeout (3s)' });
    }, 3000);

    dns.resolve4(domain, (err, addresses) => {
      clearTimeout(timer);
      if (err) {
        resolve({ ok: false, ips: [], error: err.message });
      } else {
        resolve({ ok: (addresses || []).length > 0, ips: addresses || [] });
      }
    });
  });

  if (resolveResult.ok && resolveResult.ips.length > 0) {
    return { ok: true, ips: resolveResult.ips, durationMs: Date.now() - started };
  }

  // 两种方式都失败
  return {
    ok: false,
    ips: [],
    durationMs: Date.now() - started,
    error: `DNS resolution failed: lookup=${lookupResult.error || 'N/A'}, resolve4=${resolveResult.error || 'N/A'}`,
  };
}

// TCP 连通性测试 + RTT；Windows 下顺带通过 ping -n 1 获取 TTL
async function tcpPing(host: string, port: number, timeout = 5000): Promise<{ ok: boolean; rttMs?: number; ttl?: number; error?: string }> {
  const started = Date.now();
  return new Promise((resolve) => {
    let settled = false;
    let socket: import('net').Socket | null = null;

    const finish = (result: { ok: boolean; rttMs?: number; ttl?: number; error?: string }) => {
      if (settled) return;
      settled = true;
      try { if (socket) socket.destroy(); } catch {}
      resolve(result);
    };

    const timer = setTimeout(() => {
      finish({ ok: false, error: `连接 ${host}:${port} 超时 (${timeout}ms)` });
    }, timeout);

    socket = net.createConnection({ host, port: Number(port) || 80 }, () => {
      const rtt = Date.now() - started;
      clearTimeout(timer);
      // 尝试拿 TTL
      (async () => {
        try {
          let ttl: number | undefined;
          if (os.platform() === 'win32') {
            const { stdout } = await execAsync(`ping -n 1 -w ${timeout} "${host}"`, { timeout: timeout + 1000 });
            const m = stdout.match(/TTL=(\d+)/i);
            if (m) ttl = parseInt(m[1], 10);
          } else {
            try {
              const { stdout } = await execAsync(`ping -c 1 -t 64 "${host}"`, { timeout: timeout + 1000 });
              const m = stdout.match(/ttl=(\d+)/i);
              if (m) ttl = parseInt(m[1], 10);
            } catch {}
          }
          finish({ ok: true, rttMs: rtt, ttl });
        } catch {
          finish({ ok: true, rttMs: rtt });
        }
      })();
    });
    socket.on('error', (err) => {
      clearTimeout(timer);
      finish({ ok: false, error: err.message || `TCP 连接失败: ${host}:${port}` });
    });
  });
}

// HTTP(s) 连通性测试：对 manager/node API 做 GET /health 或简单 head 请求
async function httpPing(urlStr: string, timeout = 8000): Promise<{ ok: boolean; statusCode?: number; durationMs: number; error?: string }> {
  const started = Date.now();
  const httpLib = urlStr.startsWith('https:') ? require('https') as typeof import('https') : require('http') as typeof import('http');
  return new Promise((resolve) => {
    try {
      const u = new URL(urlStr);
      const req = httpLib.request({
        method: 'HEAD',
        hostname: u.hostname,
        port: u.port ? parseInt(u.port) : (u.protocol === 'https:' ? 443 : 80),
        path: u.pathname || '/',
        timeout,
        rejectUnauthorized: false,
      }, (res) => {
        resolve({ ok: (res.statusCode || 0) >= 200 && (res.statusCode || 0) < 500, statusCode: res.statusCode, durationMs: Date.now() - started });
        res.resume();
      });
      req.on('timeout', () => {
        req.destroy();
        resolve({ ok: false, durationMs: Date.now() - started, error: 'HTTP 超时' });
      });
      req.on('error', (e: any) => {
        // 失败后降级为 GET 试一次，有些服务器禁用 HEAD
        try {
          const req2 = httpLib.get({
            hostname: u.hostname,
            port: u.port ? parseInt(u.port) : (u.protocol === 'https:' ? 443 : 80),
            path: u.pathname || '/',
            timeout,
            rejectUnauthorized: false,
          }, (res) => {
            resolve({ ok: (res.statusCode || 0) >= 200 && (res.statusCode || 0) < 500, statusCode: res.statusCode, durationMs: Date.now() - started });
            res.resume();
          });
          req2.on('error', (e2: any) => resolve({ ok: false, durationMs: Date.now() - started, error: e2.message || e.message || 'HTTP 请求失败' }));
          req2.end();
        } catch {
          resolve({ ok: false, durationMs: Date.now() - started, error: e.message || 'HTTP 请求失败' });
        }
      });
      req.end();
    } catch (e: any) {
      resolve({ ok: false, durationMs: Date.now() - started, error: e.message || 'URL 无效' });
    }
  });
}

// Reusable implementation of the full network diagnose flow.
// Lifted out of the ipcMain handler so it can also be called from the
// "fix-network-issue" dispatcher to produce a post-fix refresh result.
async function runNetworkDiagnoseImpl(req: NetworkCheckRequest = {}): Promise<{ items: NetworkCheckItem[]; checkedAt: string }> {
  const all: NetworkCheckItem[] = [];

  // 1. Registry / system-wide proxy status
  all.push(...(await readWindowsProxyRegistry()));
  {
    const started = Date.now();
    const s = await getSystemProxyStatus();
    all.push({
      id: 'system-proxy',
      name: '系统代理当前状态',
      status: s.enabled ? 'warning' : 'success',
      value: s.enabled ? '已启用' : '已关闭',
      message: s.enabled ? '检测到系统代理已开启；如果不是您手动启用的，请检查是否有代理残留 ⚠️' : '系统代理已关闭，当前网络直连 ✅',
      durationMs: Date.now() - started,
    });
  }

  // 2. Local → Manager API / Node API reachability
  if (req.managerApiUrl) {
    const r = await httpPing(req.managerApiUrl, 8000);
    all.push({
      id: 'manager-api',
      name: `管理面板 API 连通性`,
      status: r.ok ? 'success' : 'error',
      value: r.ok ? `HTTP ${r.statusCode} - ${r.durationMs}ms` : `失败 - ${r.durationMs}ms`,
      message: r.ok ? `${req.managerApiUrl} 可达 ✅` : `${req.managerApiUrl} 无法访问: ${r.error || '未知错误'} ❌`,
      durationMs: r.durationMs,
    });
  }
  if (req.nodeApiUrl && req.nodeApiUrl !== req.managerApiUrl) {
    const r = await httpPing(req.nodeApiUrl, 8000);
    all.push({
      id: 'node-api',
      name: `节点 API / NodeServer 连通性`,
      status: r.ok ? 'success' : 'error',
      value: r.ok ? `HTTP ${r.statusCode} - ${r.durationMs}ms` : `失败 - ${r.durationMs}ms`,
      message: r.ok ? `${req.nodeApiUrl} 可达 ✅` : `${req.nodeApiUrl} 无法访问: ${r.error || '未知错误'} ❌`,
      durationMs: r.durationMs,
    });
  }

  // 3. DNS resolution
  const testDomains = (req.testDomains && req.testDomains.length > 0) ? req.testDomains : ['www.baidu.com', 'www.google.com', 'www.aldus.cn'];
  for (const domain of testDomains) {
    const r = await resolveDNS(domain);
    all.push({
      id: `dns-${domain}`,
      name: `DNS 解析: ${domain}`,
      status: r.ok ? 'success' : 'error',
      value: r.ok ? `${r.ips.slice(0, 3).join(', ')} - ${r.durationMs}ms` : `失败 - ${r.durationMs}ms`,
      message: r.ok ? `解析成功 ✅（共 ${r.ips.length} 条记录）` : `解析失败: ${r.error || '未知错误'} ❌`,
      durationMs: r.durationMs,
    });
  }

  // 4. Node TCP reachability + RTT/TTL
  const nodes = req.nodes || [];
  if (nodes.length === 0) {
    all.push({
      id: 'nodes-empty',
      name: '节点连通性测试',
      status: 'info',
      message: '登录后将根据可用节点自动检测。此处为登录态诊断，请先登录后重试或手动指定节点。',
    });
  }

  for (const n of nodes) {
    const port = n.port || 443;
    const label = n.name || `${n.address}:${port}`;
    let ips: string[] = [];
    const isIp = /^\d+\.\d+\.\d+\.\d+$/.test(n.address);
    if (!isIp) {
      const dnsR = await resolveDNS(n.address);
      if (!dnsR.ok) {
        all.push({
          id: `node-${n.id || label}-dns`,
          name: `节点 DNS: ${label}`,
          status: 'error',
          value: `DNS 失败 ${dnsR.durationMs}ms`,
          message: `节点域名解析失败: ${dnsR.error || '未知错误'} ❌`,
          durationMs: dnsR.durationMs,
        });
        continue;
      }
      ips = dnsR.ips;
      all.push({
        id: `node-${n.id || label}-dns`,
        name: `节点 DNS: ${label}`,
        status: 'success',
        value: `${ips.slice(0, 3).join(', ')} - ${dnsR.durationMs}ms`,
        message: `节点域名解析成功 ✅`,
        durationMs: dnsR.durationMs,
      });
    }
    const targetHost = ips[0] || n.address;
    const tcp = await tcpPing(targetHost, port, 5000);
    all.push({
      id: `node-${n.id || label}-tcp`,
      name: `节点 TCP: ${label} (${targetHost}:${port})`,
      status: tcp.ok ? (tcp.rttMs && tcp.rttMs < 150 ? 'success' : 'warning') : 'error',
      value: tcp.ok ? `RTT=${tcp.rttMs}ms${tcp.ttl ? `, TTL=${tcp.ttl}` : ''}` : `失败`,
      message: tcp.ok
        ? (tcp.rttMs && tcp.rttMs < 150 ? `连接质量良好 ✅` : `能连通但延迟较高 ⚠️ (${tcp.rttMs}ms)`)
        : `节点端口不可达: ${tcp.error || '未知错误'} ❌`,
      durationMs: tcp.rttMs,
    });
  }

  // 5. Local DNS servers (first 3 from dns.getServers())
  try {
    const dns = require('dns') as typeof import('dns');
    const servers = dns.getServers();
    if (servers && servers.length > 0) {
      for (const s of servers.slice(0, 3)) {
        const srv = s.includes(':') ? s.split(':')[0] : s;
        const raw = await tcpPing(srv, 53, 3000).catch(() => ({ ok: false as const }));
        const ping: { ok: boolean; rttMs?: number; ttl?: number } = raw.ok ? raw : { ok: false };
        const dnsR = await resolveDNS('www.baidu.com');
        all.push({
          id: `dns-server-${srv}`,
          name: `本机 DNS 服务器: ${s}`,
          status: ping.ok || dnsR.ok ? 'success' : 'warning',
          value: ping.ok ? `TCP/53 可达 (${ping.rttMs}ms${ping.ttl ? `, TTL=${ping.ttl}` : ''})` : (dnsR.ok ? 'UDP 解析正常 (TCP/53 未开放)' : 'DNS 服务器不可达'),
          message: (ping.ok || dnsR.ok) ? '本机 DNS 通信正常 ✅' : '本机 DNS 无法响应 ❌',
          durationMs: ping.rttMs || dnsR.durationMs,
        });
      }
    }
  } catch (e: any) {
    all.push({
      id: 'dns-servers',
      name: '本机 DNS 服务器检测',
      status: 'error',
      message: `读取失败: ${e.message || e}`,
    });
  }

  return { items: all, checkedAt: new Date().toISOString() };
}

ipcMain.handle('run-network-diagnose', async (_event, req: NetworkCheckRequest = {}) =>
  runNetworkDiagnoseImpl(req || {}),
);

// ============================================================
// Reset Windows proxy settings back to a clean/default state.
// Intentionally aggressive: disables the switch, clears all
// possibly-leftover values (ProxyServer/Override/Socks*/AutoConfigURL)
// and refreshes WinINet so the change takes effect immediately.
// ============================================================
async function resetWindowsProxyToDefault(): Promise<{ ok: boolean; detail: string }> {
  if (os.platform() !== 'win32') {
    return { ok: false, detail: `resetWindowsProxyToDefault only supports Windows (current: ${os.platform()})` };
  }
  const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
  const steps: string[] = [];
  try {
    // Disable the proxy switch
    await execAsync(`reg add "${regBase}" /v ProxyEnable /t REG_DWORD /d 0 /f`);
    steps.push('ProxyEnable=0');
    // Empty ProxyServer/ProxyOverride strings
    await execAsync(`reg add "${regBase}" /v ProxyServer /t REG_SZ /d "" /f`);
    steps.push('ProxyServer=""');
    try {
      await execAsync(`reg add "${regBase}" /v ProxyOverride /t REG_SZ /d "" /f`);
      steps.push('ProxyOverride=""');
    } catch {}
    // Remove non-standard socks keys that some apps leave behind
    try { await execAsync(`reg delete "${regBase}" /v SocksEnable /f`); steps.push('SocksEnable removed'); } catch {}
    try { await execAsync(`reg delete "${regBase}" /v SocksServer /f`); steps.push('SocksServer removed'); } catch {}
    try { await execAsync(`reg delete "${regBase}" /v SocksVersion /f`); steps.push('SocksVersion removed'); } catch {}
    try { await execAsync(`reg delete "${regBase}" /v AutoConfigURL /f`); steps.push('AutoConfigURL removed'); } catch {}
    try { await execAsync(`reg delete "${regBase}" /v AutoDetect /f`); steps.push('AutoDetect removed'); } catch {}
    // Flush WinINet/IE settings so browsers pick up the change immediately
    try { await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`); } catch {}
    try { await execAsync(`netsh winhttp reset proxy`); steps.push('WinHTTP proxy reset'); } catch {}

    // Mirror the global guard flags so the app's own "disconnect" logic won't re-apply stale values
    didSetSystemProxy = false;
    lastProxyPort = 0;
    return { ok: true, detail: steps.join('; ') };
  } catch (e: any) {
    return { ok: false, detail: `${steps.join('; ')} | FAILED: ${e?.message || String(e)}` };
  }
}

// Fix a specific diagnosed network issue (by item id) or fix-all ('*').
// Returns the list of actually-fixed issue ids + a refreshed diagnose result.
ipcMain.handle('fix-network-issue', async (_event, arg: { id: string; request?: NetworkCheckRequest } = { id: '*' }) => {
  const targetId = String(arg?.id || '*');
  const fixed: string[] = [];
  const notes: string[] = [];

  // Windows proxy issues (ids: 'registry' and 'system-proxy' always fixed together)
  const touchRegistry = targetId === '*' || targetId === 'registry' || targetId === 'system-proxy';
  if (touchRegistry && os.platform() === 'win32') {
    const r = await resetWindowsProxyToDefault();
    if (r.ok) {
      fixed.push('registry', 'system-proxy');
      notes.push(`系统代理已恢复为默认状态 (ProxyEnable=0，所有遗留字段已清空)`);
    } else {
      notes.push(`系统代理修复失败: ${r.detail}`);
    }
  }

  // If the user only wanted registry/system-proxy, return early.
  if (targetId === 'registry' || targetId === 'system-proxy') {
    const refreshed = await readWindowsProxyRegistry();
    const s = await getSystemProxyStatus();
    const items = [
      ...refreshed,
      {
        id: 'system-proxy',
        name: '系统代理当前状态',
        status: s.enabled ? 'warning' : 'success',
        value: s.enabled ? '已启用' : '已关闭',
        message: s.enabled ? '修复后系统代理仍为启用状态' : '修复成功，系统代理已关闭 ✅',
      },
    ];
    return { fixed, notes, result: { items, checkedAt: new Date().toISOString() } };
  }

  // 'all / *' fix → re-run the full diagnose to reflect post-fix state
  const diagnoseReq = arg?.request || {};
  const freshResult = (await runNetworkDiagnoseImpl(diagnoseReq)) as any;
  return { fixed, notes, result: freshResult };
});

// Prevent multiple instances
const gotTheLock = app.requestSingleInstanceLock();

if (!gotTheLock) {
  app.quit();
} else {
  app.on('second-instance', () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) mainWindow.restore();
      mainWindow.show();
      mainWindow.focus();
    }
  });
}
