import { app, BrowserWindow, ipcMain, Tray, Menu, nativeImage, Notification, powerMonitor, nativeTheme, dialog, safeStorage } from 'electron';
import path from 'path';
import os from 'os';
import fs from 'fs';
import net from 'net';
import { initAutoUpdater } from './auto-updater';
import {
  callLocalBackend,
  getBackendPort,
  setBackendPort,
  startBackend,
  stopBackend,
} from './backend-process';
import { registerNetworkDiagnoseIpc } from './network-diagnose';
import {
  autoFixStaleProxyOnStartup,
  cleanupSystemProxy,
  detectResidualLocalProxy,
  emergencyRestoreProxySync,
  getSystemProxyStatus,
  rememberProxyTarget,
  setAppSetSystemProxy,
  setSystemProxy,
} from './system-proxy';
import type { ProxyType } from './types';

/** 窗口底色，需与 renderer 的 --bg-app 保持一致，避免主题切换时闪白/闪黑 */
const WINDOW_BG_LIGHT = '#f4f6fa'; // rgb(244 246 250)
const WINDOW_BG_DARK = '#1a1d27'; // rgb(26 29 39)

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
let isConnected: boolean = false;
let currentServerName: string = '';
let lastConnectionErrorMessage: string = '';
// 关闭到托盘：true=点击X最小化到托盘，false=直接退出
let closeToTray: boolean = true;
// 睡眠前是否处于连接态（唤醒后据此决定是否自动重连）
let resumeReconnectPending: boolean = false;
// 最近一次已知的服务器名
let lastConnectedServerName: string = '';
// 后端健康巡检定时器
let backendWatchdog: ReturnType<typeof setInterval> | null = null;
// 关闭窗口确认框是否已弹出（防止连点 X 重复弹窗）
let closeConfirmOpen: boolean = false;
// 退出清理是否正在进行（防止 before-quit 重入）
let quitCleanupRunning: boolean = false;
// 关闭确认弹窗的 Promise resolver：等待渲染层回传用户选择
// 替代原 dialog.showMessageBox 的原生系统弹窗，改用 React 渲染层自定义 Modal
type CloseConfirmChoice = 'quit' | 'minimize' | 'cancel';
let closeConfirmResolver: ((choice: CloseConfirmChoice | null) => void) | null = null;

/**
 * 请求渲染层弹出"关闭确认"自定义弹窗，并等待用户选择。
 * 5 秒超时兜底：渲染层未就绪 / IPC 通道异常时直接按"取消"处理，避免主进程卡死。
 */
function requestCloseConfirm(payload: { serverName: string; canMinimize: boolean }): Promise<CloseConfirmChoice | null> {
  return new Promise((resolve) => {
    closeConfirmResolver = resolve;
    const timer = setTimeout(() => {
      if (closeConfirmResolver === resolve) {
        closeConfirmResolver = null;
        console.warn('[CloseConfirm] renderer timeout, treat as cancel');
        resolve(null);
        // 通知渲染层关掉仍在显示的弹窗：否则弹窗留在界面上，
        // 但此时 resolver 已置空，用户点任何按钮都不会有反应。
        try {
          mainWindow?.webContents.send('close-confirm:cancel');
        } catch (e) {
          console.warn('[CloseConfirm] failed to notify renderer of timeout:', e);
        }
      }
    }, 5000);
    // timer 无需 clear：resolve 后 closeConfirmResolver 已置空，超时回调会直接 return
    mainWindow?.webContents.send('close-confirm:request', payload);
    // 标记 timer 避免未使用告警
    void timer;
  });
}

/** 向渲染层推送应用级事件（电源、隧道断开、代理清理、托盘快捷操作） */
function sendAppEvent(payload: {
  type: 'power-suspend' | 'power-resume' | 'tunnel-lost' | 'proxy-cleaned' | 'backend-down' | 'tray-connect' | 'tray-disconnect';
  message?: string;
  wasConnected?: boolean;
  serverName?: string;
  kind?: 'network' | 'client';
}) {
  try {
    if (mainWindow && !mainWindow.isDestroyed()) {
      mainWindow.webContents.send('app:event', payload);
    }
  } catch (e) {
    console.warn('[AppEvent] failed to send event:', e);
  }
}

