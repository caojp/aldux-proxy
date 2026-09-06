/// <reference types="vite/client" />

export interface NetworkDiagnoseItem {
  id: string;
  name: string;
  status: 'success' | 'warning' | 'error' | 'info';
  value?: string;
  message?: string;
  durationMs?: number;
}
export interface NetworkDiagnoseRequest {
  nodes?: Array<{ id?: string; name?: string; address: string; port?: number }>;
  managerApiUrl?: string;
  nodeApiUrl?: string;
  testDomains?: string[];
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

export interface ElectronAPI {
  getAppVersion?: () => Promise<string>;
  showNotification?: (title: string, body: string) => Promise<void>;
  getBackendPort?: () => Promise<number>;
  setBackendPort?: (port: number) => Promise<{ success: boolean; message: string; needsRestart: boolean }>;
  minimizeWindow?: () => Promise<void>;
  maximizeWindow?: () => Promise<void>;
  closeWindow?: () => Promise<void>;
  updateConnectionStatus?: (connected: boolean, serverName: string, errorMessage?: string, notifyOnError?: boolean) => Promise<void>;
  setSystemProxy?: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
  getSystemProxyStatus?: () => Promise<{ enabled: boolean; supported: boolean }>;
  setCloseToTray?: (enabled: boolean) => Promise<void>;
  runNetworkDiagnose?: (req?: NetworkDiagnoseRequest) => Promise<NetworkDiagnoseResult>;
  fixNetworkIssue?: (id: string, req?: NetworkDiagnoseRequest) => Promise<FixNetworkIssueResult>;
  // ---- 自动更新 ----
  checkForUpdate?: () => Promise<unknown>;
  downloadUpdate?: () => Promise<unknown>;
  installUpdate?: () => Promise<boolean>;
  onUpdaterEvent?: (callback: (payload: UpdaterEventPayload) => void) => () => void;
}

declare global {
  interface Window {
    electronAPI?: ElectronAPI;
  }
}

export {};
