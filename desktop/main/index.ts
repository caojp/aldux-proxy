import { app, BrowserWindow, ipcMain, Tray, Menu, nativeImage, Notification, powerMonitor, nativeTheme, dialog } from 'electron';
import { spawn, ChildProcess, exec, execSync } from 'child_process';
import path from 'path';
import os from 'os';
import fs from 'fs';
import net from 'net';
import http from 'http';
import { promisify } from 'util';
import { initAutoUpdater } from './auto-updater';

const execAsync = promisify(exec);

/** 窗口底色，需与 renderer 的 --bg-app 保持一致，避免主题切换时闪白/闪黑 */
const WINDOW_BG_LIGHT = '#f4f6fa'; // rgb(244 246 250)
const WINDOW_BG_DARK = '#1a1d27'; // rgb(26 29 39)

/** POSIX shell 单引号转义，避免网络服务名里的空格/特殊字符出问题 */
function shellQuote(value: string): string {
  return `'${String(value).replace(/'/g, `'\\''`)}'`;
}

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
// 睡眠前是否处于连接态（唤醒后据此决定是否自动重连）
let resumeReconnectPending: boolean = false;
// 最近一次已知的服务器名
let lastConnectedServerName: string = '';
// 电源监听是否注册成功
let powerMonitorRegistered: boolean = false;
// 后端健康巡检定时器
let backendWatchdog: ReturnType<typeof setInterval> | null = null;
// 关闭窗口确认框是否已弹出（防止连点 X 重复弹窗）
let closeConfirmOpen: boolean = false;
// 退出清理是否正在进行（防止 before-quit 重入）
let quitCleanupRunning: boolean = false;

/** 向渲染层推送应用级事件（电源、隧道断开、代理清理） */
function sendAppEvent(payload: {
  type: 'power-suspend' | 'power-resume' | 'tunnel-lost' | 'proxy-cleaned' | 'backend-down';
  message?: string;
  wasConnected?: boolean;
  serverName?: string;
}) {
  try {
    if (mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send('app:event', payload);
    }
  } catch (e) {
    console.warn('[AppEvent] failed to send event:', e);
  }
}

/**
 * 调用本地 Go 后端的 HTTP 接口。
 * 后端不可达时返回 null（不抛异常），调用方自行决定降级行为。
 */
function callLocalBackend(
  apiPath: string,
  method: 'GET' | 'POST' = 'POST',
  timeoutMs = 4000,
): Promise<any | null> {
  return new Promise((resolve) => {
    let settled = false;
    const done = (value: any) => {
      if (settled) return;
      settled = true;
      resolve(value);
    };

    try {
      const req = http.request(
        {
          host: '127.0.0.1',
          port: backendPort,
          path: apiPath,
          method,
          timeout: timeoutMs,
          headers: { 'Content-Type': 'application/json' },
        },
        (res) => {
          let body = '';
          res.setEncoding('utf8');
          res.on('data', (chunk) => { body += chunk; });
          res.on('end', () => {
            try {
              done(body ? JSON.parse(body) : null);
            } catch {
              done(null);
            }
          });
        },
      );
      req.on('error', () => done(null));
      req.on('timeout', () => {
        req.destroy();
        done(null);
      });
      req.end();
    } catch {
      done(null);
    }
  });
}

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
    backgroundColor: nativeTheme.shouldUseDarkColors ? WINDOW_BG_DARK : WINDOW_BG_LIGHT,
    webPreferences: {
      nodeIntegration: false,
      contextIsolation: true,
      preload: path.join(__dirname, 'preload.js'),
    },
    icon: fs.existsSync(windowIcon) ? windowIcon : undefined,
  });

  // 窗口底色跟随系统亮/暗，避免主题切换时闪白/闪黑
  try {
    nativeTheme.on('updated', () => {
      mainWindow?.setBackgroundColor(nativeTheme.shouldUseDarkColors ? WINDOW_BG_DARK : WINDOW_BG_LIGHT);
    });
  } catch (e) {
    console.warn('[Theme] nativeTheme listener failed:', e);
  }

  if (isDev) {
    mainWindow.loadURL('http://localhost:5173');
    mainWindow.webContents.openDevTools();
  } else {
    mainWindow.loadFile(rendererHtml);
  }

  mainWindow.on('close', async (event) => {
    // 已经决定退出（托盘退出 / Cmd+Q / 上一轮已确认）→ 放行，交给 before-quit 统一清理
    if ((app as any).isQuiting) return;

    // 关闭到托盘：隐藏窗口，程序继续运行
    const hideInsteadOfQuit = closeToTray;

    // 没有连接 → 按原语义处理，不必打扰用户
    if (!isConnected) {
      if (hideInsteadOfQuit) {
        event.preventDefault();
        mainWindow?.hide();
      }
      return;
    }

    // 有连接：必须先问清楚。否则程序没了但代理还在跑，
    // 系统代理还指向一个没人管的本地端口，用户直接上不了网。
    event.preventDefault();

    // 防止连点 X 弹出多个确认框
    if (closeConfirmOpen) return;
    closeConfirmOpen = true;

    try {
      const { response } = await dialog.showMessageBox(mainWindow!, {
        type: 'warning',
        buttons: hideInsteadOfQuit
          ? ['断开并退出', '保持连接并最小化', '取消']
          : ['断开并退出', '取消'],
        defaultId: 0,
        cancelId: hideInsteadOfQuit ? 2 : 1,
        noLink: true,
        title: 'Aldux Proxy',
        message: '代理仍在连接中',
        detail:
          `当前已连接到${currentServerName ? `「${currentServerName}」` : '节点'}。\n\n` +
          (hideInsteadOfQuit
            ? '断开并退出 —— 先关闭代理连接与系统代理，然后退出程序\n' +
              '保持连接并最小化 —— 程序缩到托盘继续运行，代理保持连接\n' +
              '取消 —— 返回界面'
            : '断开并退出 —— 先关闭代理连接与系统代理，然后退出程序\n' +
              '取消 —— 返回界面'),
      });

      if (response === 0) {
        (app as any).isQuiting = true;
        app.quit();
      } else if (hideInsteadOfQuit && response === 1) {
        mainWindow?.hide();
      }
      // 取消：什么都不做
    } catch (e) {
      console.warn('[Close] confirm dialog failed:', e);
      if (hideInsteadOfQuit) mainWindow?.hide();
    } finally {
      closeConfirmOpen = false;
    }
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
        // 交给 before-quit 统一执行"先断开、再退出"，这里不再自行 stopBackend，
        // 否则会和 before-quit 的清理并发，导致清理被 cleanupRunning 互斥锁挡掉。
        (app as any).isQuiting = true;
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

function stopBackend(timeoutMs = 3000): Promise<void> {
  const processToStop = backendProcess;
  if (!processToStop) return Promise.resolve();

  const pid = processToStop.pid;
  console.log(`Stopping backend and child processes (PID: ${pid})...`);
  backendProcess = null;

  return new Promise<void>((resolve) => {
    let settled = false;
    const finish = () => {
      if (settled) return;
      settled = true;
      resolve();
    };

    processToStop.once('exit', () => {
      console.log(`[Backend] Process exited (PID: ${pid})`);
      finish();
    });

    if (!pid) {
      finish();
      return;
    }

    try {
      if (os.platform() === 'win32') {
        // taskkill /T 会连带杀掉子进程树，本身是同步的
        execSync(`taskkill /PID ${pid} /T /F`, { stdio: 'ignore' });
        console.log(`[Backend] Process tree stopped (PID: ${pid})`);
        finish();
        return;
      }
      // macOS / Linux：先 SIGTERM，Go 后端在 signal handler 里会杀掉代理客户端子进程
      processToStop.kill('SIGTERM');
    } catch (e) {
      console.error('[Backend] Failed to kill process tree:', e);
      finish();
      return;
    }

    // 兜底：超时后强杀，避免 Go 后端卡在清理里导致应用退不出去
    setTimeout(() => {
      if (settled) return;
      try {
        processToStop.kill('SIGKILL');
        console.warn(`[Backend] SIGTERM timeout, force killed (PID: ${pid})`);
      } catch { /* already gone */ }
      finish();
    }, timeoutMs);
  });
}

/**
 * 统一的"断开连接"流程 —— 所有退出路径（退出登录 / 关窗退出 / 托盘退出 / Cmd+Q）
 * 都必须走这里，避免"程序退出了但代理还在跑"。
 *
 * 顺序很关键：
 *   1. 先让本地后端杀掉代理客户端进程（隧道真正断掉）
 *   2. 再关闭系统代理（否则用户会指向一个已经死掉的本地端口 → 无法上网）
 *   3. 最后同步主进程状态与托盘菜单
 */
async function gracefulDisconnect(timeoutMs = 4000): Promise<{ ok: boolean; detail: string }> {
  const wasConnected = isConnected;
  const notes: string[] = [];

  // 1) 让 Go 后端终止代理客户端。即使 isConnected 为 false 也调一次，
  //    覆盖"连接中/状态不同步/残留进程"等情况 —— 后端对空进程是幂等的。
  const r = await callLocalBackend('/api/disconnect', 'POST', Math.min(timeoutMs, 3000));
  const backendReachable = r !== null;
  if (backendReachable) {
    notes.push('已终止本地代理进程');
  } else {
    notes.push(wasConnected ? '本地后端无响应，未能确认代理进程已退出' : '本地后端未运行');
  }

  // 2) 关闭系统代理（内部有 cleanupRunning 互斥锁）
  try {
    const cleaned = await cleanupSystemProxy();
    notes.push(cleaned ? '已关闭系统代理' : '系统代理无需清理');
  } catch (e: any) {
    notes.push('系统代理清理异常: ' + (e?.message || e));
  }

  // 3) 同步状态
  isConnected = false;
  currentServerName = '';
  lastConnectionErrorMessage = '';
  updateTrayMenu();

  const detail = notes.join('；');
  // 只有"本来就连着、但后端够不到"才算没完全成功 —— 这种情况下代理进程可能还活着
  const ok = backendReachable || !wasConnected;
  console.log(`[Disconnect] gracefulDisconnect (wasConnected=${wasConnected}, ok=${ok}) -> ${detail}`);
  return { ok, detail };
}

/**
 * 最后一道防线：同步、尽力而为地关掉系统代理。
 *
 * 只在"本应用确实设置过系统代理"（didSetSystemProxy）时执行，
 * 避免在强制退出时误伤用户自己配置的公司代理 / VPN。
 * 场景：优雅清理超时，只能用 app.exit() 硬退出，此时至少别把用户的上网能力带走。
 */
function emergencyRestoreProxySync() {
  if (!didSetSystemProxy) {
    console.log('[Exit] system proxy was not set by this app, skip emergency restore');
    return;
  }
  try {
    const platform = os.platform();
    if (platform === 'win32') {
      const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
      execSync(`reg add "${regBase}" /v ProxyEnable /t REG_DWORD /d 0 /f`, { stdio: 'ignore', timeout: 3000 });
    } else if (platform === 'darwin') {
      const out = execSync('networksetup -listallnetworkservices', { encoding: 'utf8', timeout: 3000 });
      const services = out
        .split('\n')
        .slice(1) // 首行是 "An asterisk (*) denotes that a network service is disabled."
        .map((s) => s.trim())
        .filter((s) => s && !s.startsWith('*'));
      for (const svc of services) {
        for (const flag of [
          '-setwebproxystate',
          '-setsecurewebproxystate',
          '-setsocksfirewallproxystate',
          '-setautoproxystate',
        ]) {
          try {
            execSync(`networksetup ${flag} ${shellQuote(svc)} off`, { stdio: 'ignore', timeout: 3000 });
          } catch { /* 单个服务失败不影响其余 */ }
        }
      }
    } else {
      execSync("gsettings set org.gnome.system.proxy mode 'none'", { stdio: 'ignore', timeout: 3000 });
    }
    didSetSystemProxy = false;
    console.log('[Exit] emergency system proxy restore completed');
  } catch (e) {
    console.warn('[Exit] emergency system proxy restore failed:', e);
  }
}


/**
 * 检测系统代理是否指向本机（127.0.0.1 / localhost）——即"我们残留的代理"。
 * 跨平台：Windows 读注册表，macOS 遍历网络服务，Linux 读 gsettings。
 * 只要系统代理指向本机端口，就说明可能是上次异常退出留下的脏数据。
 */
async function detectResidualLocalProxy(): Promise<{ found: boolean; detail: string }> {
  const platform = os.platform();
  try {
    if (platform === 'win32') {
      const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
      let proxyEnable = false;
      let proxyServer = '';
      try {
        const { stdout } = await execAsync(`reg query "${regBase}" /v ProxyEnable`);
        const m = stdout.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
        proxyEnable = m ? m[1] === '1' : false;
      } catch { /* key missing */ }
      try {
        const { stdout } = await execAsync(`reg query "${regBase}" /v ProxyServer`);
        const m = stdout.match(/ProxyServer\s+REG_SZ\s+(.+)/i);
        proxyServer = m ? m[1].trim() : '';
      } catch { /* key missing */ }
      const isLocal = proxyEnable && /^(127\.0\.0\.1|localhost):\d+$/i.test(proxyServer);
      return { found: isLocal, detail: isLocal ? proxyServer : '' };
    }

    if (platform === 'darwin') {
      const { stdout } = await execAsync('networksetup -listallnetworkservices');
      const services = stdout
        .split('\n')
        .slice(1)
        .map((s) => s.trim())
        .filter((s) => s && !s.startsWith('*'));

      const hits: string[] = [];
      for (const service of services) {
        const probes: Array<[string, string]> = [
          ['-getwebproxy', 'HTTP'],
          ['-getsecurewebproxy', 'HTTPS'],
          ['-getsocksfirewallproxy', 'SOCKS'],
        ];
        for (const [flag, label] of probes) {
          try {
            const { stdout: out } = await execAsync(`networksetup ${flag} ${shellQuote(service)}`);
            const enabled = /Enabled:\s*Yes/i.test(out);
            const serverMatch = out.match(/Server:\s*(\S+)/i);
            const server = serverMatch ? serverMatch[1] : '';
            if (enabled && /^(127\.0\.0\.1|localhost)$/i.test(server)) {
              hits.push(`${service}(${label})`);
            }
          } catch { /* service may not support this proxy type */ }
        }
      }
      return { found: hits.length > 0, detail: hits.join(', ') };
    }

    if (platform === 'linux') {
      try {
        const { stdout: mode } = await execAsync('gsettings get org.gnome.system.proxy mode');
        if (/manual/i.test(mode)) {
          const { stdout: host } = await execAsync('gsettings get org.gnome.system.proxy.http host');
          const clean = host.replace(/['"]/g, '').trim();
          const isLocal = /^(127\.0\.0\.1|localhost)$/i.test(clean);
          return { found: isLocal, detail: isLocal ? `gnome http host=${clean}` : '' };
        }
      } catch { /* gsettings unavailable */ }
      return { found: false, detail: '' };
    }
  } catch (e) {
    console.warn('[Proxy] detectResidualLocalProxy error:', e);
  }
  return { found: false, detail: '' };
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
      // 非 Windows：只在"确实指向本机代理"或本应用设置过时才清理，
      // 避免误关用户自己的公司代理 / VPN 代理。
      const residual = await detectResidualLocalProxy();
      if (residual.found || didSetSystemProxy) {
        await setSystemProxy(false, lastProxyPort, lastProxyType);
        didSetSystemProxy = false;
        console.log('[Proxy] Cleaned residual system proxy:', residual.detail || '(set by this app)');
        return true;
      }
      if (residual.detail) console.log('[Proxy] System proxy is not ours, skip:', residual.detail);
      return false;
    }
    return false;
  } finally {
    cleanupRunning = false;
  }
}

// 启动时：检测上次关机/睡眠遗留的、指向本机的系统代理并自动清理（全平台）
async function autoFixStaleProxyOnStartup() {
  try {
    const residual = await detectResidualLocalProxy();
    if (!residual.found) return;

    console.warn('[Proxy] Stale local proxy detected on startup:', residual.detail, '— auto-fixing.');
    await setSystemProxy(false, lastProxyPort, lastProxyType);
    didSetSystemProxy = false;

    try {
      new Notification({
        title: 'Aldux Proxy',
        body: '检测到上次未正常关闭的系统代理残留，已自动修复，网络已恢复直连',
      }).show();
    } catch { /* notification may be unavailable */ }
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

// ========================================================================
// 电源事件：睡眠 / 唤醒
// 关键目标：绝不允许"系统代理开着但隧道已死"导致用户无法上网。
// ========================================================================
async function handleSystemSuspend() {
  const wasConnected = isConnected;
  console.log(`[Power] suspend detected (wasConnected=${wasConnected})`);

  resumeReconnectPending = wasConnected;
  if (wasConnected && currentServerName) lastConnectedServerName = currentServerName;

  // 复用统一的断开流程：杀代理客户端 → 关系统代理 → 同步状态与托盘
  await gracefulDisconnect(3000);

  // 通知渲染层同步 UI
  sendAppEvent({
    type: 'power-suspend',
    wasConnected,
    serverName: lastConnectedServerName,
    message: '系统即将睡眠，已关闭代理',
  });
}

async function handleSystemResume() {
  console.log(`[Power] resume detected (reconnectPending=${resumeReconnectPending})`);

  // 唤醒后第一件事：确认系统代理没有指向已失效的本地端口
  if (!isConnected) {
    await cleanupSystemProxy();
  }

  const shouldReconnect = resumeReconnectPending;
  resumeReconnectPending = false;

  // 由渲染层根据「睡眠唤醒后自动重连」开关决定是否重连
  sendAppEvent({
    type: 'power-resume',
    wasConnected: shouldReconnect,
    serverName: lastConnectedServerName,
    message: shouldReconnect ? '系统已唤醒，正在恢复代理连接' : '系统已唤醒',
  });
}

// ========================================================================
// 后台巡检：后端健康 + 脏代理看门狗
//   - 后端说断开、主进程以为还连着 → 主动提醒（问题 5）
//   - 未连接却残留指向本机的系统代理 → 自动清理（问题 4）
// ========================================================================
function startBackendWatchdog() {
  if (backendWatchdog) return;
  let consecutiveDown = 0;
  let tick = 0;

  backendWatchdog = setInterval(async () => {
    tick++;
    try {
      const status = await callLocalBackend('/api/status', 'GET', 3000);

      if (!status) {
        consecutiveDown++;
        if (consecutiveDown >= 3 && isConnected) {
          console.warn('[Watchdog] local backend unreachable, marking disconnected');
          isConnected = false;
          currentServerName = '';
          updateTrayMenu();
          try {
            new Notification({
              title: 'Aldux Proxy - 连接已断开',
              body: '本地代理服务无响应，连接已中断',
            }).show();
          } catch {}
          sendAppEvent({
            type: 'backend-down',
            wasConnected: true,
            message: '本地代理服务无响应，连接已中断',
          });
        }
        return;
      }

      consecutiveDown = 0;
      const backendConnected = status.connected === true;
      const backendServer = typeof status.serverName === 'string' ? status.serverName : '';

      if (!backendConnected && isConnected) {
        // 隧道已断但主进程/UI 仍以为连接中 → 主动提醒
        console.log('[Watchdog] tunnel lost: backend reports disconnected');
        isConnected = false;
        currentServerName = '';
        updateTrayMenu();
        try {
          new Notification({
            title: 'Aldux Proxy - 连接已断开',
            body: '本地代理与节点之间的连接已中断，请重新连接',
          }).show();
        } catch {}
        sendAppEvent({
          type: 'tunnel-lost',
          wasConnected: true,
          message: '本地代理与节点之间的连接已中断，请重新连接',
        });
      } else if (backendConnected && !isConnected) {
        // 后端仍在连接态（例如窗口刚重建），以渲染层展示为准，仅同步服务器名
        if (backendServer) currentServerName = backendServer;
      }

      // 脏代理检查频率降低（每 4 个周期 ≈ 60 秒），避免频繁调用系统命令
      if (!isConnected && tick % 4 === 0) {
        const residual = await detectResidualLocalProxy();
        if (residual.found) {
          console.log('[Watchdog] residual local proxy while disconnected, cleaning:', residual.detail);
          await cleanupSystemProxy();
          sendAppEvent({
            type: 'proxy-cleaned',
            message: '检测到残留的系统代理，已自动关闭以恢复上网',
          });
        }
      }
    } catch (e) {
      console.warn('[Watchdog] tick failed:', e);
    }
  }, 15000);
}

app.whenReady().then(async () => {
  console.log('[App] Starting application...');

  // 启动第一时间先尝试修复上一次关机/睡眠留下的脏代理（全平台）
  await autoFixStaleProxyOnStartup();

  // 电源监听：全平台注册。
  // 旧版 Electron 在 macOS 上注册可能抛错，因此用 try/catch 兜底；
  // 即使注册失败，仍有「后端看门狗 + 脏代理自愈」保底。
  try {
    powerMonitor.on('suspend', () => {
      handleSystemSuspend().catch((e) => console.warn('[Power] suspend handler failed:', e));
    });
    powerMonitor.on('resume', () => {
      handleSystemResume().catch((e) => console.warn('[Power] resume handler failed:', e));
    });
    powerMonitor.on('lock-screen', () => {
      if (!isConnected) {
        cleanupSystemProxy().catch((e) => console.warn('[Power] lock-screen cleanup failed:', e));
      }
    });
    powerMonitorRegistered = true;
    console.log('[Power] powerMonitor registered on', os.platform());
  } catch (e) {
    console.warn('[Power] monitor register failed (will rely on watchdog):', e);
  }

  const backendStarted = await startBackend();

  if (backendStarted) {
    console.log('[App] Backend ready, creating window...');
    createWindow();
    if (mainWindow) {
      initAutoUpdater(mainWindow);
    }
    // 启动后台巡检
    startBackendWatchdog();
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

  // 清理已在跑：这是清理完成后自己触发的第二次 quit，直接放行
  if (quitCleanupRunning) return;

  // 退出前必须先断开代理，否则程序没了但代理还在跑（系统代理指向死端口 → 上不了网）
  e.preventDefault();
  quitCleanupRunning = true;

  (async () => {
    if (backendWatchdog) {
      clearInterval(backendWatchdog);
      backendWatchdog = null;
    }

    // 硬超时兜底：无论清理多慢，12 秒内一定退出去，绝不把用户卡在"退不掉的程序"里。
    // 退出前再同步兜一次系统代理，避免"程序没了但系统代理还指着死端口"。
    const hardExit = setTimeout(() => {
      console.warn('[Exit] cleanup exceeded 12s, forcing exit');
      emergencyRestoreProxySync();
      app.exit(0);
    }, 12000);

    try {
      await gracefulDisconnect(4000);
    } catch (err) {
      console.warn('[Exit] gracefulDisconnect error:', err);
    }

    // 等 Go 后端真正退出：它在 signal handler 里会杀掉 aldux-proxy-client 子进程
    try {
      await stopBackend(3000);
    } catch (err) {
      console.warn('[Exit] stopBackend error:', err);
    }

    clearTimeout(hardExit);

    if (tray) {
      tray.destroy();
      tray = null;
    }
    // 真正退出
    app.quit();
  })();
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

ipcMain.handle('get-platform', () => os.platform());

/**
 * 退出登录前调用：由主进程统一执行"断开代理 + 关闭系统代理"。
 * 渲染层不再自己拼 setSystemProxy + axios disconnect —— 那条路径在 logout()
 * 清空 store/token 之后会失去上下文，失败也无法感知。
 */
ipcMain.handle('prepare-logout', async () => {
  try {
    return await gracefulDisconnect(4000);
  } catch (e: any) {
    console.warn('[prepare-logout] failed:', e);
    return { ok: false, detail: e?.message || String(e) };
  }
});

ipcMain.handle('update-connection-status', (
  event,
  connected: boolean,
  serverName: string,
  errorMessage?: string,
  notifyOnError: boolean = true,
  silent: boolean = false,
) => {
  isConnected = connected;
  currentServerName = connected ? (serverName || '') : '';

  if (connected) {
    // New successful connection → clear the persisted last error so tray
    // tooltip / future "disconnected" banners don't show stale errors.
    lastConnectionErrorMessage = '';
    lastConnectedServerName = currentServerName;
    updateTrayMenu();
    if (!silent) {
      try {
        new Notification({
          title: 'Aldux Proxy',
          body: currentServerName ? `已连接到 ${currentServerName}` : '已连接',
        }).show();
      } catch {}
    }
    return;
  }

  // Disconnected path: if an error was supplied, remember it for tray tooltip
  // and (optionally) push a native "failure" notification right away.
  const hasError = typeof errorMessage === 'string' && errorMessage.trim().length > 0;
  if (hasError) {
    lastConnectionErrorMessage = errorMessage;
    if (notifyOnError && !silent) {
      try {
        new Notification({
          title: 'Aldux Proxy - 连接失败',
          body: errorMessage.length > 240 ? `${errorMessage.slice(0, 240)}...` : errorMessage,
        }).show();
      } catch {}
    }
  } else {
    lastConnectionErrorMessage = '';
    if (!silent) {
      try {
        new Notification({
          title: 'Aldux Proxy',
          body: '已断开连接',
        }).show();
      } catch {}
    }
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

// 获取 macOS 代理状态（遍历所有网络服务，任一启用即视为启用）
async function getMacOSProxyStatus(): Promise<{ enabled: boolean; supported: boolean; detail?: string }> {
  try {
    const { stdout } = await execAsync('networksetup -listallnetworkservices');
    const services = stdout
      .split('\n')
      .slice(1)
      .map((s: string) => s.trim())
      .filter((s: string) => s && !s.startsWith('*'));

    if (services.length === 0) {
      return { enabled: false, supported: true };
    }

    const enabledServices: string[] = [];
    for (const serviceName of services) {
      try {
        const [web, secure, socks] = await Promise.all([
          execAsync(`networksetup -getwebproxy ${shellQuote(serviceName)}`).then((r) => r.stdout).catch(() => ''),
          execAsync(`networksetup -getsecurewebproxy ${shellQuote(serviceName)}`).then((r) => r.stdout).catch(() => ''),
          execAsync(`networksetup -getsocksfirewallproxy ${shellQuote(serviceName)}`).then((r) => r.stdout).catch(() => ''),
        ]);
        if (/Enabled:\s*Yes/i.test(web) || /Enabled:\s*Yes/i.test(secure) || /Enabled:\s*Yes/i.test(socks)) {
          enabledServices.push(serviceName);
        }
      } catch {
        // 单个服务读取失败不影响整体判断
      }
    }

    return {
      enabled: enabledServices.length > 0,
      supported: true,
      detail: enabledServices.join(', '),
    };
  } catch (error) {
    console.error('Failed to get macOS proxy status:', error);
    return { enabled: false, supported: true };
  }
}

// 获取 Linux 代理状态
async function getLinuxProxyStatus(): Promise<{ enabled: boolean; supported: boolean; detail?: string }> {
  try {
    try {
      const { stdout } = await execAsync('gsettings get org.gnome.system.proxy mode');
      const enabled = stdout.includes('manual');
      return { enabled, supported: true, detail: enabled ? 'GNOME manual' : '' };
    } catch (err) {
      console.log('GNOME settings not available');
    }

    const enabled = !!process.env.HTTP_PROXY || !!process.env.HTTPS_PROXY;
    return { enabled, supported: true, detail: enabled ? 'env HTTP(S)_PROXY' : '' };
  } catch (error) {
    console.error('Failed to get Linux proxy status:', error);
    return { enabled: false, supported: true };
  }
}

// 获取系统代理状态
async function getSystemProxyStatus(): Promise<{ enabled: boolean; supported: boolean; detail?: string }> {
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
  /** 该项是否支持自动修复（由主进程按平台判定，渲染层据此显示「修复」按钮） */
  fixable?: boolean;
}

export interface NetworkCheckRequest {
  // 要测试的节点列表：{ id, name, address, port }
  nodes?: Array<{ id?: string; name?: string; address: string; port?: number }>;
  managerApiUrl?: string;
  nodeApiUrl?: string;
  // DNS 测试域名列表
  testDomains?: string[];
  // 本地代理监听端口：用于检测"系统代理指向本机端口但该端口没在监听"
  localProxyPort?: number;
}

// 读取系统代理配置（跨平台）：Windows 注册表 / macOS networksetup / Linux gsettings
async function readProxyRegistryInfo(): Promise<NetworkCheckItem[]> {
  const items: NetworkCheckItem[] = [];
  const platform = os.platform();
  const started = Date.now();

  if (platform === 'win32') {
    const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
    let proxyEnable = false;
    let proxyServer = '';
    let proxyOverride = '';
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
      const status: NetworkCheckItem['status'] = !proxyEnable ? 'success' : isLocal ? 'warning' : 'info';
      const msg = !proxyEnable
        ? '系统代理已关闭 ✅'
        : isLocal
        ? `系统代理指向本机 ${proxyServer}，若未连接代理则可能导致无法上网 ⚠️`
        : `系统代理已启用: ${proxyServer}`;
      items.push({
        id: 'registry',
        name: '注册表: ProxyEnable / ProxyServer',
        status,
        value: `ProxyEnable=${proxyEnable ? 1 : 0}; ProxyServer="${proxyServer}"; Override="${proxyOverride}"`,
        message: msg,
        durationMs: Date.now() - started,
        fixable: true,
      });
    } catch (e: any) {
      items.push({
        id: 'registry',
        name: '注册表: ProxyEnable / ProxyServer',
        status: 'error',
        message: `读取失败: ${e.message || e}`,
        durationMs: Date.now() - started,
        fixable: true,
      });
    }
    return items;
  }

  if (platform === 'darwin') {
    try {
      const { stdout } = await execAsync('networksetup -listallnetworkservices');
      const services = stdout
        .split('\n')
        .slice(1)
        .map((s) => s.trim())
        .filter((s) => s && !s.startsWith('*'));

      const lines: string[] = [];
      const enabledLocal: string[] = [];
      const enabledOther: string[] = [];

      for (const service of services) {
        const parts: string[] = [];
        for (const [flag, label] of [
          ['-getwebproxy', 'HTTP'],
          ['-getsecurewebproxy', 'HTTPS'],
          ['-getsocksfirewallproxy', 'SOCKS'],
        ] as Array<[string, string]>) {
          try {
            const { stdout: out } = await execAsync(`networksetup ${flag} ${shellQuote(service)}`);
            const enabled = /Enabled:\s*Yes/i.test(out);
            if (!enabled) continue;
            const server = (out.match(/Server:\s*(\S+)/i) || [])[1] || '';
            const port = (out.match(/Port:\s*(\d+)/i) || [])[1] || '';
            parts.push(`${label}=${server}:${port}`);
            if (/^(127\.0\.0\.1|localhost)$/i.test(server)) {
              enabledLocal.push(`${service}(${label})`);
            } else {
              enabledOther.push(`${service}(${label})=${server}:${port}`);
            }
          } catch {}
        }
        lines.push(`${service}: ${parts.length ? parts.join(', ') : '未启用代理'}`);
      }

      const status: NetworkCheckItem['status'] = enabledLocal.length > 0
        ? 'warning'
        : enabledOther.length > 0
        ? 'info'
        : 'success';
      const msg = enabledLocal.length > 0
        ? `检测到 ${enabledLocal.join(', ')} 指向本机代理，若未连接代理将无法上网 ⚠️`
        : enabledOther.length > 0
        ? `检测到非本机代理：${enabledOther.join(', ')}`
        : '所有网络服务的代理均已关闭 ✅';

      items.push({
        id: 'registry',
        name: '网络服务代理状态 (networksetup)',
        status,
        value: lines.join(' | ') || '未找到启用的网络服务',
        message: msg,
        durationMs: Date.now() - started,
        fixable: true,
      });
    } catch (e: any) {
      items.push({
        id: 'registry',
        name: '网络服务代理状态 (networksetup)',
        status: 'error',
        message: `读取失败: ${e.message || e}`,
        durationMs: Date.now() - started,
        fixable: true,
      });
    }
    return items;
  }

  // Linux
  try {
    let mode = '';
    let host = '';
    let port = '';
    try {
      const { stdout } = await execAsync('gsettings get org.gnome.system.proxy mode');
      mode = stdout.trim();
    } catch {}
    try {
      const { stdout } = await execAsync('gsettings get org.gnome.system.proxy.http host');
      host = stdout.replace(/['"]/g, '').trim();
    } catch {}
    try {
      const { stdout } = await execAsync('gsettings get org.gnome.system.proxy.http port');
      port = stdout.trim();
    } catch {}

    const enabled = /manual/i.test(mode);
    const isLocal = enabled && /^(127\.0\.0\.1|localhost)$/i.test(host);
    items.push({
      id: 'registry',
      name: 'GNOME 系统代理 (gsettings)',
      status: !enabled ? 'success' : isLocal ? 'warning' : 'info',
      value: `mode=${mode || 'unknown'}; http=${host || '-'}:${port || '-'}`,
      message: !enabled
        ? '系统代理已关闭 ✅'
        : isLocal
        ? '系统代理指向本机，若未连接代理将无法上网 ⚠️'
        : `系统代理已启用: ${host}:${port}`,
      durationMs: Date.now() - started,
      fixable: true,
    });
  } catch (e: any) {
    items.push({
      id: 'registry',
      name: 'GNOME 系统代理 (gsettings)',
      status: 'error',
      message: `读取失败: ${e.message || e}`,
      durationMs: Date.now() - started,
      fixable: true,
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

/**
 * 检测本地代理端口监听状态，生成诊断项。
 * 语义要点：未连接代理时端口本来就不会监听，属正常状态（info），不是故障。
 * 只有「系统代理开着 + 端口没监听」才是真正会导致断网的情况（warning + 可修复）。
 */
async function buildLocalProxyPortItem(port: number, systemProxyOn: boolean): Promise<NetworkCheckItem> {
  const started = Date.now();
  const listening = await new Promise<boolean>((resolve) => {
    let settled = false;
    const finish = (v: boolean) => {
      if (settled) return;
      settled = true;
      resolve(v);
    };
    const socket = net.createConnection(port, '127.0.0.1', () => {
      socket.destroy();
      finish(true);
    });
    socket.on('error', () => finish(false));
    setTimeout(() => {
      try { socket.destroy(); } catch {}
      finish(false);
    }, 1500);
  });

  const brokenByResidualProxy = !listening && systemProxyOn;

  return {
    id: 'local-proxy-port',
    name: `本地代理端口 127.0.0.1:${port}`,
    status: listening ? 'success' : brokenByResidualProxy ? 'warning' : 'info',
    value: listening ? '正在监听' : '未监听',
    message: listening
      ? '本地代理端口正常，应用可通过代理上网 ✅'
      : brokenByResidualProxy
      ? '系统代理仍指向本机端口，但该端口没有在监听，这会导致无法上网；点击「修复」关闭系统代理即可恢复 ⚠️'
      : '当前未连接代理，端口未监听属于正常状态；连接代理后该端口会自动开始监听',
    durationMs: Date.now() - started,
    // 只有"系统代理开着 + 端口没监听"才提供修复（修复动作 = 关闭系统代理）
    fixable: brokenByResidualProxy,
  };
}

// Reusable implementation of the full network diagnose flow.
// Lifted out of the ipcMain handler so it can also be called from the
// "fix-network-issue" dispatcher to produce a post-fix refresh result.
async function runNetworkDiagnoseImpl(req: NetworkCheckRequest = {}): Promise<{ items: NetworkCheckItem[]; checkedAt: string }> {
  const all: NetworkCheckItem[] = [];

  // 1. 系统代理配置 + 当前状态
  all.push(...(await readProxyRegistryInfo()));

  // 系统代理是否指向本机（= 本应用留下的配置）。
  // 只有"指向本机"时才认为可自动修复，避免误关用户自己配置的公司代理 / VPN。
  const residual = await detectResidualLocalProxy();
  const s = await getSystemProxyStatus();
  const systemProxyOn = s.enabled;

  {
    const started = Date.now();
    const pointsToLocal = residual.found;

    all.push({
      id: 'system-proxy',
      name: '系统代理当前状态',
      status: !s.enabled ? 'success' : pointsToLocal ? 'warning' : 'info',
      value: s.enabled ? `已启用${s.detail ? `（${s.detail}）` : ''}` : '已关闭',
      message: !s.enabled
        ? '系统代理已关闭，当前网络直连 ✅'
        : pointsToLocal
        ? '系统代理指向本机代理端口，若代理未连接会导致无法上网，可点击「修复」关闭 ⚠️'
        : '系统代理已启用（非本机地址），看起来是您自己配置的代理，不会自动修改',
      durationMs: Date.now() - started,
      fixable: pointsToLocal,
    });
  }

  // 1.5 本地代理端口检查
  if (req.localProxyPort) {
    all.push(await buildLocalProxyPortItem(Number(req.localProxyPort), systemProxyOn));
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

// ============================================================
// macOS: 把系统代理恢复为默认（全部关闭）。
// 遍历所有启用的网络服务，关闭 HTTP/HTTPS/SOCKS/自动代理，
// 并清空 bypass 域名列表，确保"上网立刻恢复直连"。
// ============================================================
async function resetMacOSProxyToDefault(): Promise<{ ok: boolean; detail: string }> {
  if (os.platform() !== 'darwin') {
    return { ok: false, detail: `resetMacOSProxyToDefault only supports macOS (current: ${os.platform()})` };
  }
  const steps: string[] = [];
  let ok = true;
  try {
    const { stdout } = await execAsync('networksetup -listallnetworkservices');
    const services = stdout
      .split('\n')
      .slice(1)
      .map((s) => s.trim())
      .filter((s) => s && !s.startsWith('*'));

    if (services.length === 0) {
      return { ok: false, detail: '未找到可用的网络服务' };
    }

    for (const service of services) {
      const q = shellQuote(service);
      const commands: Array<[string, string]> = [
        [`networksetup -setwebproxystate ${q} off`, `${service}:HTTP off`],
        [`networksetup -setsecurewebproxystate ${q} off`, `${service}:HTTPS off`],
        [`networksetup -setsocksfirewallproxystate ${q} off`, `${service}:SOCKS off`],
        [`networksetup -setautoproxystate ${q} off`, `${service}:AutoProxy off`],
      ];
      for (const [cmd, label] of commands) {
        try {
          await execAsync(cmd);
          steps.push(label);
        } catch (e: any) {
          // 某些服务不支持某种代理类型，忽略即可
          console.warn(`[Proxy] ${label} failed:`, e?.message || e);
        }
      }
      // 清空 bypass 域名（部分系统版本对空参数支持不一致，失败不影响主流程）
      try {
        await execAsync(`networksetup -setproxybypassdomains ${q} ""`);
        steps.push(`${service}:bypass cleared`);
      } catch { /* ignore */ }
    }

    didSetSystemProxy = false;
    return { ok, detail: steps.join('; ') };
  } catch (e: any) {
    ok = false;
    return { ok, detail: `${steps.join('; ')} | FAILED: ${e?.message || String(e)}` };
  }
}

// ============================================================
// Linux: 关闭 GNOME/KDE 代理，并清理进程环境变量
// ============================================================
async function resetLinuxProxyToDefault(): Promise<{ ok: boolean; detail: string }> {
  if (os.platform() !== 'linux') {
    return { ok: false, detail: `resetLinuxProxyToDefault only supports Linux (current: ${os.platform()})` };
  }
  const steps: string[] = [];
  try {
    try {
      await execAsync(`gsettings set org.gnome.system.proxy mode 'none'`);
      steps.push('GNOME proxy mode=none');
    } catch {
      steps.push('GNOME settings unavailable');
    }
    for (const bin of ['kwriteconfig6', 'kwriteconfig5']) {
      try {
        await execAsync(`${bin} --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 0`);
        steps.push(`${bin}: ProxyType=0`);
      } catch { /* not installed */ }
    }

    delete process.env.HTTP_PROXY;
    delete process.env.HTTPS_PROXY;
    delete process.env.SOCKS_PROXY;
    delete process.env.NO_PROXY;

    didSetSystemProxy = false;
    return { ok: true, detail: steps.join('; ') };
  } catch (e: any) {
    return { ok: false, detail: `${steps.join('; ')} | FAILED: ${e?.message || String(e)}` };
  }
}

/** 按当前平台执行系统代理复位 */
async function resetSystemProxyForPlatform(): Promise<{ ok: boolean; detail: string }> {
  switch (os.platform()) {
    case 'win32':
      return await resetWindowsProxyToDefault();
    case 'darwin':
      return await resetMacOSProxyToDefault();
    case 'linux':
      return await resetLinuxProxyToDefault();
    default:
      return { ok: false, detail: `系统代理修复暂不支持当前平台: ${os.platform()}` };
  }
}

/** 修复后重新生成"系统代理相关"诊断项（含本地代理端口，确保界面立即反映修复结果） */
async function buildProxyFixResult(localProxyPort?: number) {
  const refreshed = await readProxyRegistryInfo();
  const s = await getSystemProxyStatus();
  const residual = await detectResidualLocalProxy();
  const pointsToLocal = residual.found;

  const items: NetworkCheckItem[] = [
    ...refreshed,
    {
      id: 'system-proxy',
      name: '系统代理当前状态',
      status: !s.enabled ? 'success' : pointsToLocal ? 'warning' : 'info',
      value: s.enabled ? `已启用${s.detail ? `（${s.detail}）` : ''}` : '已关闭',
      message: !s.enabled
        ? '修复成功，系统代理已关闭，网络已恢复直连 ✅'
        : pointsToLocal
        ? '系统代理仍指向本机端口，请重试或手动关闭系统代理 ⚠️'
        : '系统代理已启用（非本机地址），不是本应用设置的，未做修改',
      fixable: pointsToLocal,
    },
  ];

  // 端口项也要一起重测，否则界面会停留在修复前的状态（看起来"修复没生效"）
  if (localProxyPort) {
    items.push(await buildLocalProxyPortItem(Number(localProxyPort), s.enabled));
  }

  return { items, checkedAt: new Date().toISOString() };
}

// Fix a specific diagnosed network issue (by item id) or fix-all ('*').
// Returns the list of actually-fixed issue ids + a refreshed diagnose result.
ipcMain.handle('fix-network-issue', async (_event, arg: { id: string; request?: NetworkCheckRequest } = { id: '*' }) => {
  const targetId = String(arg?.id || '*');
  const fixed: string[] = [];
  const notes: string[] = [];

  // 系统代理相关的问题项：跨平台统一处理
  const PROXY_IDS = new Set(['registry', 'system-proxy', 'local-proxy-port']);
  const touchProxy = targetId === '*' || PROXY_IDS.has(targetId);

  if (touchProxy) {
    // 先确认是否真的有"指向本机"的系统代理残留。
    // 没有残留就不做任何改动，也不谎报"已修复"。
    const residualBefore = await detectResidualLocalProxy();

    if (!residualBefore.found) {
      notes.push('未检测到指向本机的系统代理残留，无需修复');
    } else {
      const r = await resetSystemProxyForPlatform();
      if (r.ok) {
        fixed.push('registry', 'system-proxy');
        notes.push(
          `已关闭残留的系统代理${residualBefore.detail ? `（${residualBefore.detail}）` : ''}，网络已恢复直连`
        );
        console.log('[Fix] system proxy reset ok:', r.detail);
      } else {
        notes.push(`系统代理修复失败: ${r.detail}`);
      }
    }
  }

  // 只想修系统代理相关项 → 直接返回刷新后的结果
  if (PROXY_IDS.has(targetId)) {
    const result = await buildProxyFixResult(arg?.request?.localProxyPort);
    return { fixed, notes, result };
  }

  // 'all / *' → 重新跑完整诊断，反映修复后的状态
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
