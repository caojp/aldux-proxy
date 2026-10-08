import axios from 'axios';
import { LoginResponse, ConnectRequest, ConnectResponse, UserInfo, ServerInfo, SliderCaptcha } from '../types';
import { useAppStore } from '../store';

// Token 过期回调（由应用入口设置）
let onTokenExpiredCallback: (() => void) | null = null;

export function setOnTokenExpired(callback: () => void) {
  onTokenExpiredCallback = callback;
}

/**
 * 退出登录 / 回到登录页之前的强制断开。
 *
 * 必须由主进程统一执行（杀代理客户端进程 + 还原系统代理），而不是渲染层自己拼
 * setSystemProxy + axios disconnect —— 后者在 logout() 清空 store/token 之后就
 * 失去了上下文，失败也无从感知，最后就是"回到登录页了但代理还在跑"。
 *
 * 带超时兜底，绝不把用户卡在退不出去的状态里。
 */
export async function disconnectBeforeLogout(
  timeoutMs = 6000
): Promise<{ ok: boolean; detail: string }> {
  try {
    if (window.electronAPI?.prepareLogout) {
      return await Promise.race([
        window.electronAPI.prepareLogout(),
        new Promise<{ ok: boolean; detail: string }>((resolve) =>
          setTimeout(() => resolve({ ok: false, detail: '断开超时' }), timeoutMs)
        ),
      ]);
    }
  } catch (e: any) {
    return { ok: false, detail: e?.message || String(e) };
  }
  return { ok: false, detail: '当前环境不支持主进程清理' };
}

// 判断错误是否是 Token 过期/无效导致的
export function isTokenExpiredError(error: any): boolean {
  const status = error?.response?.status;
  const message = String(
    error?.response?.data?.message ||
    error?.message ||
    error?.response?.statusText ||
    ''
  ).toLowerCase();
  
  // 401 未授权
  if (status === 401) return true;
  // 403 可能是 token 过期被禁用
  if (status === 403 && (
    message.includes('token') ||
    message.includes('expired') ||
    message.includes('unauthorized') ||
    message.includes('invalid')
  )) return true;
  // 其他包含 token 过期的消息
  if (
    message.includes('token') && (
      message.includes('expired') ||
      message.includes('invalid') ||
      message.includes('not valid')
    )
  ) return true;
  
  return false;
}

