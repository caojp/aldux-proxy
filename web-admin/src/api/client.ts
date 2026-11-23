import type { ApiResponse, User, Node, AuditLog, ErrorLog, DashboardStats, LoginResponse, LoginRequest, RateLimitConfig, SliderCaptcha, VerifyCaptchaRequest, UserSession, TOTPStatus, TOTPSecret, TOTPVerifyResponse, Notification, FeedbackSummary, FeedbackDetail, FeedbackStatus } from '@/types';

const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '';

// 存储 token
let authToken: string | null = localStorage.getItem('auth_token');

// 设置 token
export const setAuthToken = (token: string | null) => {
  authToken = token;
  if (token) {
    localStorage.setItem('auth_token', token);
  } else {
    localStorage.removeItem('auth_token');
  }
};

// 获取 token
export const getAuthToken = () => authToken;

// 构建查询字符串
const buildQueryString = (params: Record<string, unknown>): string => {
  const searchParams = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') {
      searchParams.append(key, String(value));
    }
  });
  const query = searchParams.toString();
  return query ? `?${query}` : '';
};

// 通用请求函数
async function request<T>(
  endpoint: string,
  options: RequestInit = {}
): Promise<ApiResponse<T>> {
  const url = `${API_BASE_URL}${endpoint}`;

  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(options.headers as Record<string, string>),
  };

  if (authToken) {
    headers['Authorization'] = `Bearer ${authToken}`;
  }

  try {
    const response = await fetch(url, {
      ...options,
      headers,
    });

    // 处理 401 未授权
    if (response.status === 401) {
      setAuthToken(null);
      window.dispatchEvent(new CustomEvent('auth:logout'));
    }

    const data = await response.json();
    return data as ApiResponse<T>;
  } catch (error) {
    console.error('API Request Error:', error);
    return {
      success: false,
      message: error instanceof Error ? error.message : 'Network error',
    };
  }
}

// GET 请求
export function get<T>(endpoint: string, params?: Record<string, unknown>): Promise<ApiResponse<T>> {
  const url = params ? `${endpoint}${buildQueryString(params)}` : endpoint;
  return request<T>(url, { method: 'GET' });
}

// POST 请求
export function post<T>(endpoint: string, body?: unknown): Promise<ApiResponse<T>> {
  return request<T>(endpoint, {
    method: 'POST',
    body: body ? JSON.stringify(body) : undefined,
  });
}

// PUT 请求
export function put<T>(endpoint: string, body?: unknown): Promise<ApiResponse<T>> {
  return request<T>(endpoint, {
    method: 'PUT',
    body: body ? JSON.stringify(body) : undefined,
  });
}

// DELETE 请求
export function del<T>(endpoint: string): Promise<ApiResponse<T>> {
  return request<T>(endpoint, { method: 'DELETE' });
}

// 上传 multipart 请求（不手动设置 Content-Type，交给浏览器补 boundary）
export async function upload<T>(
  endpoint: string,
  formData: FormData,
): Promise<ApiResponse<T>> {
  const headers: Record<string, string> = {};
  if (authToken) {
    headers['Authorization'] = `Bearer ${authToken}`;
  }

  try {
    const response = await fetch(`${API_BASE_URL}${endpoint}`, {
      method: 'POST',
      headers,
      body: formData,
    });

    if (response.status === 401) {
      setAuthToken(null);
      window.dispatchEvent(new CustomEvent('auth:logout'));
    }

    const data = await response.json();
    return data as ApiResponse<T>;
  } catch (error) {
    console.error('API Upload Error:', error);
    return {
      success: false,
      message: error instanceof Error ? error.message : 'Network error',
    };
  }
}

// 带鉴权拉取二进制（用于图片/视频预览与附件下载）
export async function fetchBlob(endpoint: string): Promise<Blob> {
  const headers: Record<string, string> = {};
  if (authToken) {
    headers['Authorization'] = `Bearer ${authToken}`;
  }

  const response = await fetch(`${API_BASE_URL}${endpoint}`, { headers });
  if (!response.ok) {
    if (response.status === 401) {
      setAuthToken(null);
      window.dispatchEvent(new CustomEvent('auth:logout'));
    }
    let message = `下载失败（HTTP ${response.status}）`;
    try {
      const data = await response.json();
      if (data?.message) message = data.message;
    } catch {
      // 非 JSON 错误体，保留默认提示
    }
    throw new Error(message);
  }
  return response.blob();
}

// ==================== 认证 API ====================

export const authAPI = {
  login: (data: LoginRequest) => post<LoginResponse>('/api/v1/auth/login', data),
  logout: () => post<void>('/api/v1/auth/logout'),
  refreshToken: () => post<{ token: string; expires_at: number }>('/api/v1/auth/refresh'),
};

// ==================== 用户 API ====================

export interface ListResponse<T> {
  items: T[];
  total: number;
  page: number;
  size: number;
}

export interface CreateUserData {
  username: string;
  password: string;
  role?: string;
  traffic_total: number;
  expire_days: number;
}

export interface UpdateUserData {
  traffic_total?: number;
  enabled?: boolean;
  expire_days?: number;
  role?: string;
  password?: string;
}

export const userAPI = {
  list: (page = 1, pageSize = 20) => get<ListResponse<User>>('/api/v1/users', { page, page_size: pageSize }),
  get: (id: number) => get<User>(`/api/v1/users/${id}`),
  create: (data: CreateUserData) => post<User>('/api/v1/users/', data),
  update: (id: number, data: UpdateUserData) => put<User>(`/api/v1/users/${id}`, data),
  delete: (id: number) => del<void>(`/api/v1/users/${id}`),
  getProfile: () => get<User>('/api/v1/user/profile'),
  changePassword: (oldPassword: string, newPassword: string) => post<void>('/api/v1/user/password', {
    old_password: oldPassword,
    new_password: newPassword,
  }),
  kickUser: (username: string, reason: string) => post<{ kicked_connections: number }>('/api/v1/user/kick', { username, reason }),
};

