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

/** 主进程主动推送到渲染层的应用事件（电源、隧道、代理清理等） */
export interface AppEventPayload {
  type: 'power-suspend' | 'power-resume' | 'tunnel-lost' | 'proxy-cleaned' | 'backend-down';
  message?: string;
  /** 事件发生时是否处于已连接状态 */
  wasConnected?: boolean;
  serverName?: string;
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
  setCloseToTray: (enabled: boolean) => ipcRenderer.invoke('set-close-to-tray', enabled),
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
      updateConnectionStatus: (
        connected: boolean,
        serverName: string,
        errorMessage?: string,
        notifyOnError?: boolean,
        silent?: boolean
      ) => Promise<void>;
      setSystemProxy: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
      getSystemProxyStatus: () => Promise<{ enabled: boolean; supported: boolean; detail?: string }>;
      setCloseToTray: (enabled: boolean) => Promise<void>;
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
