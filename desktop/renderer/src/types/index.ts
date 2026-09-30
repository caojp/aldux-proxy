export interface UserInfo {
  id?: number;
  username: string;
  email?: string;
  trafficTotal: number;
  trafficUsed: number;
  expiresAt: string | number;
  enabled: boolean;
}

export interface ServerInfo {
  id: string;
  name: string;
  address: string;
  port: number;
  wsPath: string;
  location: string;
  status: 'online' | 'offline';
}

export interface ConnectionStatus {
  connected: boolean;
  connecting: boolean;
  disconnecting: boolean;
  currentServer: ServerInfo | null;
  startTime: number | null;
  errorMessage?: string;
}

export interface LogEntry {
  timestamp: string;
  level: 'info' | 'warn' | 'error' | 'debug';
  message: string;
}

export interface AppConfig {
  username: string;
  password: string;
  rememberPassword: boolean;
  autoLogin: boolean;
  socksPort: number;
  httpPort: number;
  proxyType: 'http' | 'socks5';
  selectedServer: string;
  autoConnect: boolean;
  managerApiUrl: string;
  nodeApiUrl: string;
  closeToTray: boolean;
  backendPort: number;
  token?: string;
  /** 界面主题：跟随系统 / 强制亮色 / 强制深色 */
  themeMode: 'system' | 'light' | 'dark';
  /** Dashboard 数据自动刷新间隔（秒），0 表示不自动刷新 */
  refreshInterval: number;
  /** 睡眠唤醒后是否自动重连 */
  autoReconnectOnWake: boolean;
  /** 连接成功时弹系统通知 */
  notifyOnConnect: boolean;
  /** 断开连接时弹系统通知 */
  notifyOnDisconnect: boolean;
  /** 流量用量达到阈值时提醒 */
  notifyOnTraffic: boolean;
}

export interface TrafficStats {
  total: number;
  used: number;
  remaining: number;
  percentage: number;
}

export interface LoginResponse {
  success: boolean;
  user: UserInfo;
  servers: ServerInfo[];
  token?: string;
  message?: string;
}

export interface ConnectRequest {
  serverId: string;
  serverName: string;
  serverAddress: string;
  serverPort: number;
  serverWsPath: string;
  nodeApiUrl: string;
  managerApiUrl: string;
  socksPort: number;
  httpPort: number;
  proxyType: 'http' | 'socks5';
}

export interface ConnectResponse {
  success: boolean;
  message: string;
}

export interface SliderCaptcha {
  success: boolean;
  captcha_id: string;
  slider_image: string;
  background_image: string;
  slider_x: number;
  slider_y: number;
  slider_width: number;
  slider_height: number;
  message?: string;
}

export interface VerifyCaptchaRequest {
  captcha_id: string;
  captcha_slider_x: number;
}

export interface LoginRequest {
  username: string;
  password: string;
  managerApiUrl: string;
  captcha_id?: string;
  captcha_slider_x?: number;
  totp_code?: string;
}
