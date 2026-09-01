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

export interface ElectronAPI {
  updateConnectionStatus?: (connected: boolean, serverName: string, errorMessage?: string, notifyOnError?: boolean) => void | Promise<void>;
  getSystemProxyStatus?: () => Promise<{ supported: boolean; enabled: boolean }>;
  setSystemProxy?: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
  setCloseToTray?: (enabled: boolean) => Promise<void>;
  runNetworkDiagnose?: (req?: NetworkDiagnoseRequest) => Promise<NetworkDiagnoseResult>;
  fixNetworkIssue?: (id: string, req?: NetworkDiagnoseRequest) => Promise<FixNetworkIssueResult>;
  showNotification?: (title: string, body: string) => Promise<boolean | void>;
  getBackendPort?: () => Promise<number>;
  setBackendPort?: (port: number) => Promise<{ success: boolean; message: string; needsRestart: boolean }>;
}

declare global {
  interface Window {
    electronAPI?: ElectronAPI;
  }
}

export {};
