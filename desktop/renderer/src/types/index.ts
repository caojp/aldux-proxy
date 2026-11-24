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
  /** 连接后使用 TUN 模式（全局流量接管，与系统代理互斥） */
  tunMode: boolean;
}

/** TUN 运行时状态（来自本机 Go 后端 /api/tun） */
export interface TunRuntimeStatus {
  supported: boolean;
  platform: string;
  enabled: boolean;
  starting: boolean;
  interfaceName: string;
  error: string;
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

// ── 意见反馈 ──────────────────────────────────────────────

/** 反馈状态：open=待处理 / replied=已回复 / closed=已关闭 */
export type FeedbackStatus = 'open' | 'replied' | 'closed';

export interface FeedbackAttachment {
  id: number;
  feedback_id: number;
  message_id: number;
  file_name: string;
  content_type: string;
  file_size: number;
  url: string;
  created_at: string;
}

export interface FeedbackMessage {
  id: number;
  feedback_id: number;
  sender_role: 'user' | 'admin';
  sender_id: number;
  sender_name: string;
  content: string;
  created_at: string;
  attachments: FeedbackAttachment[];
}

/** 列表项（不含 messages/attachments 详情） */
export interface FeedbackSummary {
  id: number;
  user_id: number;
  username: string;
  title: string;
  description: string;
  status: FeedbackStatus;
  last_reply_at: string;
  created_at: string;
  updated_at: string;
}

/** 详情：在 Summary 基础上附带消息时间线与附件 */
export interface FeedbackDetail extends FeedbackSummary {
  messages: FeedbackMessage[];
  attachments: FeedbackAttachment[];
}

export interface FeedbackListResponse {
  success: boolean;
  data?: {
    items: FeedbackSummary[];
    total: number;
    page: number;
    size: number;
  };
  message?: string;
}

export interface FeedbackDetailResponse {
  success: boolean;
  data?: FeedbackDetail;
  message?: string;
}