// 创建 axios 实例
const api = axios.create({
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// 请求拦截器：自动添加 token
api.interceptors.request.use((config) => {
  const token = localStorage.getItem('aldux-proxy-token');
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

// 响应拦截器：检测 Token 过期
api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (isTokenExpiredError(error)) {
      // 只对远程 API (非本地 Go 后端) 触发过期处理
      const url = error?.config?.url || '';
      if (!url.includes('127.0.0.1') && !url.includes('localhost')) {
        if (onTokenExpiredCallback) {
          onTokenExpiredCallback();
        }
      }
    }
    return Promise.reject(error);
  }
);

// 本地 Go 后端 API（仅用于代理连接）
// 端口可在 Settings 中修改并持久化到 userData/config.json；这里动态读取最新值
const DEFAULT_BACKEND_PORT = 18080;
let cachedBackendPort: number | null = null;

async function getBackendPort(): Promise<number> {
  // 1) Prefer in-memory cache
  if (cachedBackendPort !== null) return cachedBackendPort;
  // 2) Try IPC to main process (authoritative)
  try {
    if (typeof window !== 'undefined' && window.electronAPI?.getBackendPort) {
      const port = await window.electronAPI.getBackendPort();
      if (typeof port === 'number' && port > 0) {
        cachedBackendPort = port;
        return port;
      }
    }
  } catch (e) {
    console.warn('[api] getBackendPort via IPC failed:', e);
  }
  // 3) Fallback to store config
  const fromStore = useAppStore.getState().config.backendPort;
  if (typeof fromStore === 'number' && fromStore > 0) {
    cachedBackendPort = fromStore;
    return fromStore;
  }
  // 4) Final fallback
  return DEFAULT_BACKEND_PORT;
}

function localApiUrl(port: number): string {
  return `http://127.0.0.1:${port}/api`;
}

// SSE events endpoint URL (real-time status + log streaming)
export async function getEventsUrl(): Promise<string> {
  const port = await getBackendPort();
  return `http://127.0.0.1:${port}/api/events`;
}

// Synchronous accessor for code paths that already hold the port (best-effort)
function getLocalApiUrlSync(): string {
  const fromStore = useAppStore.getState().config.backendPort;
  const port = (typeof fromStore === 'number' && fromStore > 0) ? fromStore : DEFAULT_BACKEND_PORT;
  return localApiUrl(port);
}

// 验证滑块位置（通过 Node Server 代理）
export async function verifySliderCaptcha(nodeApiUrl: string, captchaId: string, sliderX: number): Promise<{ success: boolean; token?: string; message?: string }> {
  // Mock captcha 直接验证成功
  if (captchaId === 'mock-captcha') {
    return {
      success: true,
      token: 'mock-token-' + Date.now(),
      message: '验证成功',
    };
  }
  
  try {
    const response = await api.post(`${nodeApiUrl}/api/v1/captcha/slider/verify`, {
      captcha_id: captchaId,
      slider_x: sliderX,
    });
    const data = response.data;
    return {
      success: data.success === true,
      token: data.data?.token || '',
      message: data.message || '',
    };
  } catch (error: any) {
    console.error('Verify captcha error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '验证失败',
    };
  }
}

// 获取滑块验证码（通过 Node Server 代理，需要认证）
export async function getSliderCaptcha(nodeApiUrl: string, username?: string, password?: string): Promise<SliderCaptcha> {
  try {
    // 通过 Node Server (8443) 代理访问 Manager 的验证码接口
    // 需要使用 Basic Auth 认证
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
    };
    
    // 如果提供了用户名密码，使用 Basic Auth
    if (username && password) {
      const basicAuth = btoa(`${username}:${password}`);
      headers['Authorization'] = `Basic ${basicAuth}`;
    }
    
    const response = await api.get(`${nodeApiUrl}/api/v1/captcha/slider`, { headers });
    const data = response.data;
    
    // 后端返回格式: { success: true, data: { captcha_id, background, slider, slider_y } }
    const captchaData = data.data || data;
    
    return {
      success: data.success !== false,
      captcha_id: captchaData.captcha_id || captchaData.captchaId || '',
      slider_image: captchaData.slider || captchaData.slider_image || '',
      background_image: captchaData.background || captchaData.background_image || '',
      slider_x: captchaData.slider_x || captchaData.sliderX || 0,
      slider_y: captchaData.slider_y || captchaData.sliderY || 0,
      slider_width: captchaData.slider_width || captchaData.sliderWidth || 50,
      slider_height: captchaData.slider_height || captchaData.sliderHeight || 50,
      message: data.message || '',
    };
  } catch (error: any) {
    console.error('Get captcha error:', error);
    return {
      success: false,
      captcha_id: '',
      slider_image: '',
      background_image: '',
      slider_x: 0,
      slider_y: 0,
      slider_width: 0,
      slider_height: 0,
      message: error.response?.data?.message || error.message || '获取验证码失败',
    };
  }
}

// 登录验证（直接调用 Node API）
export async function login(
  username: string,
  password: string,
  nodeApiUrl: string,
  captchaId: string,
  captchaToken: string,
  totpCode?: string
): Promise<LoginResponse> {
  try {
    const response = await api.post(`${nodeApiUrl}/api/v1/auth/login`, {
      username,
      password,
      captcha_id: captchaId,
      captcha_token: captchaToken,
      totp_code: totpCode,
    });
    return response.data;
  } catch (error: any) {
    console.error('Login error:', error);
    return {
      success: false,
      user: {} as UserInfo,
      servers: [],
      token: '',
      message: error.response?.data?.message || error.message || '登录失败',
    };
  }
}

// 刷新用户信息（直接调用 Node API）
export async function refreshProfile(nodeApiUrl: string): Promise<{ success: boolean; user?: UserInfo; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/profile`);
    return response.data;
  } catch (error: any) {
    console.error('Refresh profile error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '刷新失败',
    };
  }
}

// 获取用户详细信息（Dashboard 加载时使用）
export async function fetchUserProfile(nodeApiUrl: string): Promise<{ success: boolean; user?: UserInfo; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/profile`);
    const data = response.data;
    const userData = data.data || data;
    return {
      success: data.success !== false,
      user: userData && userData.username ? {
        id: userData.id,
        username: userData.username,
        email: userData.email,
        trafficTotal: userData.trafficTotal ?? userData.traffic_total ?? 0,
        trafficUsed: userData.trafficUsed ?? userData.traffic_used ?? 0,
        expiresAt: userData.expiresAt ?? userData.expires_at ?? '',
        enabled: userData.enabled ?? true,
      } : undefined,
      message: data.message || '',
    };
  } catch (error: any) {
    console.error('Fetch user profile error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '获取用户信息失败',
    };
  }
}

