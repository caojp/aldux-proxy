import { contextBridge, ipcRenderer } from 'electron';

export interface NetworkDiagnoseItem {
  id: string;
  name: string;
  status: 'success' | 'warning' | 'error' | 'info';
  value?: string;
  message?: string;
  durationMs?: number;
  /** 是否支持自动修复（由主进程按平台判定） */
  fixable?: boolean;
}

export interface NetworkDiagnoseRequest {
  nodes?: Array<{ id?: string; name?: string; address: string; port?: number }>;
  managerApiUrl?: string;
  nodeApiUrl?: string;
  testDomains?: string[];
  /** 本地代理监听端口，用于检测"系统代理指向已失效的本地端口" */
  localProxyPort?: number;
}

export interface NetworkDiagnoseResult {
  items: NetworkDiagnoseItem[];
  checkedAt: string;
}

export interface FixNetworkIssueResult {
  fixed: string[];
  notes: string[];
  result: NetworkDiagnoseResult;
}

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

/** 主进程主动推送到渲染层的应用事件（电源、隧道、代理清理、托盘快捷操作） */
export interface AppEventPayload {
  type: 'power-suspend' | 'power-resume' | 'tunnel-lost' | 'proxy-cleaned' | 'backend-down' | 'tray-connect' | 'tray-disconnect';
  message?: string;
  /** 事件发生时是否处于已连接状态 */
  wasConnected?: boolean;
  serverName?: string;
  kind?: 'network' | 'client';
}

/** 关闭窗口确认弹窗：主进程推送的请求载荷 */
export interface CloseConfirmRequestPayload {
  /** 当前已连接的节点名（可能为空字符串） */
  serverName: string;
  /** 是否显示"保持连接并最小化"按钮（closeToTray 开启时为 true） */
  canMinimize: boolean;
}

/** 用户在关闭确认弹窗中的选择 */
export type CloseConfirmChoice = 'quit' | 'minimize' | 'cancel';

/** TUN 运行时状态（由 Go 后端 /api/tun 返回） */
export interface TunStatusPayload {
  supported: boolean;
  platform: string;
  enabled: boolean;
  starting: boolean;
  interfaceName: string;
  error: string;
}

contextBridge.exposeInMainWorld('electronAPI', {
  getAppVersion: () => ipcRenderer.invoke('get-app-version'),
  getPlatform: () => ipcRenderer.invoke('get-platform') as Promise<string>,
  /** 退出登录前调用：主进程统一执行"断开代理 + 关闭系统代理" */
  prepareLogout: () => ipcRenderer.invoke('prepare-logout') as Promise<{ ok: boolean; detail: string }>,
  showNotification: (title: string, body: string) => ipcRenderer.invoke('show-notification', title, body),
  getBackendPort: () => ipcRenderer.invoke('get-backend-port') as Promise<number>,
  setBackendPort: (port: number) => ipcRenderer.invoke('set-backend-port', port) as Promise<{ success: boolean; message: string; needsRestart: boolean }>,
  minimizeWindow: () => ipcRenderer.invoke('minimize-window'),
  maximizeWindow: () => ipcRenderer.invoke('maximize-window'),
  closeWindow: () => ipcRenderer.invoke('close-window'),
  // ---- 关闭窗口确认弹窗（自定义 Modal，替代原生 dialog.showMessageBox）----
  closeConfirmResponse: (choice: CloseConfirmChoice | null) =>
    ipcRenderer.invoke('close-confirm:response', choice),
  onCloseConfirmRequest: (callback: (payload: CloseConfirmRequestPayload) => void): (() => void) => {
    const listener = (_event: unknown, payload: CloseConfirmRequestPayload) => callback(payload);
    ipcRenderer.on('close-confirm:request', listener);
    return () => ipcRenderer.removeListener('close-confirm:request', listener);
  },
  /** 主进程等待确认超时（或主进程已自行处理）时通知渲染层关闭弹窗 */
  onCloseConfirmCancel: (callback: () => void): (() => void) => {
    const listener = () => callback();
    ipcRenderer.on('close-confirm:cancel', listener);
    return () => ipcRenderer.removeListener('close-confirm:cancel', listener);
  },
  updateConnectionStatus: (
    connected: boolean,
    serverName: string,
    errorMessage?: string,
    notifyOnError?: boolean,
    silent?: boolean
  ) => ipcRenderer.invoke('update-connection-status', connected, serverName, errorMessage, notifyOnError, silent),
  setSystemProxy: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') =>
    ipcRenderer.invoke('set-system-proxy', enabled, port, proxyType),
  getSystemProxyStatus: () => ipcRenderer.invoke('get-system-proxy-status'),
  /** 启用/停用 TUN 模式（与系统代理互斥，启用时可能弹出管理员授权） */
  setTunMode: (enabled: boolean) => ipcRenderer.invoke('set-tun-mode', enabled) as Promise<TunStatusPayload>,
  getTunStatus: () => ipcRenderer.invoke('get-tun-status') as Promise<TunStatusPayload>,
  setCloseToTray: (enabled: boolean) => ipcRenderer.invoke('set-close-to-tray', enabled),
  // ---- 窗口置顶 / 开机自启（P1 改造）----
  setAlwaysOnTop: (enabled: boolean): Promise<{ success: boolean; message: string }> =>
    ipcRenderer.invoke('set-always-on-top', enabled),
  setAutoLaunch: (enabled: boolean): Promise<{ success: boolean; message: string }> =>
    ipcRenderer.invoke('set-auto-launch', enabled),
  getAutoLaunch: (): Promise<{ success: boolean; enabled: boolean; message?: string }> =>
    ipcRenderer.invoke('get-auto-launch'),
  // ---- 日志导出 ----
  exportLogs: (content: string): Promise<{ success: boolean; canceled?: boolean; path?: string; message?: string }> =>
    ipcRenderer.invoke('export-logs', content),
  // ---- 节点延迟测速 ----
  measureNodeLatency: (host: string, port: number): Promise<{ success: boolean; latency: number; samples?: number[]; message?: string }> =>
    ipcRenderer.invoke('measure-node-latency', host, port),
  // ---- 软件更新（P2 改造：渲染层入口接线）----
  setAutoDownloadUpdate: (enabled: boolean): Promise<{ success: boolean; message: string }> =>
    ipcRenderer.invoke('set-auto-download-update', enabled),
  // ---- 密码安全存储（safeStorage 加密，替代明文 localStorage）----
  encryptSecret: (plain: string): Promise<{ ok: boolean; value: string; message?: string }> =>
    ipcRenderer.invoke('secure-store:encrypt', plain),
  decryptSecret: (stored: string): Promise<{ ok: boolean; value: string; message?: string }> =>
    ipcRenderer.invoke('secure-store:decrypt', stored),
  getSecureStoreAvailable: (): Promise<boolean> => ipcRenderer.invoke('secure-store:available'),
  runNetworkDiagnose: (req?: NetworkDiagnoseRequest): Promise<NetworkDiagnoseResult> =>
    ipcRenderer.invoke('run-network-diagnose', req || {}),
  fixNetworkIssue: (id: string, req?: NetworkDiagnoseRequest): Promise<FixNetworkIssueResult> =>
    ipcRenderer.invoke('fix-network-issue', { id, request: req || {} }),
  // ---- 自动更新 ----
  checkForUpdate: () => ipcRenderer.invoke('updater:check'),
  downloadUpdate: () => ipcRenderer.invoke('updater:download'),
  installUpdate: () => ipcRenderer.invoke('updater:install'),
  onUpdaterEvent: (callback: (payload: UpdaterEventPayload) => void): (() => void) => {
    const listener = (_event: unknown, payload: UpdaterEventPayload) => callback(payload);
    ipcRenderer.on('updater:event', listener);
    return () => ipcRenderer.removeListener('updater:event', listener);
  },
  // ---- 主进程事件推送（电源 / 隧道 / 代理清理）----
  onAppEvent: (callback: (payload: AppEventPayload) => void): (() => void) => {
    const listener = (_event: unknown, payload: AppEventPayload) => callback(payload);
    ipcRenderer.on('app:event', listener);
    return () => ipcRenderer.removeListener('app:event', listener);
  },
});

