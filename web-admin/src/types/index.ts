// User
export interface User {
  id: number;
  username: string;
  email?: string;
  role?: string;
  traffic_total: number;
  traffic_used: number;
  enabled: boolean;
  expires_at: number;
  created_at: string;
  updated_at: string;
}

// Notification 通知项
export interface Notification {
  id: number;
  title: string;
  message: string;
  type: 'info' | 'warning' | 'error' | 'success';
  created_at: string;
  read: boolean;
}

// Node
export interface Node {
  id: string;
  name: string;
  address: string;
  port: number;
  location: string;
  status: string; // online / offline / maintenance
  connections: number;
  traffic_upload: number;
  traffic_download: number;
  last_heartbeat?: string;
}

// Audit Log
export interface AuditLog {
  id: number;
  username: string;
  operator: string;
  action: string;
  resource: string;
  resource_id: string;
  ip_address: string;
  status: boolean;
  reason: string;
  timestamp: string;
}

// Error Log
export interface ErrorLog {
  id: number;
  level: string;
  message: string;
  node_id?: string;
  username?: string;
  connection_id?: string;
  module?: string;
  timestamp?: string;
  created_at: string;
}

// User Session
export interface UserSession {
  id: number;
  user_id: number;
  username: string;
  token_id: string;
  ip_address: string;
  user_agent: string;
  fingerprint: string;
  last_active: string;
  expires_at: string;
  created_at: string;
}

// TOTP
export interface TOTPStatus {
  enabled: boolean;
  verified: boolean;
}

export interface TOTPSecret {
  secret: string;
  otp_url: string;
}

export interface TOTPVerifyResponse {
  message: string;
  recovery_codes: string[];
}

// Dashboard Stats
// 后端按角色返回不同的字段集合：管理员拿在线/总数统计，普通用户拿流量与账户状态。
export interface DashboardStats {
  // 管理员视图
  online_users: number;
  online_nodes: number;
  total_users: number;
  total_nodes: number;
  today_traffic: number;
  system_uptime: number;
  // 普通用户视图
  traffic_used?: number;
  traffic_total?: number;
  traffic_remaining?: number;
  traffic_percent?: number;
  active_sessions?: number;
  enabled?: boolean;
  totp_enabled?: boolean;
  expires_at?: number;
  // 图表数据（后端已提供，按天分组真实流量趋势）
  traffic_trend?: {
    date: string;
    upload: number;
    download: number;
  }[];
  recent_logins?: {
    username: string;
    ip_address: string;
    user_agent: string;
    success: boolean;
    timestamp: number | string;
  }[];
}

// Rate Limit Config
export interface RateLimitConfig {
  GlobalEnabled: boolean;
  GlobalRate: number;
  GlobalBurst: number;
  IPEnabled: boolean;
  IPRate: number;
  IPBurst: number;
  UserEnabled: boolean;
  UserRate: number;
  UserBurst: number;
  AuthEnabled: boolean;
  AuthRate: number;
  AuthBurst: number;
  WhitelistIPs: string[];
  WhitelistUsers: string[];
}

// Slider Captcha
export interface SliderCaptcha {
  captcha_id: string;
  background: string;
  slider: string;
  slider_y: number;
}

export interface VerifyCaptchaRequest {
  captcha_id: string;
  slider_x: number;
}

// API Response
export interface ApiResponse<T> {
  success: boolean;
  message?: string;
  data?: T;
  total?: number;
  page?: number;
  size?: number;
}

// ==================== 反馈 ====================

export type FeedbackStatus = 'open' | 'replied' | 'closed';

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

export interface FeedbackDetail extends FeedbackSummary {
  attachments: FeedbackAttachment[];
  messages: FeedbackMessage[];
}

// Login Request
export interface LoginRequest {
  username: string;
  password: string;
  captcha_id?: string;
  captcha_slider_x?: number;
  captcha_token?: string;
  totp_code?: string;
  client?: 'web' | 'desktop';
}

// Login Response
export interface LoginResponse {
  token: string;
  expires_at: number;
  user_info: User;
  nodes: Node[];
}
