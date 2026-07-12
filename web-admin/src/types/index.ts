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
  online: boolean;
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
export interface DashboardStats {
  online_users: number;
  online_nodes: number;
  today_traffic: number;
  system_uptime: number;
  total_users: number;
  total_nodes: number;
  traffic_chart: {
    date: string;
    upload: number;
    download: number;
  }[];
  recent_logins: {
    username: string;
    ip: string;
    time: string;
    success: boolean;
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

// Login Request
export interface LoginRequest {
  username: string;
  password: string;
  captcha_id?: string;
  captcha_slider_x?: number;
  captcha_token?: string;
  totp_code?: string;
}

// Login Response
export interface LoginResponse {
  token: string;
  expires_at: number;
  user_info: User;
  nodes: Node[];
}

// Create User Request
export interface CreateUserRequest {
  username: string;
  password: string;
  traffic_total: number;
  expire_days: number;
}

// Update User Request
export interface UpdateUserRequest {
  traffic_total?: number;
  enabled?: boolean;
  expire_days?: number;
}

// Pagination Query
export interface PaginationQuery {
  page?: number;
  size?: number;
  search?: string;
  status?: string;
}

// Audit Log Query
export interface AuditLogQuery extends PaginationQuery {
  username?: string;
  action?: string;
  start_time?: string;
  end_time?: string;
}
