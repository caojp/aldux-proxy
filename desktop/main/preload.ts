import { contextBridge, ipcRenderer } from 'electron';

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

contextBridge.exposeInMainWorld('electronAPI', {
  getAppVersion: () => ipcRenderer.invoke('get-app-version'),
  showNotification: (title: string, body: string) => ipcRenderer.invoke('show-notification', title, body),
  getBackendPort: () => ipcRenderer.invoke('get-backend-port') as Promise<number>,
  setBackendPort: (port: number) => ipcRenderer.invoke('set-backend-port', port) as Promise<{ success: boolean; message: string; needsRestart: boolean }>,
  minimizeWindow: () => ipcRenderer.invoke('minimize-window'),
  maximizeWindow: () => ipcRenderer.invoke('maximize-window'),
  closeWindow: () => ipcRenderer.invoke('close-window'),
  updateConnectionStatus: (connected: boolean, serverName: string, errorMessage?: string, notifyOnError?: boolean) =>
    ipcRenderer.invoke('update-connection-status', connected, serverName, errorMessage, notifyOnError),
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
});

declare global {
  interface Window {
    electronAPI: {
      getAppVersion: () => Promise<string>;
      showNotification: (title: string, body: string) => Promise<void>;
      getBackendPort: () => Promise<number>;
      setBackendPort: (port: number) => Promise<{ success: boolean; message: string; needsRestart: boolean }>;
      minimizeWindow: () => Promise<void>;
      maximizeWindow: () => Promise<void>;
      closeWindow: () => Promise<void>;
      updateConnectionStatus: (connected: boolean, serverName: string, errorMessage?: string, notifyOnError?: boolean) => Promise<void>;
      setSystemProxy: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
      getSystemProxyStatus: () => Promise<{ enabled: boolean; supported: boolean }>;
      setCloseToTray: (enabled: boolean) => Promise<void>;
      runNetworkDiagnose: (req?: NetworkDiagnoseRequest) => Promise<NetworkDiagnoseResult>;
      fixNetworkIssue: (id: string, req?: NetworkDiagnoseRequest) => Promise<FixNetworkIssueResult>;
      checkForUpdate: () => Promise<unknown>;
      downloadUpdate: () => Promise<unknown>;
      installUpdate: () => Promise<boolean>;
      onUpdaterEvent: (callback: (payload: UpdaterEventPayload) => void) => () => void;
    };
  }
}
