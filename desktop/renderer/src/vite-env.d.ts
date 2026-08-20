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

export interface ElectronAPI {
  updateConnectionStatus?: (connected: boolean, serverName: string) => void;
  getSystemProxyStatus?: () => Promise<{ supported: boolean; enabled: boolean }>;
  setSystemProxy?: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
  setCloseToTray?: (enabled: boolean) => Promise<void>;
  runNetworkDiagnose?: (req?: NetworkDiagnoseRequest) => Promise<NetworkDiagnoseResult>;
  getBackendPort?: () => Promise<number>;
  setBackendPort?: (port: number) => Promise<{ success: boolean; message: string; needsRestart: boolean }>;
}

declare global {
  interface Window {
    electronAPI?: ElectronAPI;
  }
}

export {};
