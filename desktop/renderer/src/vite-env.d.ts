/// <reference types="vite/client" />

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
  type: 'power-suspend' | 'power-resume' | 'tunnel-lost' | 'proxy-cleaned' | 'backend-down' | 'tray-connect' | 'tray-disconnect';
  message?: string;
  wasConnected?: boolean;
  serverName?: string;
  kind?: 'network' | 'client';
}

export interface ElectronAPI {
  getAppVersion?: () => Promise<string>;
  getPlatform?: () => Promise<string>;
  prepareLogout?: () => Promise<{ ok: boolean; detail: string }>;
  showNotification?: (title: string, body: string) => Promise<void>;
  getBackendPort?: () => Promise<number>;
  setBackendPort?: (port: number) => Promise<{ success: boolean; message: string; needsRestart: boolean }>;
  minimizeWindow?: () => Promise<void>;
  maximizeWindow?: () => Promise<void>;
  closeWindow?: () => Promise<void>;
  // ---- 关闭窗口确认弹窗（自定义 Modal，替代原生 dialog）----
  closeConfirmResponse?: (choice: 'quit' | 'minimize' | 'cancel' | null) => Promise<void>;
  onCloseConfirmRequest?: (
    callback: (payload: { serverName: string; canMinimize: boolean }) => void
  ) => () => void;
  /** 主进程等待确认超时后通知关闭弹窗（避免留下点击无效的弹窗） */
  onCloseConfirmCancel?: (callback: () => void) => () => void;
  updateConnectionStatus?: (
    connected: boolean,
    serverName: string,
    errorMessage?: string,
    notifyOnError?: boolean,
    silent?: boolean
  ) => Promise<void>;
  setSystemProxy?: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
  getSystemProxyStatus?: () => Promise<{ enabled: boolean; supported: boolean; detail?: string }>;
  /** 启用/停用 TUN 模式（与系统代理互斥，启用时可能弹出管理员授权） */
  setTunMode?: (enabled: boolean) => Promise<{
    supported: boolean;
    platform: string;
    enabled: boolean;
    starting: boolean;
    interfaceName: string;
    error: string;
  }>;
  getTunStatus?: () => Promise<{
    supported: boolean;
    platform: string;
    enabled: boolean;
    starting: boolean;
    interfaceName: string;
    error: string;
  }>;
  setCloseToTray?: (enabled: boolean) => Promise<void>;
  // ---- 窗口置顶 / 开机自启 ----
  setAlwaysOnTop?: (enabled: boolean) => Promise<{ success: boolean; message: string }>;
  setAutoLaunch?: (enabled: boolean) => Promise<{ success: boolean; message: string }>;
  getAutoLaunch?: () => Promise<{ success: boolean; enabled: boolean; message?: string }>;
  exportLogs?: (content: string) => Promise<{ success: boolean; canceled?: boolean; path?: string; message?: string }>;
  measureNodeLatency?: (host: string, port: number) => Promise<{ success: boolean; latency: number; samples?: number[]; message?: string }>;
  checkUpdate?: () => Promise<unknown>;
  downloadUpdate?: () => Promise<unknown>;
  installUpdate?: () => Promise<boolean>;
  onUpdaterEvent?: (cb: (payload: any) => void) => () => void;
  setAutoDownloadUpdate?: (enabled: boolean) => Promise<{ success: boolean; message: string }>;
  // ---- 密码安全存储（safeStorage 加密）----
  encryptSecret?: (plain: string) => Promise<{ ok: boolean; value: string; message?: string }>;
  decryptSecret?: (stored: string) => Promise<{ ok: boolean; value: string; message?: string }>;
  getSecureStoreAvailable?: () => Promise<boolean>;
  runNetworkDiagnose?: (req?: NetworkDiagnoseRequest) => Promise<NetworkDiagnoseResult>;
  fixNetworkIssue?: (id: string, req?: NetworkDiagnoseRequest) => Promise<FixNetworkIssueResult>;
  // ---- 自动更新 ----
  checkForUpdate?: () => Promise<unknown>;
  downloadUpdate?: () => Promise<unknown>;
  installUpdate?: () => Promise<boolean>;
  onUpdaterEvent?: (callback: (payload: UpdaterEventPayload) => void) => () => void;
  // ---- 主进程事件推送 ----
  onAppEvent?: (callback: (payload: AppEventPayload) => void) => () => void;
}

declare global {
  interface Window {
    electronAPI?: ElectronAPI;
  }
}

export {};
