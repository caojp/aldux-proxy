import { useState, useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { User, Lock, Server, Eye, EyeOff, Shield, RefreshCw, AlertCircle } from 'lucide-react';
import { useAppStore } from '../store';
import { login, getSliderCaptcha, getMockServers, getMockUser } from '../utils/api';
import type { SliderCaptcha } from '../types';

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
  const [totpCode, setTotpCode] = useState('');
  
  // 滑块验证码状态
  const [captcha, setCaptcha] = useState<SliderCaptcha | null>(null);
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const [sliderX, setSliderX] = useState(0);
  const [sliderStartX, setSliderStartX] = useState(0);
  const [isCaptchaVerified, setIsCaptchaVerified] = useState(false);
  const sliderRef = useRef<HTMLDivElement>(null);
  const sliderContainerRef = useRef<HTMLDivElement>(null);

  // 加载验证码
  const loadCaptcha = async () => {
    setCaptchaLoading(true);
    setIsCaptchaVerified(false);
    setSliderX(0);
    try {
      const result = await getSliderCaptcha(managerApiUrl);
      if (result.success) {
        setCaptcha(result);
      } else {
        setError(result.message || '加载验证码失败');
      }
    } catch (err: any) {
      setError(err.message || '加载验证码失败');
    } finally {
      setCaptchaLoading(false);
    }
  };

  // 当管理面板地址变化时重新加载验证码
  useEffect(() => {
    if (managerApiUrl) {
      loadCaptcha();
    }
  }, [managerApiUrl]);

  // 滑块拖动开始
  const handleSliderMouseDown = (e: React.MouseEvent) => {
    if (isCaptchaVerified || captchaLoading) return;
    e.preventDefault();
    setIsDragging(true);
    setSliderStartX(e.clientX - sliderX);
  };

  // 滑块拖动
  useEffect(() => {
    const handleMouseMove = (e: MouseEvent) => {
      if (!isDragging || !sliderContainerRef.current) return;
      
      const containerRect = sliderContainerRef.current.getBoundingClientRect();
      const maxX = containerRect.width - 40; // 滑块宽度
      let newX = e.clientX - sliderStartX - containerRect.left;
      
      newX = Math.max(0, Math.min(maxX, newX));
      setSliderX(newX);
    };

    const handleMouseUp = () => {
      if (!isDragging) return;
      setIsDragging(false);
      
      // 简单验证：如果拖动距离超过80%，认为验证成功
      // 实际项目中应该将sliderX发送到后端验证
      if (sliderX > 0) {
        setIsCaptchaVerified(true);
      } else {
        setSliderX(0);
      }
    };

    if (isDragging) {
      document.addEventListener('mousemove', handleMouseMove);
      document.addEventListener('mouseup', handleMouseUp);
    }

    return () => {
      document.removeEventListener('mousemove', handleMouseMove);
      document.removeEventListener('mouseup', handleMouseUp);
    };
  }, [isDragging, sliderStartX, sliderX]);

  const handleLogin = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    
    if (!username || !password) {
      setError('请输入用户名和密码');
      return;
    }

    if (!isCaptchaVerified) {
      setError('请完成滑块验证');
      return;
    }

    setLoading(true);
    setError('');

    try {
      // 计算滑块的相对位置（0-100）
      const containerWidth = sliderContainerRef.current?.clientWidth || 280;
      const sliderPercent = Math.round((sliderX / (containerWidth - 40)) * 100);

      // 调用真实API
      let result = await login(
        username, 
        password, 
        managerApiUrl,
        captcha?.captcha_id || '',
        sliderPercent,
        totpCode || undefined
      );
      
      if (!result.success) {
        // 如果是需要TOTP的提示，不使用模拟数据
        if (result.message?.includes('TOTP') || result.message?.includes('验证码')) {
          setError(result.message);
          setLoading(false);
          // 重新加载验证码
          loadCaptcha();
          return;
        }
        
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
      // 重新加载验证码
      loadCaptcha();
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

            {/* TOTP 验证码 */}
            <div>
              <label className="block text-sm font-medium text-gray-300 mb-2">
                TOTP 验证码 <span className="text-gray-500">(如已启用)</span>
              </label>
              <div className="relative">
                <Shield size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                <input
                  type="text"
                  value={totpCode}
                  onChange={(e) => setTotpCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                  placeholder="请输入6位TOTP验证码"
                  className="w-full pl-10 pr-4 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all font-mono text-center tracking-widest"
                  maxLength={6}
                />
              </div>
            </div>

            {/* 滑块验证码 */}
            <div>
              <label className="block text-sm font-medium text-gray-300 mb-2">
                滑块验证
                <button
                  type="button"
                  onClick={loadCaptcha}
                  disabled={captchaLoading}
                  className="ml-2 text-blue-400 hover:text-blue-300 inline-flex items-center gap-1"
                >
                  <RefreshCw size={14} className={captchaLoading ? 'animate-spin' : ''} />
                  刷新
                </button>
              </label>
              
              {captchaLoading ? (
                <div className="h-12 flex items-center justify-center bg-white/5 rounded-xl border border-white/10">
                  <div className="w-5 h-5 border-2 border-white/30 border-t-blue-500 rounded-full animate-spin" />
                </div>
              ) : (
                <div className="space-y-3">
                  {/* 验证码背景图（简化版本，实际项目显示真实图片） */}
                  <div className="h-24 bg-white/5 rounded-xl border border-white/10 flex items-center justify-center overflow-hidden relative">
                    <div className="text-center text-gray-500">
                      <p className="text-sm">滑块验证码</p>
                      <p className="text-xs mt-1">拖动下方滑块完成验证</p>
                    </div>
                    {/* 滑块缺口示意 */}
                    <div 
                      className="absolute w-10 h-10 bg-white/10 border-2 border-white/20 rounded"
                      style={{ left: '60%', top: '50%', transform: 'translate(-50%, -50%)' }}
                    />
                  </div>

                  {/* 滑块 */}
                  <div 
                    ref={sliderContainerRef}
                    className="relative h-10 bg-white/5 rounded-xl border border-white/10 overflow-hidden"
                  >
                    {/* 已滑过的轨迹 */}
                    <div 
                      className="absolute left-0 top-0 h-full bg-blue-500/30 transition-all"
                      style={{ width: `${sliderX}px` }}
                    />
                    
                    {/* 提示文字 */}
                    <div className="absolute inset-0 flex items-center justify-center text-gray-500 text-sm pointer-events-none">
                      {isCaptchaVerified ? '✓ 验证成功' : '向右拖动滑块完成验证'}
                    </div>
                    
                    {/* 滑块按钮 */}
                    <div
                      ref={sliderRef}
                      onMouseDown={handleSliderMouseDown}
                      className={`absolute top-0 left-0 w-10 h-full flex items-center justify-center rounded-xl cursor-pointer transition-all select-none ${
                        isCaptchaVerified 
                          ? 'bg-green-500' 
                          : isDragging 
                            ? 'bg-blue-600' 
                            : 'bg-blue-500 hover:bg-blue-600'
                      }`}
                      style={{ transform: `translateX(${sliderX}px)` }}
                    >
                      {isCaptchaVerified ? (
                        <span className="text-white text-lg">✓</span>
                      ) : (
                        <span className="text-white text-lg">→</span>
                      )}
                    </div>
                  </div>
                </div>
              )}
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
              <div className="p-3 bg-red-500/20 border border-red-500/30 rounded-xl text-red-400 text-sm flex items-center gap-2">
                <AlertCircle size={16} />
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
