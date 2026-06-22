import { create } from 'zustand';
import { UserInfo, ServerInfo, ConnectionStatus, LogEntry, AppConfig } from '../types';

interface AppState {
  // 用户信息
  user: UserInfo | null;
  servers: ServerInfo[];
  isLoggedIn: boolean;
  token: string;
  password: string; // 用于连接的密码（临时存储）
  
  // 连接状态
  connection: ConnectionStatus;
  
  // 日志
  logs: LogEntry[];
  
  // 配置
  config: AppConfig;
  
  // Actions
  login: (user: UserInfo, servers: ServerInfo[], token: string, password?: string) => void;
  logout: () => void;
  setServers: (servers: ServerInfo[]) => void;
  updateUser: (user: Partial<UserInfo>) => void;
  setPassword: (password: string) => void;
  
  // 连接控制
  startConnecting: (server: ServerInfo) => void;
  connectionSuccess: () => void;
  connectionFailed: () => void;
  startDisconnecting: () => void;
  disconnectionSuccess: () => void;
  
  // 日志
  addLog: (level: LogEntry['level'], message: string) => void;
  clearLogs: () => void;
  
  // 配置
  updateConfig: (config: Partial<AppConfig>) => void;
}

const defaultConfig: AppConfig = {
  username: '',
  password: '',
  rememberPassword: true,
  autoLogin: true,
  socksPort: 1080,
  httpPort: 8080,
  selectedServer: '',
  autoConnect: false,
  managerApiUrl: 'http://www.aldus.cn:8090',
  nodeApiUrl: 'https://www.aldus.cn:8443',
  token: '',
};

export const useAppStore = create<AppState>((set) => ({
  user: null,
  servers: [],
  isLoggedIn: false,
  token: '',
  password: '',
  
  connection: {
    connected: false,
    connecting: false,
    disconnecting: false,
    currentServer: null,
    startTime: null,
  },
  
  logs: [],
  
  config: defaultConfig,
  
  login: (user, servers, token, password = '') => set({
    user,
    servers: servers || [],
    isLoggedIn: true,
    token,
    password,
  }),
  
  logout: () => set({
    user: null,
    servers: [],
    isLoggedIn: false,
    token: '',
    password: '',
    connection: {
      connected: false,
      connecting: false,
      disconnecting: false,
      currentServer: null,
      startTime: null,
    },
  }),
  
  setPassword: (password) => set({ password }),
  
  setServers: (servers) => set({ servers }),
  
  updateUser: (userData) => set((state) => ({
    user: state.user ? { ...state.user, ...userData } : null,
  })),
  
  startConnecting: (server) => set((state) => ({
    connection: {
      ...state.connection,
      connecting: true,
      currentServer: server,
    },
  })),
  
  connectionSuccess: () => set((state) => ({
    connection: {
      ...state.connection,
      connected: true,
      connecting: false,
      startTime: Date.now(),
    },
  })),
  
  connectionFailed: () => set((state) => ({
    connection: {
      ...state.connection,
      connecting: false,
      currentServer: null,
    },
  })),
  
  startDisconnecting: () => set((state) => ({
    connection: {
      ...state.connection,
      disconnecting: true,
    },
  })),
  
  disconnectionSuccess: () => set({
    connection: {
      connected: false,
      connecting: false,
      disconnecting: false,
      currentServer: null,
      startTime: null,
    },
  }),
  
  addLog: (level, message) => set((state) => ({
    logs: [
      ...state.logs,
      {
        timestamp: new Date().toLocaleString(),
        level,
        message,
      },
    ].slice(-500), // 保留最近500条日志
  })),
  
  clearLogs: () => set({ logs: [] }),
  
  updateConfig: (newConfig) => set((state) => ({
    config: { ...state.config, ...newConfig },
  })),
}));
