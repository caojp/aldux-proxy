/// <reference types="vite/client" />

export interface ElectronAPI {
  updateConnectionStatus?: (connected: boolean, serverName: string) => void;
  getSystemProxyStatus?: () => Promise<{ supported: boolean; enabled: boolean }>;
  setSystemProxy?: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
  setCloseToTray?: (enabled: boolean) => Promise<void>;
}

declare global {
  interface Window {
    electronAPI?: ElectronAPI;
  }
}

export {};
