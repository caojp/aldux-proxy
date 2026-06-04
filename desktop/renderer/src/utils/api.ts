import axios from 'axios';
import { LoginResponse, ConnectRequest, ConnectResponse, UserInfo, ServerInfo, SliderCaptcha } from '../types';

// 创建 axios 实例
const api = axios.create({
  timeout: 10000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// 本地 Go 后端 API
const LOCAL_API_URL = 'http://127.0.0.1:18080/api';

// 获取滑块验证码
export async function getSliderCaptcha(managerApiUrl: string): Promise<SliderCaptcha> {
  try {
    const response = await api.get(`${LOCAL_API_URL}/captcha?manager_url=${encodeURIComponent(managerApiUrl)}`);
    return response.data;
  } catch (error: any) {
    console.error('Get captcha error:', error);
    return {
      success: false,
      captcha_id: '',
      slider_image: '',
      background_image: '',
      slider_y: 0,
      slider_width: 0,
      slider_height: 0,
      message: error.response?.data?.message || error.message || '获取验证码失败',
    };
  }
}

// 登录验证（通过本地 API 代理到管理面板）
export async function login(
  username: string,
  password: string,
  managerApiUrl: string,
  captchaId: string,
  captchaSliderX: number,
  totpCode?: string
): Promise<LoginResponse> {
  try {
    const response = await api.post(`${LOCAL_API_URL}/login`, {
      username,
      password,
      managerApiUrl,
      captcha_id: captchaId,
      captcha_slider_x: captchaSliderX,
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

// 刷新用户信息
export async function refreshProfile(): Promise<{ success: boolean; user?: UserInfo; message?: string }> {
  try {
    const response = await api.post(`${LOCAL_API_URL}/refresh-profile`);
    return response.data;
  } catch (error: any) {
    console.error('Refresh profile error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '刷新失败',
    };
  }
}

// 连接代理
export async function connectProxy(request: ConnectRequest & { token: string }): Promise<ConnectResponse> {
  try {
    const response = await api.post(`${LOCAL_API_URL}/connect`, request);
    return response.data;
  } catch (error: any) {
    console.error('Connect error:', error);
    return {
      success: false,
      message: error.response?.data?.message || error.message || '连接失败',
    };
  }
}

// 断开代理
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

// 获取连接状态
export async function getConnectionStatus(): Promise<{ connected: boolean; serverName: string }> {
  try {
    const response = await api.get(`${LOCAL_API_URL}/status`);
    return response.data;
  } catch (error) {
    console.error('Get status error:', error);
    return { connected: false, serverName: '' };
  }
}

// 获取日志
export async function getLogs(): Promise<{ logs: string[] }> {
  try {
    const response = await api.get(`${LOCAL_API_URL}/logs`);
    return response.data;
  } catch (error) {
    console.error('Get logs error:', error);
    return { logs: [] };
  }
}

// 修改密码
export async function changePassword(
  oldPassword: string,
  newPassword: string,
  token: string
): Promise<{ success: boolean; message: string }> {
  try {
    const response = await api.post(`${LOCAL_API_URL}/change-password`, {
      oldPassword,
      newPassword,
      token,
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