// ==================== 节点 API ====================

export const nodeAPI = {
  list: (page = 1, pageSize = 20) => get<ListResponse<Node>>('/api/v1/nodes', { page, page_size: pageSize }),
  get: (id: string) => get<Node>(`/api/v1/nodes/${id}`),
  delete: (id: string) => del<void>(`/api/v1/nodes/${id}`),
  getOnline: () => get<Node[]>('/api/v1/nodes/online'),
};

// ==================== 日志 API ====================

export const logAPI = {
  getErrorLogs: (params?: { level?: string; username?: string; node_id?: string; keyword?: string; page?: number; page_size?: number }) =>
    get<ListResponse<ErrorLog>>('/api/v1/logs/errors', params),
  getAuditLogs: (params?: { username?: string; action?: string; resource?: string; keyword?: string; start_time?: string; end_time?: string; page?: number; page_size?: number }) =>
    get<ListResponse<AuditLog>>('/api/v1/logs/audit', params),
  getRecentErrors: (limit = 20) => get<ErrorLog[]>('/api/v1/logs/recent', { limit }),
};

// ==================== 仪表盘 API ====================

export const dashboardAPI = {
  getStats: () => get<DashboardStats>('/api/v1/dashboard/stats'),
};

// ==================== 菜单 API ====================
export interface MenuItem {
  path: string;
  label: string;
  icon: string;
  permission?: string;
}

export interface MenuGroup {
  group: string;
  items: MenuItem[];
}

export const menuAPI = {
  getMenus: () => get<MenuGroup[]>('/api/v1/user/menus'),
};

// ==================== 滑块验证码 API ====================
export const captchaAPI = {
  getSlider: () => get<SliderCaptcha>('/api/v1/captcha/slider'),
  verifySlider: (data: VerifyCaptchaRequest) => post<{ verified: boolean; token?: string; verified_token?: string }>('/api/v1/captcha/slider/verify', data),
};

// ==================== 限流 API ====================

export interface RateLimitStatus {
  ip_count: number;
  user_count: number;
  auth_count: number;
  config: RateLimitConfig;
}

export const rateLimitAPI = {
  getStatus: () => get<RateLimitStatus>('/api/v1/admin/rate-limit/status'),
  getConfig: () => get<RateLimitConfig>('/api/v1/admin/rate-limit/config'),
  updateConfig: (config: RateLimitConfig) => post<void>('/api/v1/admin/rate-limit/config', config),
  reset: (type: 'all' | 'ip' | 'user', ip?: string, username?: string) =>
    post<void>('/api/v1/admin/rate-limit/reset', { type, ip, username }),
};

// ==================== 安全配置 API ====================

export interface SecurityConfig {
  jwt_expire_hours: number;
  max_login_attempts: number;
  lockout_minutes: number;
  session_timeout_minutes: number;
  require_strong_password: boolean;
  ip_whitelist_enabled: boolean;
  ip_whitelist: string[];
}

export const securityAPI = {
  getConfig: () => get<SecurityConfig>('/api/v1/admin/security/config'),
  updateConfig: (config: SecurityConfig) => post<void>('/api/v1/admin/security/config', config),
};

// ==================== 会话管理 API ====================

export const sessionAPI = {
  getMySessions: () => get<UserSession[]>('/api/v1/user/sessions'),
  revokeSession: (sessionId: number) => post<void>('/api/v1/user/sessions/revoke', { session_id: sessionId }),
  revokeAllSessions: () => post<void>('/api/v1/user/sessions/revoke-all'),
  listAllSessions: (page = 1, pageSize = 20) =>
    get<ListResponse<UserSession>>('/api/v1/admin/sessions', { page, page_size: pageSize }),
};

// ==================== TOTP 双因素认证 API ====================

export const totpAPI = {
  getStatus: () => get<TOTPStatus>('/api/v1/user/totp/status'),
  generateSecret: () => post<TOTPSecret>('/api/v1/user/totp/generate'),
  verifySetup: (code: string) => post<TOTPVerifyResponse>('/api/v1/user/totp/verify', { code }),
  disable: () => post<void>('/api/v1/user/totp/disable'),
};

// ==================== 通知 API ====================

export const notificationAPI = {
  getNotifications: () => get<Notification[]>('/api/v1/user/notifications'),
};

// ==================== 反馈管理 API ====================

export const feedbackAPI = {
  list: (params?: { status?: string; keyword?: string; page?: number; page_size?: number }) =>
    get<ListResponse<FeedbackSummary>>('/api/v1/admin/feedback', params),
  get: (id: number) => get<FeedbackDetail>(`/api/v1/admin/feedback/${id}`),
  reply: (id: number, content: string, files: File[]) => {
    const form = new FormData();
    form.append('content', content);
    files.forEach((file) => form.append('attachments', file));
    return upload<FeedbackDetail>(`/api/v1/admin/feedback/${id}/reply`, form);
  },
  updateStatus: (id: number, status: FeedbackStatus) =>
    put<{ status: FeedbackStatus }>(`/api/v1/admin/feedback/${id}/status`, { status }),
  attachmentBlob: (attachmentId: number) =>
    fetchBlob(`/api/v1/feedback/attachments/${attachmentId}`),
};
