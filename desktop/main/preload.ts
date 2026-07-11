import { contextBridge, ipcRenderer } from 'electron';

contextBridge.exposeInMainWorld('electronAPI', {
  getAppVersion: () => ipcRenderer.invoke('get-app-version'),
  showNotification: (title: string, body: string) => ipcRenderer.invoke('show-notification', title, body),
  minimizeWindow: () => ipcRenderer.invoke('minimize-window'),
  maximizeWindow: () => ipcRenderer.invoke('maximize-window'),
  closeWindow: () => ipcRenderer.invoke('close-window'),
  updateConnectionStatus: (connected: boolean, serverName: string) =>
    ipcRenderer.invoke('update-connection-status', connected, serverName),
  setSystemProxy: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') =>
    ipcRenderer.invoke('set-system-proxy', enabled, port, proxyType),
  getSystemProxyStatus: () => ipcRenderer.invoke('get-system-proxy-status'),
  setCloseToTray: (enabled: boolean) => ipcRenderer.invoke('set-close-to-tray', enabled),
});

declare global {
  interface Window {
    electronAPI: {
      getAppVersion: () => Promise<string>;
      showNotification: (title: string, body: string) => Promise<void>;
      minimizeWindow: () => Promise<void>;
      maximizeWindow: () => Promise<void>;
      closeWindow: () => Promise<void>;
      updateConnectionStatus: (connected: boolean, serverName: string) => Promise<void>;
      setSystemProxy: (enabled: boolean, port: number, proxyType: 'http' | 'socks5') => Promise<boolean>;
      getSystemProxyStatus: () => Promise<{ enabled: boolean; supported: boolean }>;
      setCloseToTray: (enabled: boolean) => Promise<void>;
    };
  }
}
