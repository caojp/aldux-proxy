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
