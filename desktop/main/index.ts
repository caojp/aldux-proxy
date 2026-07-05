import { app, BrowserWindow, ipcMain, Tray, Menu, nativeImage, Notification } from 'electron';
import { spawn, ChildProcess, exec } from 'child_process';
import path from 'path';
import os from 'os';
import fs from 'fs';
import net from 'net';
import { promisify } from 'util';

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

const isDev = !app.isPackaged;

(app as any).isQuiting = false;

function createWindow() {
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
    icon: path.join(__dirname, '../renderer/public/icon.png'),
  });

  if (isDev) {
    mainWindow.loadURL('http://localhost:5173');
    mainWindow.webContents.openDevTools();
  } else {
    mainWindow.loadFile(path.join(__dirname, '../renderer/index.html'));
  }

  mainWindow.on('close', (event) => {
    if (!(app as any).isQuiting) {
      event.preventDefault();
      mainWindow?.hide();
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
      label: '显示窗口',
      click: () => {
        mainWindow?.show();
      },
    },
    {
      label: isConnected ? `连接状态: 已连接 (${currentServerName})` : '连接状态: 未连接',
      enabled: false,
    },
    { type: 'separator' },
    {
      label: '退出',
      click: () => {
        (app as any).isQuiting = true;
        stopBackend();
        app.quit();
      },
    },
  ]);

  tray.setContextMenu(contextMenu);
  tray.setToolTip(`Aldux Proxy ${isConnected ? '- 已连接' : '- 未连接'}`);
}

function createTray() {
  let trayIcon: Electron.NativeImage;
  
  const iconPath = path.join(__dirname, '../renderer/public/icon.png');
  
  if (fs.existsSync(iconPath)) {
    trayIcon = nativeImage.createFromPath(iconPath).resize({ width: 16, height: 16 });
  } else {
    // 创建一个简单的默认图标（16x16像素的蓝色方块）
    trayIcon = nativeImage.createEmpty();
    const size = 16;
    const buffer = Buffer.alloc(size * size * 4);
    
    for (let i = 0; i < size * size; i++) {
      // RGBA格式，蓝色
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

const BACKEND_PORT = 18080;
const MAX_RETRY = 3;
const RETRY_DELAY = 2000;

async function waitForBackend(): Promise<boolean> {
  return new Promise((resolve) => {
    let attempts = 0;
    const checkInterval = setInterval(() => {
      attempts++;
      const socket = net.createConnection(BACKEND_PORT, '127.0.0.1', () => {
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

async function startBackend(): Promise<boolean> {
  const platform = os.platform();
  let backendPath: string;
  
  if (isDev) {
    backendPath = path.join(__dirname, '..', '..', 'aldux-proxy-backend.exe');
  } else {
    backendPath = path.join(process.resourcesPath, 'go-backend', 'aldux-proxy-backend.exe');
  }
  
  console.log('[Backend] Starting backend from:', backendPath);
  
  if (!fs.existsSync(backendPath)) {
    console.error('[Backend] Backend executable not found:', backendPath);
    new Notification({
      title: 'Aldux Proxy',
      body: '后端服务文件不存在',
    }).show();
    return false;
  }
  
  for (let retry = 0; retry < MAX_RETRY; retry++) {
    try {
      backendProcess = spawn(backendPath, [], {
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
    console.log('Stopping backend...');
    backendProcess.kill();
    backendProcess = null;
  }
}

// 忽略 SSL 证书错误（用于开发和自签名证书环境）
app.commandLine.appendSwitch('ignore-certificate-errors');
app.commandLine.appendSwitch('allow-insecure-localhost');
app.commandLine.appendSwitch('disable-features', 'CertificateTransparency');
app.commandLine.appendSwitch('unsafely-treat-insecure-origin-as-secure', 'https://www.aldus.cn');
app.commandLine.appendSwitch('disable-web-security');

app.whenReady().then(async () => {
  console.log('[App] Starting application...');
  
  const backendStarted = await startBackend();
  
  if (backendStarted) {
    console.log('[App] Backend ready, creating window...');
    createWindow();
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
    // app.quit();
  }
});

app.on('before-quit', async () => {
  (app as any).isQuiting = true;
  stopBackend();
  // 退出时恢复系统代理设置
  await setSystemProxy(false, 8080, 'http');
});

// IPC Handlers
ipcMain.handle('get-app-version', () => {
  return app.getVersion();
});

ipcMain.handle('show-notification', (event, title: string, body: string) => {
  new Notification({ title, body }).show();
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

ipcMain.handle('update-connection-status', (event, connected: boolean, serverName: string) => {
  isConnected = connected;
  currentServerName = serverName;
  updateTrayMenu();
  
  if (connected) {
    new Notification({
      title: 'Aldux Proxy',
      body: `已连接到 ${serverName}`,
    }).show();
  } else {
    new Notification({
      title: 'Aldux Proxy',
      body: '已断开连接',
    }).show();
  }
});

// Windows 系统代理配置
async function setWindowsProxy(enabled: boolean, port: number, proxyType: 'http' | 'socks5'): Promise<boolean> {
  try {
    const proxyServer = `127.0.0.1:${port}`;
    
    console.log(`[DEBUG] setWindowsProxy called: enabled=${enabled}, port=${port}, proxyType=${proxyType}`);
    console.log(`[DEBUG] proxyServer: ${proxyServer}`);
    
    if (enabled) {
      if (proxyType === 'http') {
        console.log('[DEBUG] Setting HTTP proxy');
        console.log('[DEBUG] Executing: reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable /t REG_DWORD /d 1 /f');
        await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable /t REG_DWORD /d 1 /f`);
        console.log('[DEBUG] ProxyEnable set successfully');
        
        console.log(`[DEBUG] Executing: reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyServer /t REG_SZ /d "${proxyServer}" /f`);
        await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyServer /t REG_SZ /d "${proxyServer}" /f`);
        console.log('[DEBUG] ProxyServer set successfully');
        
        await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyOverride /t REG_SZ /d "localhost;127.0.0.1;<local>" /f`);
        console.log('[DEBUG] ProxyOverride set successfully');
      } else {
        console.log('[DEBUG] Setting SOCKS5 proxy');
        await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable /t REG_DWORD /d 1 /f`);
        console.log('[DEBUG] ProxyEnable set to 1 for SOCKS5');
        
        await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksEnable /t REG_DWORD /d 1 /f`);
        console.log('[DEBUG] SocksEnable set successfully');
        
        await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksServer /t REG_SZ /d "${proxyServer}" /f`);
        console.log('[DEBUG] SocksServer set successfully');
        
        await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyOverride /t REG_SZ /d "localhost;127.0.0.1;<local>" /f`);
        console.log('[DEBUG] ProxyOverride set successfully');
      }
      
      await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
      console.log('[DEBUG] System proxy refreshed');
    } else {
      console.log('[DEBUG] Disabling proxy');
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable /t REG_DWORD /d 0 /f`);
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksEnable /t REG_DWORD /d 0 /f`);
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyServer /t REG_SZ /d "" /f`);
      await execAsync(`reg add "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v SocksServer /t REG_SZ /d "" /f`);
      
      await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
    }
    
    console.log(`Windows system proxy ${enabled ? 'enabled' : 'disabled'} successfully (${proxyType})`);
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
  return await setSystemProxy(enabled, port, proxyType);
});

ipcMain.handle('get-system-proxy-status', async () => {
  return await getSystemProxyStatus();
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
