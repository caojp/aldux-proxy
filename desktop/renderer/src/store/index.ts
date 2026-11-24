import { create } from 'zustand';
import { UserInfo, ServerInfo, ConnectionStatus, LogEntry, AppConfig } from '../types';

interface AppState {
  // 用户信息
  user: UserInfo | null;
  servers: ServerInfo[];
  isLoggedIn: boolean;
  token: string;
  password: string; // 登录时临时使用，不用于代理连接
  
  // 连接状态
  connection: ConnectionStatus;
  
  // 日志
  logs: LogEntry[];
  
  // 配置
  config: AppConfig;
  
  // 加载状态
  loading: boolean;
  loadingMessage: string;
  
  // Dashboard 数据是否已获取
  dashboardFetched: boolean;
  
  // 初始化
  initFromStorage: () => void;
  
  // Actions
  login: (user: UserInfo, servers: ServerInfo[], token: string, password?: string) => void;
  logout: () => void;
  setServers: (servers: ServerInfo[]) => void;
  updateUser: (user: Partial<UserInfo>) => void;
  setPassword: (password: string) => void;
  setLoading: (loading: boolean, message?: string) => void;
  updateUserData: (user: UserInfo) => void;
  updateTrafficData: (trafficTotal: number, trafficUsed: number, expiresAt: string | number) => void;
  setDashboardFetched: (fetched: boolean) => void;
  
  // 连接控制
  startConnecting: (server: ServerInfo) => void;
  connectionSuccess: () => void;
  connectionFailed: (errorMessage?: string) => void;
  cancelConnecting: (errorMessage?: string) => void;
  clearConnectionError: () => void;
  startDisconnecting: () => void;
  disconnectionSuccess: () => void;
  restoreServer: (server: ServerInfo) => void;
  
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
  socksPort: 7891,
  httpPort: 7890,
  proxyType: 'http',
  selectedServer: '',
  autoConnect: false,
  managerApiUrl: '',  // 用户首次使用时手动填写服务器地址
  nodeApiUrl: '',     // 用户首次使用时手动填写服务器地址
  closeToTray: true,
  backendPort: 18080,
  token: '',
  themeMode: 'system',
  refreshInterval: 20,
  autoReconnectOnWake: true,
  notifyOnConnect: true,
  notifyOnDisconnect: true,
  notifyOnTraffic: true,
  tunMode: false,
};