// 获取服务器节点列表（Dashboard 加载时使用，普通用户可用）
export async function fetchServerList(nodeApiUrl: string): Promise<{ success: boolean; servers?: ServerInfo[]; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/nodes`);
    const data = response.data;
    const list = data.data || data.servers || data;
    return {
      success: data.success !== false,
      servers: Array.isArray(list) ? list.map((node: any) => ({
        id: node.id,
        name: node.name,
        address: node.address,
        port: node.port,
        wsPath: node.ws_path || node.wsPath || '/ws',
        location: node.location || '',
        status: node.status || 'online',
      })) : [],
      message: data.message || '',
    };
  } catch (error: any) {
    console.error('Fetch server list error:', error);
    return {
      success: false,
      servers: [],
      message: error.response?.data?.message || error.message || '获取节点列表失败',
    };
  }
}

// 获取流量汇总数据（Dashboard 加载时使用）
export async function fetchTrafficSummary(nodeApiUrl: string): Promise<{ success: boolean; data?: { trafficTotal: number; trafficUsed: number; expiresAt: string | number }; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/profile`);
    const data = response.data;
    const userData = data.data || data;
    return {
      success: data.success !== false,
      data: {
        trafficTotal: userData.trafficTotal ?? userData.traffic_total ?? 0,
        trafficUsed: userData.trafficUsed ?? userData.traffic_used ?? 0,
        expiresAt: userData.expiresAt ?? userData.expires_at ?? '',
      },
      message: data.message || '',
    };
  } catch (error: any) {
    console.error('Fetch traffic summary error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '获取流量数据失败',
    };
  }
}

// 一次性加载 Dashboard 所有数据
export interface DashboardData {
  user: UserInfo | null;
  servers: ServerInfo[];
  traffic: { trafficTotal: number; trafficUsed: number; expiresAt: string | number };
}

export async function fetchDashboardData(
  nodeApiUrl: string,
  fallbackUser?: UserInfo | null,
  fallbackServers?: ServerInfo[]
): Promise<DashboardData> {
  const [profileRes, serversRes, trafficRes] = await Promise.all([
    fetchUserProfile(nodeApiUrl),
    fetchServerList(nodeApiUrl),
    fetchTrafficSummary(nodeApiUrl),
  ]);

  const user: UserInfo | null = profileRes.user
    ? {
        ...profileRes.user,
        trafficTotal: trafficRes.data?.trafficTotal ?? profileRes.user.trafficTotal,
        trafficUsed: trafficRes.data?.trafficUsed ?? profileRes.user.trafficUsed,
        expiresAt: trafficRes.data?.expiresAt ?? profileRes.user.expiresAt,
      }
    : fallbackUser ?? null;

  const servers = serversRes.servers && serversRes.servers.length > 0
    ? serversRes.servers
    : (fallbackServers || []);

  return {
    user,
    servers,
    traffic: {
      trafficTotal: trafficRes.data?.trafficTotal ?? user?.trafficTotal ?? 0,
      trafficUsed: trafficRes.data?.trafficUsed ?? user?.trafficUsed ?? 0,
      expiresAt: trafficRes.data?.expiresAt ?? user?.expiresAt ?? '',
    },
  };
}

// Shared AbortController for the currently in-flight connect request.
// Allows Dashboard "取消连接" / internal timeout rollback to abort the
// HTTP call immediately (axios would otherwise wait up to 30s default).
let connectAbortController: AbortController | null = null;

export function cancelConnectRequest(): void {
  if (connectAbortController) {
    try { connectAbortController.abort(); } catch {}
    connectAbortController = null;
  }
}

// 连接代理（通过本地 API，token 由 Authorization 头传递）
// 增强：35s 请求超时 + 可手动取消（通过 cancelConnectRequest）
export async function connectProxy(request: ConnectRequest): Promise<ConnectResponse> {
  const port = await getBackendPort();
  const url = `${localApiUrl(port)}/connect`;
  console.log('connectProxy called:', {
    url,
    serverName: request.serverName,
    serverAddress: request.serverAddress,
    serverPort: request.serverPort,
    backendPort: port,
  });

  // Cancel any previous in-flight connect before starting a new one
  cancelConnectRequest();
  const controller = new AbortController();
  connectAbortController = controller;
  const clearRef = () => { if (connectAbortController === controller) connectAbortController = null; };

  try {
    const response = await api.post(url, request, {
      // HTTP layer hard timeout slightly longer than UI 30s + backend 30s
      // so backend response (including failure detail) has a chance to arrive.
      timeout: 35000,
      signal: controller.signal as any,
    });
    console.log('connectProxy response:', response.data);
    return response.data;
  } catch (error: any) {
    // Handle manual abort as a clear, human-readable message
    const isAbort = error?.code === 'ERR_CANCELED' || error?.name === 'CanceledError' || error?.message?.toLowerCase?.().includes('cancel');
    console.error('Connect error details:', {
      message: error.message,
      code: error.code,
      name: error.name,
      isAbort,
      response: error.response?.data,
      status: error.response?.status,
      config: {
        url: error.config?.url,
        method: error.config?.method,
      },
    });
    const rawMsg = error.response?.data?.message;
    let message: string;
    if (isAbort) {
      message = '连接已取消';
    } else if (error?.code === 'ECONNABORTED' || /timeout/i.test(error?.message || '')) {
      message = '连接请求超时（本地后端未在 35 秒内响应）';
    } else {
      message = rawMsg || error.message || '连接失败';
    }
    return { success: false, message };
  } finally {
    clearRef();
  }
}

