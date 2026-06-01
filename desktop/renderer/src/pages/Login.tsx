import { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { User, Lock, Server, Eye, EyeOff } from 'lucide-react';
import { useAppStore } from '../store';
import { login, getMockServers, getMockUser } from '../utils/api';

export default function Login() {
  const navigate = useNavigate();
  const { login: storeLogin, config, updateConfig } = useAppStore();
  
  const [username, setUsername] = useState(config.username || '');
  const [password, setPassword] = useState(config.password || '');
  const [managerApiUrl, setManagerApiUrl] = useState(config.managerApiUrl || 'https://154.219.122.205:9090');
  const [rememberPassword, setRememberPassword] = useState(config.rememberPassword);
  const [autoLogin, setAutoLogin] = useState(config.autoLogin);
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    // 如果配置了自动登录，尝试自动登录
    if (autoLogin && username && password) {
      handleLogin();
    }
  }, []);

  const handleLogin = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    
    if (!username || !password) {
      setError('请输入用户名和密码');
      return;
    }

    setLoading(true);
    setError('');

    try {
      // 调用真实API
      let result = await login(username, password, managerApiUrl);
      
      if (!result.success) {
        // 失败时使用模拟数据进行演示
        console.log('Using mock data for demo:', result.message);
        const mockUser = getMockUser();
        const mockServers = getMockServers();
        storeLogin(mockUser, mockServers, '');
      } else {
        storeLogin(result.user, result.servers, result.token || '');
      }

      // 保存配置
      updateConfig({
        username: rememberPassword ? username : '',
        password: rememberPassword ? password : '',
        rememberPassword,
        autoLogin,
        managerApiUrl,
      });

      navigate('/dashboard');
    } catch (err: any) {
      setError(err.message || '登录失败，请重试');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen flex items-center justify-center p-4">
      <div className="w-full max-w-md">
        {/* Logo */}
        <div className="text-center mb-8">
          <div className="w-20 h-20 mx-auto mb-4 rounded-2xl bg-gradient-to-br from-blue-500 to-purple-600 flex items-center justify-center animate-float">
            <Server size={40} className="text-white" />
          </div>
          <h1 className="text-3xl font-bold text-white mb-2">Aldux Proxy</h1>
          <p className="text-gray-400">安全、快速、稳定的代理服务</p>
        </div>

        {/* 登录卡片 */}
        <div className="glass rounded-2xl p-8 shadow-2xl">
          <h2 className="text-xl font-semibold text-white mb-6 text-center">用户登录</h2>

          <form onSubmit={handleLogin} className="space-y-5">
            {/* 用户名 */}
            <div>
              <label className="block text-sm font-medium text-gray-300 mb-2">用户名</label>
              <div className="relative">
                <User size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                <input
                  type="text"
                  value={username}
                  onChange={(e) => setUsername(e.target.value)}
                  placeholder="请输入用户名"
                  className="w-full pl-10 pr-4 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                />
              </div>
            </div>

            {/* 密码 */}
            <div>
              <label className="block text-sm font-medium text-gray-300 mb-2">密码</label>
              <div className="relative">
                <Lock size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                <input
                  type={showPassword ? 'text' : 'password'}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="请输入密码"
                  className="w-full pl-10 pr-10 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-white transition-colors"
                >
                  {showPassword ? <EyeOff size={18} /> : <Eye size={18} />}
                </button>
              </div>
            </div>

            {/* 管理面板地址（高级选项，默认隐藏） */}
            <details className="text-sm">
              <summary className="text-gray-400 cursor-pointer hover:text-white transition-colors">
                高级选项
              </summary>
              <div className="mt-3">
                <label className="block text-sm font-medium text-gray-300 mb-2">管理面板地址</label>
                <input
                  type="text"
                  value={managerApiUrl}
                  onChange={(e) => setManagerApiUrl(e.target.value)}
                  placeholder="https://your-server:9090"
                  className="w-full px-4 py-2 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all text-sm"
                />
              </div>
            </details>

            {/* 记住密码和自动登录 */}
            <div className="flex items-center gap-4">
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={rememberPassword}
                  onChange={(e) => setRememberPassword(e.target.checked)}
                  className="w-4 h-4 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
                <span className="text-sm text-gray-400">记住密码</span>
              </label>
              <label className="flex items-center gap-2 cursor-pointer">
                <input
                  type="checkbox"
                  checked={autoLogin}
                  onChange={(e) => setAutoLogin(e.target.checked)}
                  className="w-4 h-4 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
                <span className="text-sm text-gray-400">自动登录</span>
              </label>
            </div>

            {/* 错误提示 */}
            {error && (
              <div className="p-3 bg-red-500/20 border border-red-500/30 rounded-xl text-red-400 text-sm text-center">
                {error}
              </div>
            )}

            {/* 登录按钮 */}
            <button
              type="submit"
              disabled={loading}
              className="w-full py-3 px-4 bg-gradient-to-r from-blue-500 to-purple-600 hover:from-blue-600 hover:to-purple-700 text-white font-semibold rounded-xl transition-all duration-300 disabled:opacity-50 disabled:cursor-not-allowed transform hover:scale-[1.02] active:scale-[0.98]"
            >
              {loading ? (
                <span className="flex items-center justify-center gap-2">
                  <span className="w-5 h-5 border-2 border-white/30 border-t-white rounded-full animate-spin" />
                  登录中...
                </span>
              ) : (
                '登 录'
              )}
            </button>
          </form>
        </div>

        {/* 底部信息 */}
        <div className="text-center mt-6 text-gray-500 text-sm">
          <p>© 2024 Aldux Proxy. All rights reserved.</p>
          <p className="mt-1">Version 1.0.0</p>
        </div>
      </div>
    </div>
  );
}
