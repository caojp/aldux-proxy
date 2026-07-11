"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
const electron_1 = require("electron");
const child_process_1 = require("child_process");
const path_1 = __importDefault(require("path"));
const os_1 = __importDefault(require("os"));
const util_1 = require("util");
const execAsync = (0, util_1.promisify)(child_process_1.exec);
let mainWindow = null;
let tray = null;
let backendProcess = null;
let isConnected = false;
let currentServerName = '';
const isDev = process.env.NODE_ENV === 'development';
electron_1.app.isQuiting = false;
process.on('uncaughtException', (error) => {
    console.error('Uncaught Exception:', error);
});
process.on('unhandledRejection', (reason, promise) => {
    console.error('Unhandled Rejection at:', promise, 'reason:', reason);
});
function createWindow() {
    // 隐藏默认菜单栏
    electron_1.Menu.setApplicationMenu(null);
    const iconPath = path_1.default.join(__dirname, '../renderer/public/icon.png');
    const windowOptions = {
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
            preload: path_1.default.join(__dirname, 'preload.js'),
        },
    };
    const fs = require('fs');
    try {
        if (fs.existsSync(iconPath)) {
            windowOptions.icon = iconPath;
        }
    }
    catch (e) {
        console.log('Icon file not found, using default icon');
    }
    mainWindow = new electron_1.BrowserWindow(windowOptions);
    mainWindow.webContents.on('did-fail-load', (event, errorCode, errorDescription, validatedURL) => {
        console.error('Page load failed:', errorCode, errorDescription, validatedURL);
    });
    mainWindow.webContents.on('render-process-gone', (event, details) => {
        console.error('Render process gone:', details);
    });
    mainWindow.webContents.on('console-message', (event, level, message, line, sourceId) => {
        console.log(`Renderer [${level}]: ${message} (${sourceId}:${line})`);
    });
    const rendererPath = path_1.default.join(__dirname, '../renderer/index.html');
    console.log('Loading renderer from:', rendererPath);
    console.log('File exists:', fs.existsSync(rendererPath));
    if (isDev) {
        mainWindow.loadURL('http://localhost:5173');
        mainWindow.webContents.openDevTools();
    }
    else {
        mainWindow.loadFile(rendererPath).catch(err => {
            console.error('Failed to load file:', err);
        });
        mainWindow.webContents.openDevTools();
    }
    mainWindow.on('close', (event) => {
        if (!electron_1.app.isQuiting) {
            event.preventDefault();
            mainWindow?.hide();
        }
    });
    mainWindow.on('closed', () => {
        mainWindow = null;
    });
}
function updateTrayMenu() {
    if (!tray)
        return;
    const contextMenu = electron_1.Menu.buildFromTemplate([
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
                electron_1.app.isQuiting = true;
                stopBackend();
                electron_1.app.quit();
            },
        },
    ]);
    tray.setContextMenu(contextMenu);
    tray.setToolTip(`Aldux Proxy ${isConnected ? '- 已连接' : '- 未连接'}`);
}
function createTray() {
    const iconPath = path_1.default.join(__dirname, '../renderer/public/icon.png');
    const fs = require('fs');
    try {
        if (fs.existsSync(iconPath)) {
            const trayIcon = electron_1.nativeImage.createFromPath(iconPath).resize({ width: 16, height: 16 });
            tray = new electron_1.Tray(trayIcon);
            updateTrayMenu();
            tray.on('click', () => {
                if (mainWindow?.isVisible()) {
                    mainWindow.hide();
                }
                else {
                    mainWindow?.show();
                }
            });
        }
        else {
            console.log('Tray icon not found, skipping tray creation');
        }
    }
    catch (e) {
        console.log('Error creating tray:', e);
    }
}
function startBackend() {
    const platform = os_1.default.platform();
    let backendPath;
    if (isDev) {
        backendPath = path_1.default.join(__dirname, '..', 'go-backend', 'aldux-proxy-backend.exe');
    }
    else {
        backendPath = path_1.default.join(process.resourcesPath, 'go-backend', 'aldux-proxy-backend.exe');
    }
    console.log('Starting backend from:', backendPath);
    const fs = require('fs');
    if (!fs.existsSync(backendPath)) {
        console.error('Backend executable not found:', backendPath);
        return;
    }
    try {
        backendProcess = (0, child_process_1.spawn)(backendPath, [], {
            detached: false,
            stdio: 'pipe',
        });
        backendProcess.stdout?.on('data', (data) => {
            console.log('Backend stdout:', data.toString());
        });
        backendProcess.stderr?.on('data', (data) => {
            console.error('Backend stderr:', data.toString());
        });
        backendProcess.on('error', (err) => {
            console.error('Failed to start backend:', err);
        });
        backendProcess.on('close', (code) => {
            console.log(`Backend process exited with code ${code}`);
        });
        console.log('Backend started successfully');
    }
    catch (err) {
        console.error('Error starting backend:', err);
    }
}
function stopBackend() {
    if (backendProcess) {
        console.log('Stopping backend...');
        backendProcess.kill();
        backendProcess = null;
    }
}
electron_1.app.whenReady().then(() => {
    startBackend();
    createWindow();
    createTray();
    electron_1.app.on('activate', () => {
        if (electron_1.BrowserWindow.getAllWindows().length === 0) {
            createWindow();
        }
    });
});
electron_1.app.on('window-all-closed', () => {
    if (process.platform !== 'darwin') {
        // app.quit();
    }
});
electron_1.app.on('before-quit', async () => {
    electron_1.app.isQuiting = true;
    stopBackend();
    // 退出时恢复系统代理设置
    await setSystemProxy(false, 8080, 'http');
});
// IPC Handlers
electron_1.ipcMain.handle('get-app-version', () => {
    return electron_1.app.getVersion();
});
electron_1.ipcMain.handle('show-notification', (event, title, body) => {
    new electron_1.Notification({ title, body }).show();
});
electron_1.ipcMain.handle('minimize-window', () => {
    mainWindow?.minimize();
});
electron_1.ipcMain.handle('maximize-window', () => {
    if (mainWindow?.isMaximized()) {
        mainWindow.unmaximize();
    }
    else {
        mainWindow?.maximize();
    }
});
electron_1.ipcMain.handle('close-window', () => {
    mainWindow?.close();
});
electron_1.ipcMain.handle('update-connection-status', (event, connected, serverName) => {
    isConnected = connected;
    currentServerName = serverName;
    updateTrayMenu();
    if (connected) {
        new electron_1.Notification({
            title: 'Aldux Proxy',
            body: `已连接到 ${serverName}`,
        }).show();
    }
    else {
        new electron_1.Notification({
            title: 'Aldux Proxy',
            body: '已断开连接',
        }).show();
    }
});
// Windows 系统代理配置
async function setWindowsProxy(enabled, port, proxyType) {
    try {
        const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
        if (enabled) {
            // SOCKS5 需要 socks= 前缀，HTTP 直接写地址
            const proxyServerValue = proxyType === 'socks5' ? `socks=127.0.0.1:${port}` : `127.0.0.1:${port}`;
            console.log(`[DEBUG] setWindowsProxy: enabled=${enabled}, port=${port}, proxyType=${proxyType}, value=${proxyServerValue}`);
            await execAsync(`reg add "${regBase}" /v ProxyEnable /t REG_DWORD /d 1 /f`);
            await execAsync(`reg add "${regBase}" /v ProxyServer /t REG_SZ /d "${proxyServerValue}" /f`);
            await execAsync(`reg add "${regBase}" /v ProxyOverride /t REG_SZ /d "localhost;127.0.0.1;<local>" /f`);
            // 清理之前错误设置的非标准键
            try { await execAsync(`reg delete "${regBase}" /v SocksEnable /f`); } catch (e) {}
            try { await execAsync(`reg delete "${regBase}" /v SocksServer /f`); } catch (e) {}
            await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
        }
        else {
            await execAsync(`reg add "${regBase}" /v ProxyEnable /t REG_DWORD /d 0 /f`);
            await execAsync(`reg add "${regBase}" /v ProxyServer /t REG_SZ /d "" /f`);
            try { await execAsync(`reg delete "${regBase}" /v SocksEnable /f`); } catch (e) {}
            try { await execAsync(`reg delete "${regBase}" /v SocksServer /f`); } catch (e) {}
            await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
        }
        console.log(`Windows system proxy ${enabled ? 'enabled' : 'disabled'} successfully (${proxyType})`);
        return true;
    }
    catch (error) {
        console.error('Failed to set Windows system proxy:', error);
        return false;
    }
}
// macOS 系统代理配置
async function setMacOSProxy(enabled, httpPort, socksPort) {
    try {
        // 获取主要网络服务
        const { stdout: networkServices } = await execAsync('networksetup -listallnetworkservices');
        const services = networkServices.split('\n').filter((s) => s && !s.includes('*'));
        if (services.length === 0) {
            console.error('No network services found on macOS');
            return false;
        }
        for (const service of services) {
            const serviceName = service.trim();
            if (!serviceName)
                continue;
            try {
                if (enabled) {
                    // 设置 HTTP 代理
                    await execAsync(`networksetup -setwebproxy "${serviceName}" 127.0.0.1 ${httpPort}`);
                    await execAsync(`networksetup -setwebproxystate "${serviceName}" on`);
                    // 设置 HTTPS 代理
                    await execAsync(`networksetup -setsecurewebproxy "${serviceName}" 127.0.0.1 ${httpPort}`);
                    await execAsync(`networksetup -setsecurewebproxystate "${serviceName}" on`);
                    // 设置 SOCKS 代理
                    await execAsync(`networksetup -setsocksfirewallproxy "${serviceName}" 127.0.0.1 ${socksPort}`);
                    await execAsync(`networksetup -setsocksfirewallproxystate "${serviceName}" on`);
                    // 设置绕过代理的域名
                    await execAsync(`networksetup -setproxybypassdomains "${serviceName}" "localhost" "127.0.0.1" "*.local"`);
                }
                else {
                    // 关闭 HTTP 代理
                    await execAsync(`networksetup -setwebproxystate "${serviceName}" off`);
                    // 关闭 HTTPS 代理
                    await execAsync(`networksetup -setsecurewebproxystate "${serviceName}" off`);
                    // 关闭 SOCKS 代理
                    await execAsync(`networksetup -setsocksfirewallproxystate "${serviceName}" off`);
                }
            }
            catch (err) {
                console.warn(`Failed to set proxy for service ${serviceName}:`, err);
            }
        }
        console.log(`macOS system proxy ${enabled ? 'enabled' : 'disabled'} successfully`);
        return true;
    }
    catch (error) {
        console.error('Failed to set macOS system proxy:', error);
        return false;
    }
}
// Linux 系统代理配置 (GNOME/KDE)
async function setLinuxProxy(enabled, httpPort, socksPort) {
    try {
        const proxyURL = `http://127.0.0.1:${httpPort}`;
        const socksURL = `socks://127.0.0.1:${socksPort}`;
        if (enabled) {
            // 尝试设置 GNOME 代理
            try {
                await execAsync(`gsettings set org.gnome.system.proxy mode 'manual'`);
                await execAsync(`gsettings set org.gnome.system.proxy.http host '127.0.0.1'`);
                await execAsync(`gsettings set org.gnome.system.proxy.http port ${httpPort}`);
                await execAsync(`gsettings set org.gnome.system.proxy.https host '127.0.0.1'`);
                await execAsync(`gsettings set org.gnome.system.proxy.https port ${httpPort}`);
                await execAsync(`gsettings set org.gnome.system.proxy.socks host '127.0.0.1'`);
                await execAsync(`gsettings set org.gnome.system.proxy.socks port ${socksPort}`);
                await execAsync(`gsettings set org.gnome.system.proxy ignore-hosts "['localhost', '127.0.0.0/8', '*.local']"`);
                console.log('GNOME proxy settings applied');
            }
            catch (err) {
                console.log('GNOME settings not available, trying KDE');
            }
            // 尝试设置 KDE 代理
            try {
                await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 1`);
                await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'httpProxy' '${proxyURL}'`);
                await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'httpsProxy' '${proxyURL}'`);
                await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'socksProxy' '${socksURL}'`);
                console.log('KDE proxy settings applied');
            }
            catch (err) {
                console.log('KDE settings not available');
            }
            // 设置环境变量 (当前会话)
            process.env.HTTP_PROXY = proxyURL;
            process.env.HTTPS_PROXY = proxyURL;
            process.env.SOCKS_PROXY = socksURL;
            process.env.NO_PROXY = 'localhost,127.0.0.1,*.local';
        }
        else {
            // 禁用 GNOME 代理
            try {
                await execAsync(`gsettings set org.gnome.system.proxy mode 'none'`);
                console.log('GNOME proxy settings disabled');
            }
            catch (err) {
                console.log('GNOME settings not available');
            }
            // 禁用 KDE 代理
            try {
                await execAsync(`kwriteconfig5 --file kioslaverc --group 'Proxy Settings' --key 'ProxyType' 0`);
                console.log('KDE proxy settings disabled');
            }
            catch (err) {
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
    }
    catch (error) {
        console.error('Failed to set Linux system proxy:', error);
        return false;
    }
}
// 跨平台系统代理配置
async function setSystemProxy(enabled, port, proxyType) {
    const platform = os_1.default.platform();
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
async function getWindowsProxyStatus() {
    try {
        const { stdout } = await execAsync(`reg query "HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings" /v ProxyEnable`);
        const match = stdout.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
        const enabled = match ? match[1] === '1' : false;
        return { enabled, supported: true };
    }
    catch (error) {
        console.error('Failed to get Windows proxy status:', error);
        return { enabled: false, supported: true };
    }
}
// 获取 macOS 代理状态
async function getMacOSProxyStatus() {
    try {
        const { stdout } = await execAsync('networksetup -listallnetworkservices');
        const services = stdout.split('\n').filter((s) => s && !s.includes('*'));
        if (services.length === 0) {
            return { enabled: false, supported: true };
        }
        // 检查第一个服务的代理状态
        const serviceName = services[0].trim();
        const { stdout: proxyStatus } = await execAsync(`networksetup -getwebproxy "${serviceName}"`);
        const enabled = proxyStatus.includes('Enabled: Yes');
        return { enabled, supported: true };
    }
    catch (error) {
        console.error('Failed to get macOS proxy status:', error);
        return { enabled: false, supported: true };
    }
}
// 获取 Linux 代理状态
async function getLinuxProxyStatus() {
    try {
        // 检查 GNOME 代理设置
        try {
            const { stdout } = await execAsync('gsettings get org.gnome.system.proxy mode');
            const enabled = stdout.includes('manual');
            return { enabled, supported: true };
        }
        catch (err) {
            console.log('GNOME settings not available');
        }
        // 检查环境变量
        const enabled = !!process.env.HTTP_PROXY || !!process.env.HTTPS_PROXY;
        return { enabled, supported: true };
    }
    catch (error) {
        console.error('Failed to get Linux proxy status:', error);
        return { enabled: false, supported: true };
    }
}
// 获取系统代理状态
async function getSystemProxyStatus() {
    const platform = os_1.default.platform();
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
electron_1.ipcMain.handle('set-system-proxy', async (event, enabled, port, proxyType) => {
    return await setSystemProxy(enabled, port, proxyType);
});
electron_1.ipcMain.handle('get-system-proxy-status', async () => {
    return await getSystemProxyStatus();
});
// Prevent multiple instances
const gotTheLock = electron_1.app.requestSingleInstanceLock();
if (!gotTheLock) {
    electron_1.app.quit();
}
else {
    electron_1.app.on('second-instance', () => {
        if (mainWindow) {
            if (mainWindow.isMinimized())
                mainWindow.restore();
            mainWindow.show();
            mainWindow.focus();
        }
    });
}
