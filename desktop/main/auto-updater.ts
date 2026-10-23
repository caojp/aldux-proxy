import { BrowserWindow, ipcMain } from 'electron';
import { autoUpdater, UpdateInfo, ProgressInfo } from 'electron-updater';

// ============================================================================
// 自动更新模块
//
// 架构: 主进程独占 autoUpdater → 通过 webContents.send 把事件推给渲染进程
//       渲染进程只负责展示与触发，不直接触碰 updater。
//
// 发布端要求 (electron-builder build.publish = generic):
//   - Windows (nsis):    安装包 .exe + latest.yml
//   - macOS (dmg):       .dmg + latest-mac.yml
//   - Linux (AppImage):  .AppImage + latest-linux.yml
//   发布地址通过环境变量 UPDATE_SERVER_URL 配置 (见 dev-app-update.yml / package.json)
// ============================================================================

export interface UpdaterEventPayload {
  event:
    | 'checking'
    | 'update-available'
    | 'update-not-available'
    | 'downloading'
    | 'download-progress'
    | 'downloaded'
    | 'error';
  version?: string;
  releaseDate?: string;
  releaseNotes?: string;
  percent?: number;
  bytesPerSecond?: number;
  total?: number;
  transferred?: number;
  message?: string;
}

let mainWindowRef: BrowserWindow | null = null;
let handlersRegistered = false;

function sendToRenderer(payload: UpdaterEventPayload): void {
  if (mainWindowRef && !mainWindowRef.isDestroyed()) {
    mainWindowRef.webContents.send('updater:event', payload);
  }
}

export function initAutoUpdater(window: BrowserWindow): void {
  mainWindowRef = window;

  // 只注册一次事件监听和 IPC handler，避免重复注册导致 ipcMain.handle 抛错
  if (handlersRegistered) {
    return;
  }
  handlersRegistered = true;

  // 开发模式下不自动检查更新（没有发布服务器），但仍允许手动调用以验证 UI 流程
  // 打包后由 electron-builder 注入 app-update.yml 指定发布地址
  autoUpdater.autoDownload = false;        // 手动触发下载，便于展示进度
  autoUpdater.autoInstallOnAppQuit = true; // 退出时自动安装已下载的更新
  autoUpdater.allowDowngrade = false;

  autoUpdater.on('checking-for-update', () => {
    sendToRenderer({ event: 'checking' });
  });

  autoUpdater.on('update-available', (info: UpdateInfo) => {
    sendToRenderer({
      event: 'update-available',
      version: info.version,
      releaseDate: info.releaseDate ? new Date(info.releaseDate).toISOString() : undefined,
      releaseNotes: typeof info.releaseNotes === 'string' ? info.releaseNotes : undefined,
    });
  });

  autoUpdater.on('update-not-available', (info: UpdateInfo) => {
    sendToRenderer({
      event: 'update-not-available',
      version: info.version,
    });
  });

  autoUpdater.on('download-progress', (progress: ProgressInfo) => {
    sendToRenderer({
      event: 'download-progress',
      percent: progress.percent,
      bytesPerSecond: progress.bytesPerSecond,
      total: progress.total,
      transferred: progress.transferred,
    });
  });

  autoUpdater.on('update-downloaded', (info: UpdateInfo) => {
    sendToRenderer({
      event: 'downloaded',
      version: info.version,
      releaseDate: info.releaseDate ? new Date(info.releaseDate).toISOString() : undefined,
    });
  });

  autoUpdater.on('error', (err: Error) => {
    sendToRenderer({
      event: 'error',
      message: err?.message || String(err),
    });
  });

  // ---- IPC handlers: 渲染进程主动调用 ----

  ipcMain.handle('updater:check', async () => {
    try {
      return await autoUpdater.checkForUpdates();
    } catch (err: any) {
      // 在没有 app-update.yml 的开发环境会抛错，这里只记录不崩溃
      sendToRenderer({
        event: 'error',
        message: err?.message || '检查更新失败',
      });
      return null;
    }
  });

  ipcMain.handle('updater:download', async () => {
    try {
      sendToRenderer({ event: 'downloading' });
      return await autoUpdater.downloadUpdate();
    } catch (err: any) {
      sendToRenderer({
        event: 'error',
        message: err?.message || '下载更新失败',
      });
      return null;
    }
  });

  ipcMain.handle('updater:install', () => {
    // isSilent=false, isForceRunAfter=true: 退出并立即安装
    autoUpdater.quitAndInstall(false, true);
    return true;
  });

  // ---- 静默自动下载（P2 改造）----
  ipcMain.handle('set-auto-download-update', (_event, enabled: boolean) => {
    try {
      autoUpdater.autoDownload = !!enabled;
      return { success: true, message: '' };
    } catch (e: any) {
      return { success: false, message: e?.message || '设置自动下载更新失败' };
    }
  });
}
