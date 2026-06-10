"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
const electron_1 = require("electron");
electron_1.contextBridge.exposeInMainWorld('electronAPI', {
    getAppVersion: () => electron_1.ipcRenderer.invoke('get-app-version'),
    showNotification: (title, body) => electron_1.ipcRenderer.invoke('show-notification', title, body),
    minimizeWindow: () => electron_1.ipcRenderer.invoke('minimize-window'),
    maximizeWindow: () => electron_1.ipcRenderer.invoke('maximize-window'),
    closeWindow: () => electron_1.ipcRenderer.invoke('close-window'),
    updateConnectionStatus: (connected, serverName) => electron_1.ipcRenderer.invoke('update-connection-status', connected, serverName),
    setSystemProxy: (enabled, httpPort, socksPort) => electron_1.ipcRenderer.invoke('set-system-proxy', enabled, httpPort, socksPort),
    getSystemProxyStatus: () => electron_1.ipcRenderer.invoke('get-system-proxy-status'),
});
