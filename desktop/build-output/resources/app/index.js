"use strict";
var __importDefault = (this && this.__importDefault) || function (mod) {
    return (mod && mod.__esModule) ? mod : { "default": mod };
};
Object.defineProperty(exports, "__esModule", { value: true });
const electron_1 = require("electron");
const child_process_1 = require("child_process");
const path_1 = __importDefault(require("path"));
const os_1 = __importDefault(require("os"));
const fs_1 = __importDefault(require("fs"));
const net_1 = __importDefault(require("net"));
const util_1 = require("util");
const execAsync = (0, util_1.promisify)(child_process_1.exec);
let mainWindow = null;
let tray = null;
let backendProcess = null;
let isConnected = false;
let currentServerName = '';
let lastConnectionErrorMessage = '';
// 关闭到托盘：true=点击X最小化到托盘，false=直接退出
let closeToTray = true;
// 是否由本应用设置了系统代理（用于启动时清理残留判断）
let didSetSystemProxy = false;
// 最后一次系统代理配置值（断开恢复用）
let lastProxyPort = 7890;
let lastProxyType = 'http';
// 清理互斥锁，避免重复并发清理
let cleanupRunning = false;
const isDev = !electron_1.app.isPackaged;
electron_1.app.isQuiting = false;
function createWindow() {
    // Hide the top menu bar in packaged builds; keep it in dev for easier debugging
    if (!isDev) {
        electron_1.Menu.setApplicationMenu(null);
    }
    // Resolve renderer index.html path:
    //   Dev layout:    <project>/dist/main/index.js  →  ../renderer/index.html
    //   Packaged:      app/resources/app/index.js     →  ./index.html (flat layout)
    const htmlInDev = path_1.default.join(__dirname, '../renderer/index.html');
    const htmlPackaged = path_1.default.join(__dirname, 'index.html');
    const rendererHtml = fs_1.default.existsSync(htmlPackaged) ? htmlPackaged : htmlInDev;
    // Resolve window icon: try packaged first (icon.png next to index.js), fall back to dev path
    const iconInDev = path_1.default.join(__dirname, '../renderer/public/icon.png');
    const iconPackaged = path_1.default.join(__dirname, 'icon.png');
    const windowIcon = fs_1.default.existsSync(iconPackaged) ? iconPackaged : iconInDev;
    mainWindow = new electron_1.BrowserWindow({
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
        icon: fs_1.default.existsSync(windowIcon) ? windowIcon : undefined,
    });
    if (isDev) {
        mainWindow.loadURL('http://localhost:5173');
        mainWindow.webContents.openDevTools();
    }
    else {
        mainWindow.loadFile(rendererHtml);
    }
    mainWindow.on('close', (event) => {
        if (closeToTray && !electron_1.app.isQuiting) {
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
    if (!tray)
        return;
    const contextMenu = electron_1.Menu.buildFromTemplate([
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
                electron_1.app.isQuiting = true;
                stopBackend();
                electron_1.app.quit();
            },
        },
    ]);
    tray.setContextMenu(contextMenu);
    const base = 'Aldux Proxy';
    let tip;
    if (isConnected) {
        tip = `${base} - Connected${currentServerName ? ` to ${currentServerName}` : ''}`;
    }
    else if (lastConnectionErrorMessage) {
        // Keep tray tooltip compact — Windows tooltip has a soft limit of ~128 chars
        const clipped = lastConnectionErrorMessage.length > 96
            ? lastConnectionErrorMessage.slice(0, 96) + '...'
            : lastConnectionErrorMessage;
        tip = `${base} - Disconnected (Last error: ${clipped})`;
    }
    else {
        tip = `${base} - Disconnected`;
    }
    tray.setToolTip(tip);
}
function createTray() {
    let trayIcon;
    // Try packaged icon first (flat layout), fall back to dev layout
    const iconPackaged = path_1.default.join(__dirname, 'icon.png');
    const iconInDev = path_1.default.join(__dirname, '../renderer/public/icon.png');
    const trayIconPackagedSmall = path_1.default.join(__dirname, 'tray-icon.png');
    const trayIconDevSmall = path_1.default.join(__dirname, '../renderer/public/tray-icon.png');
    let iconPath = '';
    let traySize = 16;
    if (fs_1.default.existsSync(trayIconPackagedSmall)) {
        iconPath = trayIconPackagedSmall;
    }
    else if (fs_1.default.existsSync(trayIconDevSmall)) {
        iconPath = trayIconDevSmall;
    }
    else if (fs_1.default.existsSync(iconPackaged)) {
        iconPath = iconPackaged;
        traySize = 32;
    }
    else if (fs_1.default.existsSync(iconInDev)) {
        iconPath = iconInDev;
        traySize = 32;
    }
    if (iconPath) {
        trayIcon = electron_1.nativeImage.createFromPath(iconPath).resize({ width: traySize, height: traySize });
    }
    else {
        // Build a simple default icon: 16x16 solid blue square
        trayIcon = electron_1.nativeImage.createEmpty();
        const size = 16;
        const buffer = Buffer.alloc(size * size * 4);
        for (let i = 0; i < size * size; i++) {
            // RGBA, blue
            buffer[i * 4] = 66; // R
            buffer[i * 4 + 1] = 133; // G
            buffer[i * 4 + 2] = 244; // B
            buffer[i * 4 + 3] = 255; // A
        }
        trayIcon = electron_1.nativeImage.createFromBuffer(buffer, { width: size, height: size });
    }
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
const DEFAULT_BACKEND_PORT = 18080;
const MAX_RETRY = 3;
const RETRY_DELAY = 2000;
let backendPort = DEFAULT_BACKEND_PORT;
function getConfigPath() {
    return path_1.default.join(electron_1.app.getPath('userData'), 'config.json');
}
function loadBackendConfig() {
    try {
        const cfgPath = getConfigPath();
        if (fs_1.default.existsSync(cfgPath)) {
            const raw = fs_1.default.readFileSync(cfgPath, 'utf8');
            const parsed = JSON.parse(raw);
            if (typeof parsed.backendPort === 'number' && parsed.backendPort > 0 && parsed.backendPort < 65536) {
                return { backendPort: parsed.backendPort };
            }
        }
    }
    catch (e) {
        console.warn('[Config] Failed to load backend config:', e);
    }
    return { backendPort: DEFAULT_BACKEND_PORT };
}
function saveBackendConfig(cfg) {
    try {
        const cfgPath = getConfigPath();
        fs_1.default.mkdirSync(path_1.default.dirname(cfgPath), { recursive: true });
        fs_1.default.writeFileSync(cfgPath, JSON.stringify(cfg, null, 2), 'utf8');
        console.log('[Config] Saved backend config:', cfg);
    }
    catch (e) {
        console.error('[Config] Failed to save backend config:', e);
    }
}
// Read port synchronously at startup
backendPort = loadBackendConfig().backendPort;
async function waitForBackend() {
    return new Promise((resolve) => {
        let attempts = 0;
        const checkInterval = setInterval(() => {
            attempts++;
            const socket = net_1.default.createConnection(backendPort, '127.0.0.1', () => {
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
function findBackendPath() {
    const possiblePaths = [
        path_1.default.join(process.resourcesPath, 'go-backend', 'aldux-proxy-backend.exe'),
        path_1.default.join(process.resourcesPath, 'app', 'go-backend', 'aldux-proxy-backend.exe'),
        path_1.default.join(path_1.default.dirname(process.execPath), 'resources', 'go-backend', 'aldux-proxy-backend.exe'),
        path_1.default.join(path_1.default.dirname(process.execPath), 'go-backend', 'aldux-proxy-backend.exe'),
        path_1.default.join(__dirname, 'go-backend', 'aldux-proxy-backend.exe'),
        path_1.default.join(__dirname, '..', 'go-backend', 'aldux-proxy-backend.exe'),
        path_1.default.join(__dirname, '..', '..', 'aldux-proxy-backend.exe'),
        path_1.default.join(__dirname, 'aldux-proxy-backend.exe'),
        path_1.default.join(process.cwd(), 'aldux-proxy-backend.exe'),
    ];
    for (const p of possiblePaths) {
        if (fs_1.default.existsSync(p)) {
            console.log('[Backend] Found backend at:', p);
            return p;
        }
        console.log('[Backend] Checking path:', p);
    }
    return '';
}
async function startBackend() {
    const platform = os_1.default.platform();
    let backendPath;
    if (isDev) {
        backendPath = path_1.default.join(__dirname, '..', '..', 'aldux-proxy-backend.exe');
    }
    else {
        backendPath = findBackendPath();
    }
    console.log('[Backend] Starting backend from:', backendPath);
    if (!backendPath || !fs_1.default.existsSync(backendPath)) {
        console.error('[Backend] Backend executable not found');
        new electron_1.Notification({
            title: 'Aldux Proxy',
            body: '后端服务文件不存在，请确保 aldux-proxy-backend.exe 在正确位置',
        }).show();
        return false;
    }
    for (let retry = 0; retry < MAX_RETRY; retry++) {
        try {
            backendProcess = (0, child_process_1.spawn)(backendPath, ['-port', `:${backendPort}`], {
                detached: false,
                stdio: 'pipe',
                cwd: path_1.default.dirname(backendPath),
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
                if (code !== 0 && !electron_1.app.isQuiting) {
                    console.log('[Backend] Restarting backend...');
                    startBackend();
                }
            });
            console.log('[Backend] Waiting for backend to be ready...');
            const ready = await waitForBackend();
            if (ready) {
                console.log('[Backend] Backend started successfully');
                return true;
            }
            else {
                console.error('[Backend] Backend failed to start after waiting');
                if (backendProcess) {
                    backendProcess.kill();
                    backendProcess = null;
                }
            }
        }
        catch (err) {
            console.error('[Backend] Error starting backend:', err);
        }
        if (retry < MAX_RETRY - 1) {
            console.log(`[Backend] Retrying... (${retry + 1}/${MAX_RETRY})`);
            await new Promise(resolve => setTimeout(resolve, RETRY_DELAY));
        }
    }
    console.error('[Backend] Failed to start backend after all retries');
    new electron_1.Notification({
        title: 'Aldux Proxy',
        body: '后端服务启动失败，请检查日志',
    }).show();
    return false;
}
function stopBackend() {
    if (backendProcess) {
        const pid = backendProcess.pid;
        console.log(`Stopping backend and child processes (PID: ${pid})...`);
        backendProcess = null;
        if (pid) {
            // taskkill /T /F 杀死进程树：backend 及其子进程（client）
            try {
                (0, child_process_1.execSync)(`taskkill /PID ${pid} /T /F`, { stdio: 'ignore' });
                console.log(`[Backend] Process tree killed (PID: ${pid})`);
            }
            catch (e) {
                console.error('[Backend] Failed to kill process tree:', e);
            }
        }
    }
}
// 统一清理系统代理：不管当前是否"连接"只要 set 过就还原，避免关机/掉电残留
async function cleanupSystemProxy() {
    if (cleanupRunning)
        return false;
    cleanupRunning = true;
    try {
        const platform = os_1.default.platform();
        if (platform === 'win32') {
            try {
                const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
                let proxyEnable = false;
                let proxyServer = '';
                try {
                    const { stdout: out1 } = await execAsync(`reg query "${regBase}" /v ProxyEnable`);
                    const m = out1.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
                    proxyEnable = m ? m[1] === '1' : false;
                }
                catch { }
                try {
                    const { stdout: out2 } = await execAsync(`reg query "${regBase}" /v ProxyServer`);
                    const m2 = out2.match(/ProxyServer\s+REG_SZ\s+(.+)/i);
                    proxyServer = m2 ? m2[1].trim() : '';
                }
                catch { }
                // 仅当是指向本机(本应用客户端)的代理才清理，避免破坏用户原本的公司代理等设置
                const isOurProxy = proxyEnable && /^(127\.0\.0\.1|localhost):\d+$/i.test(proxyServer);
                if (isOurProxy || didSetSystemProxy) {
                    await setWindowsProxy(false, lastProxyPort, lastProxyType);
                    didSetSystemProxy = false;
                    console.log('[Proxy] Cleaned residual system proxy settings');
                    return true;
                }
                else if (proxyEnable) {
                    console.log('[Proxy] Detected existing system proxy (not ours), skip:', proxyServer);
                }
            }
            catch (e) {
                console.warn('[Proxy] cleanupSystemProxy error:', e);
            }
        }
        else {
            await setSystemProxy(false, lastProxyPort, lastProxyType);
            didSetSystemProxy = false;
            return true;
        }
        return false;
    }
    finally {
        cleanupRunning = false;
    }
}
// 启动时：检测上次关机/睡眠遗留的 ProxyEnable=1，如果是指向本机的就自动清理
async function autoFixStaleProxyOnStartup() {
    const platform = os_1.default.platform();
    if (platform !== 'win32')
        return;
    try {
        const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
        let proxyEnable = false;
        let proxyServer = '';
        try {
            const { stdout: out1 } = await execAsync(`reg query "${regBase}" /v ProxyEnable`);
            const m = out1.match(/ProxyEnable\s+REG_DWORD\s+0x(\d+)/i);
            proxyEnable = m ? m[1] === '1' : false;
        }
        catch { }
        try {
            const { stdout: out2 } = await execAsync(`reg query "${regBase}" /v ProxyServer`);
            const m2 = out2.match(/ProxyServer\s+REG_SZ\s+(.+)/i);
            proxyServer = m2 ? m2[1].trim() : '';
        }
        catch { }
        const isLocalProxy = proxyEnable && /^(127\.0\.0\.1|localhost):\d+$/i.test(proxyServer);
        if (isLocalProxy) {
            console.warn('[Proxy] Stale local proxy detected on startup (ProxyEnable=1, server=', proxyServer, '). Auto-fixing.');
            await setWindowsProxy(false, 7890, 'http');
            new electron_1.Notification({
                title: 'Aldux Proxy',
                body: '检测到上次未关闭的系统代理残留，已自动修复',
            }).show();
        }
    }
    catch (e) {
        console.warn('[Proxy] autoFixStaleProxyOnStartup error:', e);
    }
}
// 忽略 SSL 证书错误（用于开发和自签名证书环境）
electron_1.app.commandLine.appendSwitch('ignore-certificate-errors');
electron_1.app.commandLine.appendSwitch('allow-insecure-localhost');
electron_1.app.commandLine.appendSwitch('disable-features', 'CertificateTransparency');
electron_1.app.commandLine.appendSwitch('unsafely-treat-insecure-origin-as-secure', 'https://www.aldus.cn');
electron_1.app.commandLine.appendSwitch('disable-web-security');
electron_1.app.whenReady().then(async () => {
    console.log('[App] Starting application...');
    // 启动第一时间先尝试修复上一次关机/睡眠留下的脏代理
    await autoFixStaleProxyOnStartup();
    // 电源事件：睡眠/锁屏/唤醒检测
    try {
        electron_1.powerMonitor.on('suspend', async () => {
            console.log('[Power] System will sleep, cleaning proxy');
            await cleanupSystemProxy();
        });
        electron_1.powerMonitor.on('lock-screen', async () => {
            // 锁屏时若已经断开，额外清理一次避免异常
            if (!isConnected)
                await cleanupSystemProxy();
        });
        electron_1.powerMonitor.on('resume', async () => {
            console.log('[Power] System resumed, re-checking proxy state');
            if (!isConnected)
                await cleanupSystemProxy();
        });
    }
    catch (e) {
        console.warn('[Power] monitor register failed:', e);
    }
    const backendStarted = await startBackend();
    if (backendStarted) {
        console.log('[App] Backend ready, creating window...');
        createWindow();
    }
    else {
        console.error('[App] Failed to start backend, exiting...');
        setTimeout(() => {
            electron_1.app.quit();
        }, 3000);
        return;
    }
    createTray();
    electron_1.app.on('activate', () => {
        if (electron_1.BrowserWindow.getAllWindows().length === 0) {
            createWindow();
        }
    });
});
electron_1.app.on('window-all-closed', () => {
    if (process.platform !== 'darwin') {
        electron_1.app.quit();
    }
});
electron_1.app.on('before-quit', (e) => {
    electron_1.app.isQuiting = true;
    // 防止退出还没异步清理完就被干掉
    if (!electron_1.app._quitHeld) {
        e.preventDefault();
        electron_1.app._quitHeld = true;
        // 后台执行清理，完成后退出
        (async () => {
            try {
                await cleanupSystemProxy();
            }
            catch (err) {
                console.warn('[Exit] cleanupSystemProxy error:', err);
            }
            stopBackend();
            if (tray) {
                tray.destroy();
                tray = null;
            }
            // 真正退出
            electron_1.app.quit();
        })();
    }
});
// IPC Handlers
electron_1.ipcMain.handle('get-app-version', () => {
    return electron_1.app.getVersion();
});
// Cross-platform desktop notification (native system toast).
// Renderer triggers this explicitly for connection errors / generic hints.
electron_1.ipcMain.handle('show-notification', (_event, title, body) => {
    try {
        const safeTitle = typeof title === 'string' && title.length > 0 ? title : 'Aldux Proxy';
        const safeBody = typeof body === 'string' ? body : '';
        new electron_1.Notification({ title: safeTitle, body: safeBody }).show();
        return true;
    }
    catch (e) {
        console.warn('[show-notification] failed to show native notification:', e?.message || e);
        return false;
    }
});
// Returns the backend API port currently in use (read from config.json at startup)
electron_1.ipcMain.handle('get-backend-port', () => {
    return backendPort;
});
// Updates the backend API port in config.json and returns whether restart is needed
electron_1.ipcMain.handle('set-backend-port', (_event, port) => {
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
electron_1.ipcMain.handle('set-close-to-tray', (event, enabled) => {
    closeToTray = enabled;
    console.log(`[Settings] closeToTray = ${closeToTray}`);
});
electron_1.ipcMain.handle('update-connection-status', (event, connected, serverName, errorMessage, notifyOnError = true) => {
    isConnected = connected;
    currentServerName = connected ? (serverName || '') : '';
    if (connected) {
        // New successful connection → clear the persisted last error so tray
        // tooltip / future "disconnected" banners don't show stale errors.
        lastConnectionErrorMessage = '';
        updateTrayMenu();
        try {
            new electron_1.Notification({
                title: 'Aldux Proxy',
                body: currentServerName ? `已连接到 ${currentServerName}` : '已连接',
            }).show();
        }
        catch { }
        return;
    }
    // Disconnected path: if an error was supplied, remember it for tray tooltip
    // and (optionally) push a native "failure" notification right away.
    const hasError = typeof errorMessage === 'string' && errorMessage.trim().length > 0;
    if (hasError) {
        lastConnectionErrorMessage = errorMessage;
        if (notifyOnError) {
            try {
                new electron_1.Notification({
                    title: 'Aldux Proxy - 连接失败',
                    body: errorMessage.length > 240 ? `${errorMessage.slice(0, 240)}...` : errorMessage,
                }).show();
            }
            catch { }
        }
    }
    else {
        lastConnectionErrorMessage = '';
        try {
            new electron_1.Notification({
                title: 'Aldux Proxy',
                body: '已断开连接',
            }).show();
        }
        catch { }
    }
    updateTrayMenu();
});
// Windows 系统代理配置
async function setWindowsProxy(enabled, port, proxyType) {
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
            try {
                await execAsync(`reg delete "${regBase}" /v SocksEnable /f`);
            }
            catch { }
            try {
                await execAsync(`reg delete "${regBase}" /v SocksServer /f`);
            }
            catch { }
            // 刷新系统设置
            await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
            console.log(`[DEBUG] System proxy enabled (${proxyType}: ${proxyServerValue})`);
        }
        else {
            // 禁用代理
            await execAsync(`reg add "${regBase}" /v ProxyEnable /t REG_DWORD /d 0 /f`);
            await execAsync(`reg add "${regBase}" /v ProxyServer /t REG_SZ /d "" /f`);
            try {
                await execAsync(`reg delete "${regBase}" /v SocksEnable /f`);
            }
            catch { }
            try {
                await execAsync(`reg delete "${regBase}" /v SocksServer /f`);
            }
            catch { }
            await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
            console.log('[DEBUG] System proxy disabled');
        }
        return true;
    }
    catch (error) {
        console.error('Failed to set Windows system proxy:', error.message || error);
        return false;
    }
}
// macOS 系统代理配置
async function setMacOSProxy(enabled, port, proxyType) {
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
                    if (proxyType === 'http') {
                        // 设置 HTTP 代理
                        await execAsync(`networksetup -setwebproxy "${serviceName}" 127.0.0.1 ${port}`);
                        await execAsync(`networksetup -setwebproxystate "${serviceName}" on`);
                        // 设置 HTTPS 代理
                        await execAsync(`networksetup -setsecurewebproxy "${serviceName}" 127.0.0.1 ${port}`);
                        await execAsync(`networksetup -setsecurewebproxystate "${serviceName}" on`);
                    }
                    else {
                        // 设置 SOCKS 代理
                        await execAsync(`networksetup -setsocksfirewallproxy "${serviceName}" 127.0.0.1 ${port}`);
                        await execAsync(`networksetup -setsocksfirewallproxystate "${serviceName}" on`);
                    }
                    // 设置绕过代理的域名
                    await execAsync(`networksetup -setproxybypassdomains "${serviceName}" "localhost" "127.0.0.1" "*.local"`);
                }
                else {
                    // 关闭 HTTP/HTTPS 代理
                    await execAsync(`networksetup -setwebproxystate "${serviceName}" off`);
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
async function setLinuxProxy(enabled, port, proxyType) {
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
    // 记录最后一次使用的端口/类型，便于清理时用
    lastProxyPort = port || 7890;
    lastProxyType = proxyType || 'http';
    const ok = await setSystemProxy(enabled, lastProxyPort, lastProxyType);
    if (ok && enabled)
        didSetSystemProxy = true;
    if (ok && !enabled)
        didSetSystemProxy = false;
    return ok;
});
electron_1.ipcMain.handle('get-system-proxy-status', async () => {
    return await getSystemProxyStatus();
});
// 读取 Windows 代理注册表完整信息
async function readWindowsProxyRegistry() {
    const items = [];
    const platform = os_1.default.platform();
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
        }
        catch { }
        try {
            const { stdout } = await execAsync(`reg query "${regBase}" /v ProxyServer`);
            const m2 = stdout.match(/ProxyServer\s+REG_SZ\s+(.+)/i);
            proxyServer = m2 ? m2[1].trim() : '';
        }
        catch { }
        try {
            const { stdout } = await execAsync(`reg query "${regBase}" /v ProxyOverride`);
            const m3 = stdout.match(/ProxyOverride\s+REG_SZ\s+(.+)/i);
            proxyOverride = m3 ? m3[1].trim() : '';
        }
        catch { }
        const isLocal = /^(127\.0\.0\.1|localhost):\d+$/i.test(proxyServer);
        const status = !proxyEnable ? 'success'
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
    }
    catch (e) {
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
async function resolveDNS(domain) {
    const dns = require('dns');
    const started = Date.now();
    // 方案1: dns.lookup (getaddrinfo) — 和系统 ping/浏览器使用相同的解析器
    const lookupResult = await new Promise((resolve) => {
        const timer = setTimeout(() => {
            resolve({ ok: false, ips: [], error: 'dns.lookup timeout (5s)' });
        }, 5000);
        dns.lookup(domain, { family: 4, all: true }, (err, addresses) => {
            clearTimeout(timer);
            if (err) {
                resolve({ ok: false, ips: [], error: err.message });
            }
            else {
                const ips = Array.isArray(addresses)
                    ? addresses.map((a) => typeof a === 'string' ? a : a.address).filter(Boolean)
                    : [typeof addresses === 'string' ? addresses : addresses?.address].filter(Boolean);
                resolve({ ok: ips.length > 0, ips, error: ips.length > 0 ? undefined : 'No addresses returned' });
            }
        });
    });
    if (lookupResult.ok && lookupResult.ips.length > 0) {
        return { ok: true, ips: lookupResult.ips, durationMs: Date.now() - started };
    }
    // 方案2: dns.resolve4 (c-ares) — 作为补充，可能拿到更多记录
    const resolveResult = await new Promise((resolve) => {
        const timer = setTimeout(() => {
            resolve({ ok: false, ips: [], error: 'dns.resolve4 timeout (3s)' });
        }, 3000);
        dns.resolve4(domain, (err, addresses) => {
            clearTimeout(timer);
            if (err) {
                resolve({ ok: false, ips: [], error: err.message });
            }
            else {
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
async function tcpPing(host, port, timeout = 5000) {
    const started = Date.now();
    return new Promise((resolve) => {
        let settled = false;
        let socket = null;
        const finish = (result) => {
            if (settled)
                return;
            settled = true;
            try {
                if (socket)
                    socket.destroy();
            }
            catch { }
            resolve(result);
        };
        const timer = setTimeout(() => {
            finish({ ok: false, error: `连接 ${host}:${port} 超时 (${timeout}ms)` });
        }, timeout);
        socket = net_1.default.createConnection({ host, port: Number(port) || 80 }, () => {
            const rtt = Date.now() - started;
            clearTimeout(timer);
            // 尝试拿 TTL
            (async () => {
                try {
                    let ttl;
                    if (os_1.default.platform() === 'win32') {
                        const { stdout } = await execAsync(`ping -n 1 -w ${timeout} "${host}"`, { timeout: timeout + 1000 });
                        const m = stdout.match(/TTL=(\d+)/i);
                        if (m)
                            ttl = parseInt(m[1], 10);
                    }
                    else {
                        try {
                            const { stdout } = await execAsync(`ping -c 1 -t 64 "${host}"`, { timeout: timeout + 1000 });
                            const m = stdout.match(/ttl=(\d+)/i);
                            if (m)
                                ttl = parseInt(m[1], 10);
                        }
                        catch { }
                    }
                    finish({ ok: true, rttMs: rtt, ttl });
                }
                catch {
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
async function httpPing(urlStr, timeout = 8000) {
    const started = Date.now();
    const httpLib = urlStr.startsWith('https:') ? require('https') : require('http');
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
            req.on('error', (e) => {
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
                    req2.on('error', (e2) => resolve({ ok: false, durationMs: Date.now() - started, error: e2.message || e.message || 'HTTP 请求失败' }));
                    req2.end();
                }
                catch {
                    resolve({ ok: false, durationMs: Date.now() - started, error: e.message || 'HTTP 请求失败' });
                }
            });
            req.end();
        }
        catch (e) {
            resolve({ ok: false, durationMs: Date.now() - started, error: e.message || 'URL 无效' });
        }
    });
}
// Reusable implementation of the full network diagnose flow.
// Lifted out of the ipcMain handler so it can also be called from the
// "fix-network-issue" dispatcher to produce a post-fix refresh result.
async function runNetworkDiagnoseImpl(req = {}) {
    const all = [];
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
        let ips = [];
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
        const dns = require('dns');
        const servers = dns.getServers();
        if (servers && servers.length > 0) {
            for (const s of servers.slice(0, 3)) {
                const srv = s.includes(':') ? s.split(':')[0] : s;
                const raw = await tcpPing(srv, 53, 3000).catch(() => ({ ok: false }));
                const ping = raw.ok ? raw : { ok: false };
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
    }
    catch (e) {
        all.push({
            id: 'dns-servers',
            name: '本机 DNS 服务器检测',
            status: 'error',
            message: `读取失败: ${e.message || e}`,
        });
    }
    return { items: all, checkedAt: new Date().toISOString() };
}
electron_1.ipcMain.handle('run-network-diagnose', async (_event, req = {}) => runNetworkDiagnoseImpl(req || {}));
// ============================================================
// Reset Windows proxy settings back to a clean/default state.
// Intentionally aggressive: disables the switch, clears all
// possibly-leftover values (ProxyServer/Override/Socks*/AutoConfigURL)
// and refreshes WinINet so the change takes effect immediately.
// ============================================================
async function resetWindowsProxyToDefault() {
    if (os_1.default.platform() !== 'win32') {
        return { ok: false, detail: `resetWindowsProxyToDefault only supports Windows (current: ${os_1.default.platform()})` };
    }
    const regBase = 'HKCU\\Software\\Microsoft\\Windows\\CurrentVersion\\Internet Settings';
    const steps = [];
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
        }
        catch { }
        // Remove non-standard socks keys that some apps leave behind
        try {
            await execAsync(`reg delete "${regBase}" /v SocksEnable /f`);
            steps.push('SocksEnable removed');
        }
        catch { }
        try {
            await execAsync(`reg delete "${regBase}" /v SocksServer /f`);
            steps.push('SocksServer removed');
        }
        catch { }
        try {
            await execAsync(`reg delete "${regBase}" /v SocksVersion /f`);
            steps.push('SocksVersion removed');
        }
        catch { }
        try {
            await execAsync(`reg delete "${regBase}" /v AutoConfigURL /f`);
            steps.push('AutoConfigURL removed');
        }
        catch { }
        try {
            await execAsync(`reg delete "${regBase}" /v AutoDetect /f`);
            steps.push('AutoDetect removed');
        }
        catch { }
        // Flush WinINet/IE settings so browsers pick up the change immediately
        try {
            await execAsync(`rundll32.exe user32.dll,UpdatePerUserSystemParameters`);
        }
        catch { }
        try {
            await execAsync(`netsh winhttp reset proxy`);
            steps.push('WinHTTP proxy reset');
        }
        catch { }
        // Mirror the global guard flags so the app's own "disconnect" logic won't re-apply stale values
        didSetSystemProxy = false;
        lastProxyPort = 0;
        return { ok: true, detail: steps.join('; ') };
    }
    catch (e) {
        return { ok: false, detail: `${steps.join('; ')} | FAILED: ${e?.message || String(e)}` };
    }
}
// Fix a specific diagnosed network issue (by item id) or fix-all ('*').
// Returns the list of actually-fixed issue ids + a refreshed diagnose result.
electron_1.ipcMain.handle('fix-network-issue', async (_event, arg = { id: '*' }) => {
    const targetId = String(arg?.id || '*');
    const fixed = [];
    const notes = [];
    // Windows proxy issues (ids: 'registry' and 'system-proxy' always fixed together)
    const touchRegistry = targetId === '*' || targetId === 'registry' || targetId === 'system-proxy';
    if (touchRegistry && os_1.default.platform() === 'win32') {
        const r = await resetWindowsProxyToDefault();
        if (r.ok) {
            fixed.push('registry', 'system-proxy');
            notes.push(`系统代理已恢复为默认状态 (ProxyEnable=0，所有遗留字段已清空)`);
        }
        else {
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
    const freshResult = (await runNetworkDiagnoseImpl(diagnoseReq));
    return { fixed, notes, result: freshResult };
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
