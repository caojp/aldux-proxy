import axios from 'axios';
import { LoginResponse, ConnectRequest, ConnectResponse, UserInfo, ServerInfo, SliderCaptcha } from '../types';

// 创建 axios 实例
const api = axios.create({
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// 在 Electron 渲染进程中，SSL 证书验证由主进程处理
// 通过设置环境变量或直接配置来跳过验证
api.interceptors.request.use((config) => {
  // Electron 已经在主进程中设置了忽略证书错误的开关
  return config;
});

// 本地 Go 后端 API（仅用于代理连接）
const LOCAL_API_URL = 'http://127.0.0.1:18080/api';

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
export async function refreshProfile(nodeApiUrl: string, token: string): Promise<{ success: boolean; user?: UserInfo; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/profile`, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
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
export async function fetchUserProfile(nodeApiUrl: string, token: string): Promise<{ success: boolean; user?: UserInfo; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/profile`, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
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
export async function fetchServerList(nodeApiUrl: string, token: string): Promise<{ success: boolean; servers?: ServerInfo[]; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/nodes`, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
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
export async function fetchTrafficSummary(nodeApiUrl: string, token: string): Promise<{ success: boolean; data?: { trafficTotal: number; trafficUsed: number; expiresAt: string | number }; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/profile`, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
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
  token: string,
  fallbackUser?: UserInfo | null,
  fallbackServers?: ServerInfo[]
): Promise<DashboardData> {
  const [profileRes, serversRes, trafficRes] = await Promise.all([
    fetchUserProfile(nodeApiUrl, token),
    fetchServerList(nodeApiUrl, token),
    fetchTrafficSummary(nodeApiUrl, token),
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

// 连接代理（通过本地 API）
export async function connectProxy(request: ConnectRequest & { token: string }): Promise<ConnectResponse> {
  console.log('connectProxy called:', { 
    url: `${LOCAL_API_URL}/connect`, 
    serverName: request.serverName,
    serverAddress: request.serverAddress,
    serverPort: request.serverPort,
    LOCAL_API_URL 
  });
  
  try {
    // 检查是否是 mock 用户（aldux 是默认的 mock 用户名）
    const isMockUser = request.username === 'aldux';
    
    let url = `${LOCAL_API_URL}/connect`;
    if (isMockUser) {
      url += '?mock=true';
    }
    
    const response = await api.post(url, request);
    console.log('connectProxy response:', response.data);
    return response.data;
  } catch (error: any) {
    console.error('Connect error details:', {
      message: error.message,
      code: error.code,
      response: error.response?.data,
      status: error.response?.status,
      config: {
        url: error.config?.url,
        method: error.config?.method,
      }
    });
    return {
      success: false,
      message: error.response?.data?.message || error.message || '连接失败',
    };
  }
}

// 断开代理（通过本地 API）
export async function disconnectProxy(): Promise<ConnectResponse> {
  try {
    const response = await api.post(`${LOCAL_API_URL}/disconnect`);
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
export async function getConnectionStatus(): Promise<{ connected: boolean; serverName: string }> {
  try {
    const response = await api.get(`${LOCAL_API_URL}/status`);
    return response.data;
  } catch (error) {
    console.error('Get status error:', error);
    return { connected: false, serverName: '' };
  }
}

// 获取日志（通过本地 API）
export async function getLogs(): Promise<{ logs: string[] }> {
  try {
    const response = await api.get(`${LOCAL_API_URL}/logs`);
    return response.data;
  } catch (error) {
    console.error('Get logs error:', error);
    return { logs: [] };
  }
}

// 修改密码（直接调用 Node API）
export async function changePassword(
  oldPassword: string,
  newPassword: string,
  nodeApiUrl: string,
  token: string
): Promise<{ success: boolean; message: string }> {
  try {
    const response = await api.post(`${nodeApiUrl}/api/v1/user/password`, {
      old_password: oldPassword,
      new_password: newPassword,
    }, {
      headers: { 'Authorization': `Bearer ${token}` },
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
export async function getUserPreferences(nodeApiUrl: string, token: string): Promise<{ success: boolean; data?: UserPreferences; message?: string }> {
  try {
    const response = await api.get(`${nodeApiUrl}/api/v1/user/preferences`, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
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
export async function updateUserPreferences(nodeApiUrl: string, token: string, preferences: UserPreferences): Promise<{ success: boolean; message?: string }> {
  try {
    const response = await api.post(`${nodeApiUrl}/api/v1/user/preferences`, preferences, {
      headers: { 'Authorization': `Bearer ${token}` },
    });
    return response.data;
  } catch (error: any) {
    console.error('Update preferences error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '更新设置失败',
    };
  }
}

// 获取服务器列表（模拟数据，实际应从管理面板获取）
export function getMockServers(): ServerInfo[] {
  return [
    {
      id: 'server-1',
      name: '美国节点 1',
      address: '154.219.122.205',
      port: 8443,
      wsPath: '/ws',
      location: '美国·洛杉矶',
      status: 'online',
    },
    {
      id: 'server-2',
      name: '日本节点 1',
      address: '127.0.0.1',
      port: 8443,
      wsPath: '/ws',
      location: '日本·东京',
      status: 'offline',
    },
  ];
}

// 获取模拟用户数据
export function getMockUser(): UserInfo {
  return {
    username: 'aldux',
    trafficTotal: 50 * 1024 * 1024 * 1024, // 50GB
    trafficUsed: 5 * 1024 * 1024 * 1024, // 5GB
    expiresAt: new Date(Date.now() + 30 * 24 * 60 * 60 * 1000).toISOString(),
    enabled: true,
  };
}
