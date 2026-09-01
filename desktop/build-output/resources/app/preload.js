"use strict";
Object.defineProperty(exports, "__esModule", { value: true });
const electron_1 = require("electron");
electron_1.contextBridge.exposeInMainWorld('electronAPI', {
    getAppVersion: () => electron_1.ipcRenderer.invoke('get-app-version'),
    showNotification: (title, body) => electron_1.ipcRenderer.invoke('show-notification', title, body),
    getBackendPort: () => electron_1.ipcRenderer.invoke('get-backend-port'),
    setBackendPort: (port) => electron_1.ipcRenderer.invoke('set-backend-port', port),
    minimizeWindow: () => electron_1.ipcRenderer.invoke('minimize-window'),
    maximizeWindow: () => electron_1.ipcRenderer.invoke('maximize-window'),
    closeWindow: () => electron_1.ipcRenderer.invoke('close-window'),
    updateConnectionStatus: (connected, serverName, errorMessage, notifyOnError) => electron_1.ipcRenderer.invoke('update-connection-status', connected, serverName, errorMessage, notifyOnError),
    setSystemProxy: (enabled, port, proxyType) => electron_1.ipcRenderer.invoke('set-system-proxy', enabled, port, proxyType),
    getSystemProxyStatus: () => electron_1.ipcRenderer.invoke('get-system-proxy-status'),
    setCloseToTray: (enabled) => electron_1.ipcRenderer.invoke('set-close-to-tray', enabled),
    runNetworkDiagnose: (req) => electron_1.ipcRenderer.invoke('run-network-diagnose', req || {}),
    fixNetworkIssue: (id, req) => electron_1.ipcRenderer.invoke('fix-network-issue', { id, request: req || {} }),
});
