import { http } from '@kit.NetworkKit';
import { AppStore, Profile, NodeInfo } from '../store/AppStore';

export interface ApiResult<T> {
  success: boolean;
  data?: T;
  error?: string;
}

export interface LoginResp {
  token: string;
}

export interface LoginReq {
  username: string;
  password: string;
  totp_code?: string;
  captcha_token?: string;
  client: string;
}

export interface NodeListResp {
  items: NodeInfo[];
}

export interface PingResp {
  ping_ms: number;
}

async function request<T>(method: string, path: string, body?: object): Promise<ApiResult<T>> {
  const req = http.createHttp();
  const url = AppStore.managerAddr + path;
  try {
    const resp = await req.request(url, {
      method: method as http.RequestMethod,
      header: {
        'Content-Type': 'application/json',
        'Authorization': AppStore.token ? ('Bearer ' + AppStore.token) : ''
      },
      extraData: body ? JSON.stringify(body) : undefined,
      connectTimeout: 10000,
      readTimeout: 15000
    });
    AppStore.netDebug = 'HTTP ' + resp.responseCode;
    const json: Record<string, Object> = JSON.parse(resp.result as string) as Record<string, Object>;
    if (resp.responseCode >= 200 && resp.responseCode < 300 && json['success'] !== false) {
      return { success: true, data: json['data'] as T };
    }
    const errMsg = json['message'] !== undefined ? (json['message'] as string) : ('HTTP ' + resp.responseCode);
    return { success: false, error: errMsg };
  } catch (e) {
    return { success: false, error: (e as Error).message };
  } finally {
    req.destroy();
  }
}

export interface CaptchaResp {
  captcha_id: string;
  background: string;
  slider: string;
  slider_x: number;
  slider_y: number;
  slider_width: number;
  slider_height: number;
}

export interface VerifyCaptchaReq {
  captcha_id: string;
  slider_x: number;
}

export interface ChangePasswordReq {
  old_password: string;
  new_password: string;
}

export interface ApiClient {
  login(username: string, password: string, totp?: string, captchaToken?: string): Promise<ApiResult<LoginResp>>;
  profile(): Promise<ApiResult<Profile>>;
  nodes(): Promise<ApiResult<NodeListResp>>;
  nodePing(nodeId: string): Promise<ApiResult<PingResp>>;
  logout(): Promise<ApiResult<object>>;
  getCaptcha(): Promise<ApiResult<CaptchaResp>>;
  verifyCaptcha(captchaId: string, sliderX: number): Promise<ApiResult<object>>;
  changePassword(oldPassword: string, newPassword: string): Promise<ApiResult<object>>;
}

export class ApiClientImpl implements ApiClient {
  login(username: string, password: string, totp?: string, captchaToken?: string): Promise<ApiResult<LoginResp>> {
    const reqBody: LoginReq = {
      username: username,
      password: password,
      totp_code: totp,
      captcha_token: captchaToken,
      client: 'desktop'
    };
    return request<LoginResp>('POST', '/api/v1/auth/login', reqBody);
  }

  profile(): Promise<ApiResult<Profile>> {
    return request<Profile>('GET', '/api/v1/user/profile');
  }

  nodes(): Promise<ApiResult<NodeListResp>> {
    return request<NodeListResp>('GET', '/api/v1/nodes?page=1&page_size=50');
  }

  nodePing(nodeId: string): Promise<ApiResult<PingResp>> {
    return request<PingResp>('POST', '/api/v1/nodes/' + nodeId + '/ping');
  }

  logout(): Promise<ApiResult<object>> {
    return request<object>('POST', '/api/v1/auth/logout');
  }

  getCaptcha(): Promise<ApiResult<CaptchaResp>> {
    return request<CaptchaResp>('GET', '/api/v1/captcha/slider');
  }

  verifyCaptcha(captchaId: string, sliderX: number): Promise<ApiResult<object>> {
    const body: VerifyCaptchaReq = {
      captcha_id: captchaId,
      slider_x: sliderX
    };
    return request<object>('POST', '/api/v1/captcha/slider/verify', body);
  }

  changePassword(oldPassword: string, newPassword: string): Promise<ApiResult<object>> {
    const body: ChangePasswordReq = {
      old_password: oldPassword,
      new_password: newPassword
    };
    return request<object>('POST', '/api/v1/user/change-password', body);
  }
}

export const api: ApiClient = new ApiClientImpl();

// SSE 封装（鸿蒙无原生 EventSource，用 http streaming；骨架接口预留，联通时实现）
export interface ConnEvent {
  state: string;
  detail?: string;
}

export interface SseHandler {
  onProfile?: (data: Profile) => void;
  onNodes?: (data: NodeInfo[]) => void;
  onConnStatus?: (data: ConnEvent) => void;
  onTraffic?: (up: number, down: number) => void;
  onHeartbeat?: (data: ConnEvent) => void;
}

export class SseClient {
  private running: boolean = false;

  start(handler: SseHandler): void {
    this.running = true;
    // TODO: 用 @ohos.net.http streaming 或 webSocket 模拟 SSE，端点与 manager 对齐后实现
    AppStore.addLog('INFO', 'system', 'SSE client skeleton started');
  }

  stop(): void {
    this.running = false;
  }
}