const isDev = !app.isPackaged;

// Windows 任务栏/通知中心按 AppUserModelID 归组；必须与安装包 appId 一致，
// 否则会沿用 electron.exe 的身份，任务栏继续显示 Electron 图标。
if (process.platform === 'win32') {
  app.setAppUserModelId('com.aldux.proxy');
}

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
      // 改用渲染层自定义弹窗（React Modal），替代原生 dialog.showMessageBox，
      // 让关闭确认框与应用整体 UI 风格统一（亮/暗主题、品牌色、圆角卡片）。
      const choice = await requestCloseConfirm({
        serverName: currentServerName,
        canMinimize: hideInsteadOfQuit,
      });

      if (choice === 'quit') {
        (app as any).isQuiting = true;
        app.quit();
      } else if (choice === 'minimize') {
        mainWindow?.hide();
      }
      // 'cancel' 或 null（超时）：什么都不做，窗口保持打开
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
    {
      // 托盘快捷连接/断开：通过 app:event 交由渲染层执行实际的连接/断开流程
      label: isConnected ? '断开连接' : '连接',
      click: () => {
        sendAppEvent({ type: isConnected ? 'tray-disconnect' : 'tray-connect' });
      },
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

// 无论开发还是生产都必须忽略证书校验，否则渲染进程的 HTTPS API 调用
// (登录/用户信息/节点列表等)会被 Chromium 拒绝，表现为 "network error"。
// 这与 Go 代理客户端使用 -tls-skip-verify 的行为保持一致。
app.commandLine.appendSwitch('ignore-certificate-errors');
app.commandLine.appendSwitch('allow-insecure-localhost');
app.commandLine.appendSwitch('disable-features', 'CertificateTransparency');
// 本地回环请求必须绕过系统代理：本应用会启用 SOCKS 系统代理，若不断网，
// renderer 请求本地 Go 后端（127.0.0.1:18081，状态/日志/SSE）会走 SOCKS，
// 断网时 SOCKS 不可达导致 fetch 永久挂起、前端轮询卡死（表现为 UI 停在旧状态）。
app.commandLine.appendSwitch('proxy-bypass-list', '127.0.0.1;localhost;[::1]');

if (isDev) {
  // 仅开发模式需要的宽松安全设置（不影响证书问题）
  // ALDUX_INSECURE_ORIGINS: 逗号分隔的 origin 列表，开发时访问自签证书服务器用
  //   例：set ALDUX_INSECURE_ORIGINS=https://your-server.example.com
  const insecureOrigins = process.env.ALDUX_INSECURE_ORIGINS?.trim();
  if (insecureOrigins) {
    app.commandLine.appendSwitch('unsafely-treat-insecure-origin-as-secure', insecureOrigins);
  }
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

  // 不在睡眠时主动 kill 隧道 / 关系统代理。
  // 历史上这里会调 gracefulDisconnect()，把代理客户端进程杀掉 + 系统代理清掉，
  // 用户期望"除了手动点断开，任何外部干扰（睡眠/唤醒/网络切换/锁屏）都不该主动断开"——
  // 隧道在睡眠期间被系统挂起，唤醒后 Go 后端的健康探测会自然发现隧道失效并自动重连。
  // 主动 kill 反而会留下"已睡眠→强制断开→唤醒后网络还没起来就自动重连→失败"的坏体验。
  //
  // 如果唤醒后 Go 后端的健康探测确实判定隧道死了，主进程 watchdog 也会自然发现。
  // 不在这里重复做决定。

  // 通知渲染层：记录了"睡眠前在连接"，唤醒后如果隧道死了就尝试恢复
  sendAppEvent({
    type: 'power-suspend',
    wasConnected,
    serverName: lastConnectedServerName,
    message: '系统即将睡眠',
  });
}

async function handleSystemResume() {
  console.log(`[Power] resume detected (reconnectPending=${resumeReconnectPending})`);

  // 唤醒后先确认后端真实连接状态：
  // 连接仍然存活时，系统代理是"正在使用"而不是"残留"，不能清理。
  const liveStatus = await callLocalBackend('/api/status', 'GET', 3000);
  const liveConnected = liveStatus?.connected === true;
  if (liveConnected) {
    if (!isConnected) {
      isConnected = true;
      if (typeof liveStatus?.serverName === 'string' && liveStatus.serverName) {
        currentServerName = liveStatus.serverName;
      }
      updateTrayMenu();
    }
  } else if (!isConnected) {
    await cleanupSystemProxy();
  }

  const shouldReconnect = resumeReconnectPending && !liveConnected;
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
      const backendReconnecting = status.reconnecting === true;
      const backendServer = typeof status.serverName === 'string' ? status.serverName : '';

      if (!backendConnected && isConnected) {
        // 隧道已断但主进程/UI 仍以为连接中 → 主动提醒
        console.log('[Watchdog] tunnel lost: backend reports disconnected');
        isConnected = false;
        currentServerName = '';
        updateTrayMenu();

        const kind = typeof status.kind === 'string' ? status.kind : '';

        // 后端正在自动重连：只同步托盘状态，不弹断开通知（避免"断开+重连中"双弹窗打扰）
        if (backendReconnecting) {
          console.log('[Watchdog] backend is auto-reconnecting, skip disconnect notification');
          return;
        }

        // 按断开原因分流通知文案：网络问题 vs 客户端/隧道掉线
        const body = kind === 'network'
          ? '网络连接异常，请检查本地网络后重试'
          : '本地代理与节点之间的连接已中断，请重新连接';
        try {
          new Notification({
            title: 'Aldux Proxy - 连接已断开',
            body,
          }).show();
        } catch {}
        sendAppEvent({
          type: 'tunnel-lost',
          wasConnected: true,
          message: body,
          kind: kind === 'network' ? 'network' : 'client',
        });
      } else if (backendConnected && !isConnected) {
        // 后端仍在连接态（例如窗口刚重建），以渲染层展示为准，仅同步服务器名
        if (backendServer) currentServerName = backendServer;
      }

      // 脏代理检查频率降低（每 4 个周期 ≈ 60 秒），避免频繁调用系统命令
      if (tick % 4 === 0) {
        const residual = await detectResidualLocalProxy();
        if (!residual.found) return;

        // 关键：以本轮巡检刚拿到的「后端真实连接状态」为准，而不是可能滞后的 isConnected。
        // 连接仍然存活时，系统代理指向本机是正常状态，绝不能被当成"残留"清掉，
        // 否则会把一条正在工作的隧道掐断（表现为偶发/频繁掉线）。
        // 后端正在自动重连时同样不能清：此刻 connected=false 只是暂时的，
        // 清掉后重连成功也不会有人再把系统代理打开。
        if (backendConnected || backendReconnecting) {
          if (backendConnected && !isConnected) {
            // 主进程状态滞后（窗口重建、渲染层未同步等）：自动恢复为已连接，保持系统代理。
            isConnected = true;
            if (backendServer) currentServerName = backendServer;
            updateTrayMenu();
            console.log('[Watchdog] residual proxy belongs to an active connection, keep it:', residual.detail);
          } else if (backendReconnecting) {
            console.log('[Watchdog] backend is auto-reconnecting, keep system proxy:', residual.detail);
          }
          return;
        }

        console.log('[Watchdog] residual local proxy while disconnected, cleaning:', residual.detail);
        await cleanupSystemProxy();
        sendAppEvent({
          type: 'proxy-cleaned',
          message: '检测到残留的系统代理，已自动关闭以恢复上网',
        });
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
      // 先看后端真实状态：仍连接时系统代理是正常使用的，不能当作残留清掉。
      void (async () => {
        const status = await callLocalBackend('/api/status', 'GET', 3000);
        if (status?.connected !== true) {
          await cleanupSystemProxy();
        }
      })().catch((e) => console.warn('[Power] lock-screen cleanup failed:', e));
    });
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
ipcMain.handle('get-backend-port', () => getBackendPort());

// ============================================================================
// 密码安全存储（safeStorage）：用于「记住密码」落盘前的加密，替代明文 localStorage。
//   - 加密值带 "enc:v1:" 前缀，便于识别与兼容旧明文（旧数据无前缀，直接原样返回）。
//   - Linux 无钥匙串（kwallet/gnome-keyring）时 isEncryptionAvailable() 为 false，
//     此时返回 ok=false，渲染层回退明文存储并在日志中告警。
// ============================================================================
const SECRET_PREFIX = 'enc:v1:';

ipcMain.handle('secure-store:available', () => safeStorage.isEncryptionAvailable());

ipcMain.handle('secure-store:encrypt', (_event, plain: unknown) => {
  const value = typeof plain === 'string' ? plain : '';
  if (!value) return { ok: true, value: '' };
  if (!safeStorage.isEncryptionAvailable()) {
    return { ok: false, value: '', message: '系统安全存储不可用（缺少钥匙串）' };
  }
  try {
    return { ok: true, value: SECRET_PREFIX + safeStorage.encryptString(value).toString('base64') };
  } catch (e: any) {
    console.warn('[secure-store] encrypt failed:', e?.message || e);
    return { ok: false, value: '', message: e?.message || '加密失败' };
  }
});

ipcMain.handle('secure-store:decrypt', (_event, stored: unknown) => {
  const value = typeof stored === 'string' ? stored : '';
  if (!value) return { ok: true, value: '' };
  // 兼容旧版本明文：不带前缀的视为明文直接返回（再次保存时会被转成密文）
  if (!value.startsWith(SECRET_PREFIX)) return { ok: true, value };
  if (!safeStorage.isEncryptionAvailable()) {
    return { ok: false, value: '', message: '系统安全存储不可用（缺少钥匙串）' };
  }
  try {
    const buf = Buffer.from(value.slice(SECRET_PREFIX.length), 'base64');
    return { ok: true, value: safeStorage.decryptString(buf) };
  } catch (e: any) {
    console.warn('[secure-store] decrypt failed:', e?.message || e);
    return { ok: false, value: '', message: e?.message || '解密失败' };
  }
});

// Updates the backend API port in config.json and returns whether restart is needed
ipcMain.handle('set-backend-port', (_event, port: number) => setBackendPort(port));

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

// 渲染层自定义关闭确认弹窗回传用户选择（替代原 dialog.showMessageBox）
ipcMain.handle('close-confirm:response', (_event, choice: CloseConfirmChoice | null) => {
  if (closeConfirmResolver) {
    const resolve = closeConfirmResolver;
    closeConfirmResolver = null;
    resolve(choice);
  }
});

ipcMain.handle('set-close-to-tray', (_event, enabled: boolean) => {
  closeToTray = enabled;
  console.log(`[Settings] closeToTray = ${closeToTray}`);
});

// ---- 窗口置顶 / 开机自启（P1 改造：think1 声称项落地）----
ipcMain.handle('set-always-on-top', (_event, enabled: boolean) => {
  if (!mainWindow || mainWindow.isDestroyed()) {
    return { success: false, message: '窗口尚未就绪' };
  }
  mainWindow.setAlwaysOnTop(!!enabled);
  return { success: true, message: '' };
});

ipcMain.handle('set-auto-launch', (_event, enabled: boolean) => {
  try {
    app.setLoginItemSettings({ openAtLogin: !!enabled });
    return { success: true, message: '' };
  } catch (e: any) {
    console.warn('[Settings] setAutoLaunch failed:', e);
    return { success: false, message: e?.message || '设置开机自启失败' };
  }
});

ipcMain.handle('get-auto-launch', () => {
  try {
    return { success: true, enabled: app.getLoginItemSettings().openAtLogin };
  } catch (e: any) {
    return { success: false, enabled: false, message: e?.message || '查询开机自启状态失败' };
  }
});

// ---- 节点延迟测速（P2 改造：think1 4.8 desktop 侧补齐；TCP 连接 3 次计时取均值）----
ipcMain.handle('measure-node-latency', async (_event, host: string, port: number) => {
  const TIMEOUT_MS = 3000;
  const samples: number[] = [];
  for (let i = 0; i < 3; i++) {
    const start = Date.now();
    try {
      await new Promise<void>((resolve, reject) => {
        const sock = net.createConnection({ host, port });
        sock.setTimeout(TIMEOUT_MS, () => {
          sock.destroy();
          reject(new Error(`timeout after ${TIMEOUT_MS}ms`));
        });
        sock.once('connect', () => {
          sock.destroy();
          resolve();
        });
        sock.once('error', (err) => {
          sock.destroy();
          reject(err);
        });
      });
      samples.push(Date.now() - start);
    } catch {
      return { success: false, latency: -1, message: `连接失败或超时（${TIMEOUT_MS / 1000}s）` };
    }
  }
  const avg = Math.round(samples.reduce((a, b) => a + b, 0) / samples.length);
  return { success: true, latency: avg, samples };
});

// ---- 日志导出（P2 改造：PRD/think1 声称项）----
ipcMain.handle('export-logs', async (_event, content: string) => {
  try {
    const { canceled, filePath } = await dialog.showSaveDialog({
      title: '导出连接日志',
      defaultPath: `aldux-logs-${new Date().toISOString().replace(/[:.]/g, '-').slice(0, 19)}.txt`,
      filters: [{ name: '文本文件', extensions: ['txt'] }],
    });
    if (canceled || !filePath) {
      return { success: false, canceled: true, message: '已取消导出' };
    }
    const header = `# Aldux Proxy 连接日志\n# 导出时间: ${new Date().toLocaleString()}\n# ---\n\n`;
    await fs.promises.writeFile(filePath, header + (content || ''), 'utf-8');
    return { success: true, path: filePath, message: '' };
  } catch (e: any) {
    return { success: false, canceled: false, message: e?.message || '导出失败' };
  }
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
  _event,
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

ipcMain.handle('set-system-proxy', async (_event, enabled: boolean, port: number, proxyType: ProxyType) => {
  // 记录最后一次使用的端口/类型，便于清理时用
  rememberProxyTarget(port, proxyType);
  const ok = await setSystemProxy(enabled, port || 7890, proxyType || 'http');
  if (ok) setAppSetSystemProxy(enabled);
  return ok;
});

ipcMain.handle('get-system-proxy-status', async () => {
  return await getSystemProxyStatus();
});

// ---- TUN 模式：数据面由 Go 后端（wintun/utun + 本地 SOCKS5）承担 ----
// TUN 与系统代理互斥：启用 TUN 前先清掉本应用设置的系统代理，
// 避免同一条流量被系统代理和 TUN 重复接管。
interface TunStatusPayload {
  supported: boolean;
  platform: string;
  enabled: boolean;
  starting: boolean;
  interfaceName: string;
  error: string;
}

function tunStatusFallback(message = '本地后端未运行'): TunStatusPayload {
  return {
    supported: false,
    platform: process.platform,
    enabled: false,
    starting: false,
    interfaceName: '',
    error: message,
  };
}

function normalizeTunStatus(raw: any): TunStatusPayload {
  if (!raw || typeof raw !== 'object') return tunStatusFallback();
  const fallback = tunStatusFallback('');
  return {
    supported: raw.supported === true,
    platform: typeof raw.platform === 'string' && raw.platform ? raw.platform : fallback.platform,
    enabled: raw.enabled === true,
    starting: raw.starting === true,
    interfaceName: typeof raw.interfaceName === 'string' ? raw.interfaceName : '',
    error: typeof raw.error === 'string' ? raw.error : '',
  };
}

ipcMain.handle('get-tun-status', async (): Promise<TunStatusPayload> => {
  return normalizeTunStatus(await callLocalBackend('/api/tun', 'GET', 3000));
});

ipcMain.handle('set-tun-mode', async (_event, enabled: unknown): Promise<TunStatusPayload> => {
  const want = enabled === true;
  if (want) {
    try {
      await cleanupSystemProxy();
      setAppSetSystemProxy(false);
    } catch (e) {
      console.warn('[TUN] Failed to clear system proxy before enabling TUN:', e);
    }
  }
  // 启用会弹管理员授权框，超时必须覆盖用户操作时间；停用只需等系统回滚。
  const timeoutMs = want ? 150000 : 30000;
  return normalizeTunStatus(await callLocalBackend('/api/tun', 'POST', timeoutMs, { enabled: want }));
});

// 网络诊断 / 修复（实现见 network-diagnose.ts）
registerNetworkDiagnoseIpc();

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