declare global {
  interface Window {
    electronAPI: {
      getAppVersion: () => Promise<string>;
      getPlatform: () => Promise<string>;
      prepareLogout: () => Promise<{ ok: boolean; detail: string }>;
      showNotification: (title: string, body: string) => Promise<void>;
      getBackendPort: () => Promise<number>;
      setBackendPort: (port: number) => Promise<{ success: boolean; message: string; needsRestart: boolean }>;
      minimizeWindow: () => Promise<void>;
      maximizeWindow: () => Promise<void>;
      closeWindow: () => Promise<void>;
      closeConfirmResponse: (choice: CloseConfirmChoice | null) => Promise<void>;
      onCloseConfirmRequest: (callback: (payload: CloseConfirmRequestPayload) => void) => () => void;
      onCloseConfirmCancel: (callback: () => void) => () => void;
      updateConnectionStatus: (
        connected: boolean,
        serverName: string,
        errorMessage?: string,
        notifyOnError?: boolean,
        silent?: boolean
      ) => Promise<void>;
      setSystemProxy: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
      getSystemProxyStatus: () => Promise<{ enabled: boolean; supported: boolean; detail?: string }>;
      setTunMode: (enabled: boolean) => Promise<TunStatusPayload>;
      getTunStatus: () => Promise<TunStatusPayload>;
      setCloseToTray: (enabled: boolean) => Promise<void>;
      setAlwaysOnTop: (enabled: boolean) => Promise<{ success: boolean; message: string }>;
      setAutoLaunch: (enabled: boolean) => Promise<{ success: boolean; message: string }>;
      getAutoLaunch: () => Promise<{ success: boolean; enabled: boolean; message?: string }>;
      exportLogs: (content: string) => Promise<{ success: boolean; canceled?: boolean; path?: string; message?: string }>;
      measureNodeLatency: (host: string, port: number) => Promise<{ success: boolean; latency: number; samples?: number[]; message?: string }>;
      setAutoDownloadUpdate: (enabled: boolean) => Promise<{ success: boolean; message: string }>;
      encryptSecret: (plain: string) => Promise<{ ok: boolean; value: string; message?: string }>;
      decryptSecret: (stored: string) => Promise<{ ok: boolean; value: string; message?: string }>;
      getSecureStoreAvailable: () => Promise<boolean>;
      runNetworkDiagnose: (req?: NetworkDiagnoseRequest) => Promise<NetworkDiagnoseResult>;
      fixNetworkIssue: (id: string, req?: NetworkDiagnoseRequest) => Promise<FixNetworkIssueResult>;
      checkForUpdate: () => Promise<unknown>;
      downloadUpdate: () => Promise<unknown>;
      installUpdate: () => Promise<boolean>;
      onUpdaterEvent: (callback: (payload: UpdaterEventPayload) => void) => () => void;
      onAppEvent: (callback: (payload: AppEventPayload) => void) => () => void;
    };
  }
}