export const useAppStore = create<AppState>((set, get) => ({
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
    errorMessage: undefined as string | undefined,
  },
  
  logs: [],
  
  config: defaultConfig,
  
  loading: false,
  loadingMessage: '',
  
  dashboardFetched: false,
  
  login: (user, servers, token, password = '') => {
    console.log('Store login called:', { user, serversCount: servers?.length, token });
    const newState = {
      user,
      servers: servers || [],
      isLoggedIn: true,
      token,
      password,
    };
    set(newState);
    
    localStorage.setItem('aldux-proxy-user', JSON.stringify(user));
    localStorage.setItem('aldux-proxy-servers', JSON.stringify(servers || []));
    localStorage.setItem('aldux-proxy-token', token);
    localStorage.setItem('aldux-proxy-isLoggedIn', 'true');
  },
  
  logout: () => {
    set({
      user: null,
      servers: [],
      isLoggedIn: false,
      token: '',
      password: '',
      dashboardFetched: false,
      connection: {
        connected: false,
        connecting: false,
        disconnecting: false,
        currentServer: null,
        startTime: null,
        errorMessage: undefined,
      },
    });
    
    localStorage.removeItem('aldux-proxy-user');
    localStorage.removeItem('aldux-proxy-servers');
    localStorage.removeItem('aldux-proxy-token');
    localStorage.removeItem('aldux-proxy-isLoggedIn');
  },
  
  setPassword: (password) => set({ password }),
  
  setServers: (servers) => {
    set({ servers });
    localStorage.setItem('aldux-proxy-servers', JSON.stringify(servers));
  },
  
  updateUser: (userData) => {
    set((state) => ({
      user: state.user ? { ...state.user, ...userData } : null,
    }));
    const user = get().user;
    localStorage.setItem('aldux-proxy-user', JSON.stringify(user));
  },
  
  startConnecting: (server) => set((state) => ({
    connection: {
      ...state.connection,
      connecting: true,
      disconnecting: false,
      currentServer: server,
      errorMessage: undefined,
    },
  })),

  connectionSuccess: () => set((state) => ({
    connection: {
      ...state.connection,
      connected: true,
      connecting: false,
      startTime: Date.now(),
      errorMessage: undefined,
    },
  })),

  connectionFailed: (errorMessage?: string) => set((state) => ({
    connection: {
      ...state.connection,
      connecting: false,
      currentServer: null,
      errorMessage,
    },
  })),

  cancelConnecting: (errorMessage?: string) => set((state) => ({
    connection: {
      ...state.connection,
      connected: false,
      connecting: false,
      disconnecting: false,
      currentServer: null,
      startTime: null,
      errorMessage: errorMessage ?? state.connection.errorMessage,
    },
  })),

  clearConnectionError: () => set((state) => ({
    connection: { ...state.connection, errorMessage: undefined },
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
      errorMessage: undefined,
    },
  }),

  restoreServer: (server) => set((state) => ({
    connection: {
      ...state.connection,
      currentServer: server,
    },
  })),
  
  addLog: (level, message) => set((state) => ({
    logs: [
      ...state.logs,
      {
        timestamp: new Date().toLocaleString(),
        level,
        message,
      },
    ].slice(-500),
  })),
  
  clearLogs: () => set({ logs: [] }),
  
  updateConfig: (newConfig) => {
    set((state) => ({
      config: { ...state.config, ...newConfig },
    }));
    localStorage.setItem('aldux-proxy-config', JSON.stringify(get().config));
  },
  
  setLoading: (loading, message = '') => {
    set({ loading, loadingMessage: message });
  },
  
  updateUserData: (user) => {
    set({ user });
    localStorage.setItem('aldux-proxy-user', JSON.stringify(user));
  },
  
  updateTrafficData: (trafficTotal, trafficUsed, expiresAt) => {
    set((state) => {
      if (!state.user) return state;
      const updatedUser = { ...state.user, trafficTotal, trafficUsed, expiresAt };
      localStorage.setItem('aldux-proxy-user', JSON.stringify(updatedUser));
      return { user: updatedUser };
    });
  },
  
  setDashboardFetched: (fetched) => {
    set({ dashboardFetched: fetched });
  },
  
  initFromStorage: () => {
    try {
      const storedUser = localStorage.getItem('aldux-proxy-user');
      const storedServers = localStorage.getItem('aldux-proxy-servers');
      const storedToken = localStorage.getItem('aldux-proxy-token');
      const storedIsLoggedIn = localStorage.getItem('aldux-proxy-isLoggedIn');
      const storedConfig = localStorage.getItem('aldux-proxy-config');

      if (storedIsLoggedIn === 'true') {
        let user: UserInfo | null = null;
        let servers: ServerInfo[] = [];

        if (storedUser) {
          user = JSON.parse(storedUser);
        }
        if (storedServers) {
          servers = JSON.parse(storedServers);
        }

        set({
          user,
          servers,
          isLoggedIn: true,
          token: storedToken || '',
        });
      }

      if (storedConfig) {
        const config = JSON.parse(storedConfig);
        set((state) => ({
          config: { ...state.config, ...config },
        }));
      }
    } catch (err) {
      console.error('Failed to init from storage:', err);
    }

    // Sync backendPort from main process (authoritative source: userData/config.json)
    if (typeof window !== 'undefined' && window.electronAPI?.getBackendPort) {
      window.electronAPI.getBackendPort().then((port: number) => {
        set((state) => ({
          config: { ...state.config, backendPort: port },
        }));
        localStorage.setItem('aldux-proxy-config', JSON.stringify(get().config));
      }).catch((err: unknown) => {
        console.warn('Failed to sync backendPort from main:', err);
      });
    }
  },
}));
