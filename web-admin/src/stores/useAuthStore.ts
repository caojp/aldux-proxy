import { create } from 'zustand';
import type { User, LoginRequest } from '@/types';
import { authAPI, userAPI, setAuthToken, getAuthToken } from '@/api/client';

interface AuthState {
  token: string | null;
  user: User | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  error: string | null;

  // Actions
  login: (credentials: LoginRequest) => Promise<boolean>;
  logout: () => Promise<void>;
  refreshToken: () => Promise<boolean>;
  fetchUserProfile: () => Promise<boolean>;
  clearError: () => void;
  initAuth: () => void;
}

export const useAuthStore = create<AuthState>((set, get) => ({
  token: getAuthToken(),
  user: null,
  isAuthenticated: !!getAuthToken(),
  isLoading: false,
  error: null,

  login: async (credentials: LoginRequest): Promise<boolean> => {
    set({ isLoading: true, error: null });

    try {
      const response = await authAPI.login(credentials);

      if (response.success && response.data) {
        const { token, user_info } = response.data;

        // 管理端仅允许 admin 角色登录（后端已校验，前端双保险）
        if (user_info?.role !== 'admin') {
          set({
            error: '普通用户仅支持客户端登录，无法访问管理端',
            isLoading: false,
          });
          return false;
        }

        setAuthToken(token);
        set({
          token,
          user: user_info,
          isAuthenticated: true,
          isLoading: false,
        });
        return true;
      } else {
        set({
          error: response.message || '登录失败，请检查用户名和密码',
          isLoading: false,
        });
        return false;
      }
    } catch (error) {
      set({
        error: error instanceof Error ? error.message : '登录失败，请稍后重试',
        isLoading: false,
      });
      return false;
    }
  },

  logout: async (): Promise<void> => {
    try {
      await authAPI.logout();
    } catch (error) {
      console.error('Logout error:', error);
    } finally {
      setAuthToken(null);
      set({
        token: null,
        user: null,
        isAuthenticated: false,
      });
    }
  },

  refreshToken: async (): Promise<boolean> => {
    try {
      const response = await authAPI.refreshToken();

      if (response.success && response.data) {
        const { token } = response.data;
        setAuthToken(token);
        set({ token });
        return true;
      }
      return false;
    } catch (error) {
      console.error('Token refresh error:', error);
      return false;
    }
  },

  fetchUserProfile: async (): Promise<boolean> => {
    try {
      const response = await userAPI.getProfile();
      if (response.success && response.data) {
        set({ user: response.data });
        return true;
      }
      return false;
    } catch (error) {
      console.error('Fetch profile error:', error);
      return false;
    }
  },

  clearError: () => {
    set({ error: null });
  },

  initAuth: () => {
    const token = getAuthToken();
    if (token) {
      set({
        token,
        isAuthenticated: true,
      });
      // 自动获取用户信息
      get().fetchUserProfile();
    }
  },
}));