// 断开代理（通过本地 API）
// 增强：5s 超时，防止后端卡住时前端无限等待
export async function disconnectProxy(): Promise<ConnectResponse> {
  const url = `${getLocalApiUrlSync()}/disconnect`;
  try {
    const response = await api.post(url, {}, { timeout: 5000 });
    return response.data;
  } catch (error: any) {
    console.error('Disconnect error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '断开失败',
    };
  }
}

// 获取连接状态（通过本地 API）
// ok=false 表示本地后端不可达（区别于"后端可达但未连接"），
// 调用方必须据此避免把"后端没响应"误判成"连接已断开"。
export async function getConnectionStatus(): Promise<{ connected: boolean; serverName: string; reason: string; ok: boolean }> {
  const url = `${getLocalApiUrlSync()}/status`;
  try {
    const response = await api.get(url, { timeout: 4000 });
    const data = response.data || {};
    return {
      connected: data.connected === true,
      serverName: typeof data.serverName === 'string' ? data.serverName : '',
      reason: typeof data.reason === 'string' ? data.reason : '',
      ok: true,
    };
  } catch (error) {
    console.error('Get status error:', error);
    return { connected: false, serverName: '', reason: '', ok: false };
  }
}

// 获取日志（通过本地 API）
export async function getLogs(): Promise<{ logs: string[] }> {
  const url = `${getLocalApiUrlSync()}/logs`;
  try {
    const response = await api.get(url);
    return response.data;
  } catch (error) {
    console.error('Get logs error:', error);
    return { logs: [] };
  }
}

// 清空日志（通过本地 API）
export async function clearLogsAPI(): Promise<boolean> {
  const url = `${getLocalApiUrlSync()}/logs/clear`;
  try {
    await api.post(url);
    return true;
  } catch (error) {
    console.error('Clear logs error:', error);
    return false;
  }
}

// 获取刷新后的 token（通过本地 API）
export async function getRefreshedToken(): Promise<{ success: boolean; token?: string }> {
  const url = `${getLocalApiUrlSync()}/token`;
  try {
    const response = await api.get(url);
    return response.data;
  } catch (error) {
    console.error('Get refreshed token error:', error);
    return { success: false };
  }
}

// 修改密码（直接调用 Node API）
export async function changePassword(
  oldPassword: string,
  newPassword: string,
  nodeApiUrl: string
): Promise<{ success: boolean; message: string }> {
  try {
    const response = await api.post(`${nodeApiUrl}/api/v1/user/password`, {
      old_password: oldPassword,
      new_password: newPassword,
    });
    return response.data;
  } catch (error: any) {
    console.error('Change password error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '修改密码失败',
    };
  }
}

// 用户偏好设置接口
export interface UserPreferences {
  remember_password: boolean;
  auto_login: boolean;
  auto_connect: boolean;
  preferred_node: string;
}

// 获取用户偏好设置
export async function getUserPreferences(nodeApiUrl: string): Promise<{ success: boolean; data?: UserPreferences; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/preferences`);
    return response.data;
  } catch (error: any) {
    console.error('Get preferences error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '获取设置失败',
    };
  }
}

// 更新用户偏好设置
export async function updateUserPreferences(nodeApiUrl: string, preferences: UserPreferences): Promise<{ success: boolean; message?: string }> {
  try {
    const response = await api.post(`${nodeApiUrl}/api/v1/user/preferences`, preferences);
    return response.data;
  } catch (error: any) {
    console.error('Update preferences error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '更新设置失败',
    };
  }
}

/**
 * 检查 Token 是否有效
 * 通过调用用户信息接口来验证 token 是否还能正常使用
 * @param nodeApiUrl 节点/管理 API 地址
 * @returns valid: token 是否有效，expired: 是否明确判定为过期
 */
export async function checkTokenValid(nodeApiUrl: string): Promise<{ valid: boolean; expired: boolean; message?: string }> {
  const token = localStorage.getItem('aldux-proxy-token');
  if (!token) {
    return { valid: false, expired: true, message: 'Token 不存在' };
  }

  try {
    const response = await fetchUserProfile(nodeApiUrl);
    // 只要能拿到 user 信息，token 就有效
    if (response.success && response.user && response.user.username) {
      return { valid: true, expired: false };
    }
    // 返回了 success=false 或者没有 user，可能 token 过期
    return {
      valid: false,
      expired: true,
      message: response.message || 'Token 无效或已过期',
    };
  } catch (error: any) {
    const expired = isTokenExpiredError(error);
    return {
      valid: false,
      expired,
      message: expired ? 'Token 已过期' : (error.message || 'Token 验证失败'),
    };
  }
}
