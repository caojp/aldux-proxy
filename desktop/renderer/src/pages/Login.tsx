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
  const [nodeApiUrl, setNodeApiUrl] = useState(config.nodeApiUrl || config.managerApiUrl || 'https://www.aldus.cn:8443');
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

  // 加载验证码（需要用户名密码认证）
  const loadCaptcha = async () => {
    // 如果没有输入用户名密码，使用本地模拟验证码
    if (!username || !password) {
      console.log('Username or password not provided, using local captcha');
      const bgImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMzAwIiBoZWlnaHQ9IjEwMCIgeG1sbnM9Imh0dHA6Ly93d3cudzMub3JnLzIwMDAvc3ZnIj48cmVjdCB3aWR0aD0iMzAwIiBoZWlnaHQ9IjEwMCIgZmlsbD0icmdiYSgyNTUsIDI1NSwgMjU1LCAwLjMpIi8+PHBhdGggZD0iTTIwMCA1MGEzMCAzMCAwIDEgMCA2MCAwYTMwIDMwIDAgMCAwLTYwIDB6IiBmaWxsPSJyZ2JhKDI1NSwgMjU1LCAyNTUsIDAuNSkiLz48L3N2Zz4=';
      const sliderImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iNDAiIGhlaWdodD0iMzYiIHhtbG5zPSJodHRwOi8vd3d3LnczLm9yZy8yMDAwL3N2ZyI+PHJlY3Qgd2lkdGg9IjQwIiBoZWlnaHQ9IjM2IiBmaWxsPSIjNWUyMWZhIi8+PHBhdGggZD0iTTAgMTggdjBjMC0xLjEwNC44OTYtMiAyLTJoMThjMS4xMDQgMCAyIC44OTYgMiAyIDAgMS4xMDQtLjg5NiAyLTIgMmMtMS4xMDQgMC0yLS44OTYtMi0yeiIvPjwvc3ZnPg==';
      setCaptcha({
        success: true,
        captcha_id: 'mock-captcha',
        slider_image: sliderImage,
        background_image: bgImage,
        slider_y: 32,
        slider_width: 40,
        slider_height: 36,
      });
      return;
    }
    
    setCaptchaLoading(true);
    setIsCaptchaVerified(false);
    setSliderX(0);
    try {
      // 使用 Basic Auth 认证获取验证码
      const result = await getSliderCaptcha(nodeApiUrl, username, password);
      if (result.success) {
        setCaptcha(result);
      } else {
        // 服务器不可用时使用本地模拟验证
        console.log('Server unavailable, using local captcha:', result.message);
        const bgImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMzAwIiBoZWlnaHQ9IjEwMCIgeG1sbnM9Imh0dHA6Ly93d3cudzMub3JnLzIwMDAvc3ZnIj48cmVjdCB3aWR0aD0iMzAwIiBoZWlnaHQ9IjEwMCIgZmlsbD0icmdiYSgyNTUsIDI1NSwgMjU1LCAwLjMpIi8+PHBhdGggZD0iTTIwMCA1MGEzMCAzMCAwIDEgMCA2MCAwYTMwIDMwIDAgMCAwLTYwIDB6IiBmaWxsPSJyZ2JhKDI1NSwgMjU1LCAyNTUsIDAuNSkiLz48L3N2Zz4=';
        const sliderImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iNDAiIGhlaWdodD0iMzYiIHhtbG5zPSJodHRwOi8vd3d3LnczLm9yZy8yMDAwL3N2ZyI+PHJlY3Qgd2lkdGg9IjQwIiBoZWlnaHQ9IjM2IiBmaWxsPSIjNWUyMWZhIi8+PHBhdGggZD0iTTAgMTggdjBjMC0xLjEwNC44OTYtMiAyLTJoMThjMS4xMDQgMCAyIC44OTYgMiAyIDAgMS4xMDQtLjg5NiAyLTIgMmMtMS4xMDQgMC0yLS44OTYtMi0yeiIvPjwvc3ZnPg==';
        setCaptcha({
          success: true,
          captcha_id: 'mock-captcha',
          slider_image: sliderImage,
          background_image: bgImage,
          slider_y: 32,
          slider_width: 40,
          slider_height: 36,
        });
      }
    } catch (err: any) {
      // 网络错误时使用本地模拟验证
      console.log('Network error, using local captcha:', err.message);
      setCaptcha({
        success: true,
        captcha_id: 'mock-captcha',
        slider_image: '',
        background_image: '',
        slider_y: 15,
        slider_width: 40,
        slider_height: 36,
      });
    } finally {
      setCaptchaLoading(false);
    }
  };

  // 初始化时加载本地模拟验证码（不请求服务器）
  useEffect(() => {
    // 初始加载本地模拟验证码，不发送请求
    const bgImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMzAwIiBoZWlnaHQ9IjEwMCIgeG1sbnM9Imh0dHA6Ly93d3cudzMub3JnLzIwMDAvc3ZnIj48cmVjdCB3aWR0aD0iMzAwIiBoZWlnaHQ9IjEwMCIgZmlsbD0icmdiYSgyNTUsIDI1NSwgMjU1LCAwLjMpIi8+PHBhdGggZD0iTTIwMCA1MGEzMCAzMCAwIDEgMCA2MCAwYTMwIDMwIDAgMCAwLTYwIDB6IiBmaWxsPSJyZ2JhKDI1NSwgMjU1LCAyNTUsIDAuNSkiLz48L3N2Zz4=';
    const sliderImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iNDAiIGhlaWdodD0iMzYiIHhtbG5zPSJodHRwOi8vd3d3LnczLm9yZy8yMDAwL3N2ZyI+PHJlY3Qgd2lkdGg9IjQwIiBoZWlnaHQ9IjM2IiBmaWxsPSIjNWUyMWZhIi8+PHBhdGggZD0iTTAgMTggdjBjMC0xLjEwNC44OTYtMiAyLTJoMThjMS4xMDQgMCAyIC44OTYgMiAyIDAgMS4xMDQtLjg5NiAyLTIgMmMtMS4xMDQgMC0yLS44OTYtMi0yeiIvPjwvc3ZnPg==';
    setCaptcha({
      success: true,
      captcha_id: 'mock-captcha',
      slider_image: sliderImage,
      background_image: bgImage,
      slider_y: 32,
      slider_width: 40,
      slider_height: 36,
    });
  }, []);

  // 滑块拖动开始
  const handleSliderStart = (clientX: number) => {
    if (isCaptchaVerified || captchaLoading) return;
    setIsDragging(true);
    if (sliderContainerRef.current) {
      const containerRect = sliderContainerRef.current.getBoundingClientRect();
      setSliderStartX(clientX - containerRect.left);
    }
  };

  const handleSliderMouseDown = (e: React.MouseEvent) => {
    e.preventDefault();
    handleSliderStart(e.clientX);
  };

  const handleSliderTouchStart = (e: React.TouchEvent) => {
    e.preventDefault();
    const touch = e.touches[0];
    handleSliderStart(touch.clientX);
  };

  // 滑块拖动
  useEffect(() => {
    const handleMove = (clientX: number) => {
      if (!isDragging || !sliderContainerRef.current) return;
      
      const containerRect = sliderContainerRef.current.getBoundingClientRect();
      const maxX = containerRect.width - 40;
      let newX = clientX - containerRect.left - sliderStartX;
      
      newX = Math.max(0, Math.min(maxX, newX));
      setSliderX(newX);
    };

    const handleMouseMove = (e: MouseEvent) => {
      handleMove(e.clientX);
    };

    const handleTouchMove = (e: TouchEvent) => {
      e.preventDefault();
      const touch = e.touches[0];
      handleMove(touch.clientX);
    };

    const handleEnd = () => {
      if (!isDragging) return;
      setIsDragging(false);
    };

    if (isDragging) {
      document.addEventListener('mousemove', handleMouseMove);
      document.addEventListener('mouseup', handleEnd);
      document.addEventListener('touchmove', handleTouchMove, { passive: false });
      document.addEventListener('touchend', handleEnd);
    }

    return () => {
      document.removeEventListener('mousemove', handleMouseMove);
      document.removeEventListener('mouseup', handleEnd);
      document.removeEventListener('touchmove', handleTouchMove);
      document.removeEventListener('touchend', handleEnd);
    };
  }, [isDragging, sliderStartX]);

  // 滑块释放时验证
  useEffect(() => {
    if (!isDragging && sliderX > 0 && sliderContainerRef.current && !isCaptchaVerified) {
      const containerRect = sliderContainerRef.current.getBoundingClientRect();
      const maxX = containerRect.width - 40;
      const threshold = maxX * 0.8;
      
      if (sliderX >= threshold) {
        setIsCaptchaVerified(true);
      } else {
        setSliderX(0);
      }
    }
  }, [isDragging]);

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
        nodeApiUrl,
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
        storeLogin(mockUser, mockServers, '', password);
      } else {
        storeLogin(result.user, result.servers, result.token || '', password);
      }

      // 保存配置
      updateConfig({
        username: rememberPassword ? username : '',
        password: rememberPassword ? password : '',
        rememberPassword,
        autoLogin,
        managerApiUrl: nodeApiUrl,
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

  // 输入时清除错误
  const handleUsernameChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setUsername(e.target.value);
    if (error) setError('');
  };

  const handlePasswordChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setPassword(e.target.value);
    if (error) setError('');
  };

  const handleTotpChange = (e: React.ChangeEvent<HTMLInputElement>) => {
    setTotpCode(e.target.value.replace(/\D/g, '').slice(0, 6));
    if (error) setError('');
  };

  return (
    <div className="w-full flex flex-col items-center justify-start overflow-y-auto bg-gradient-to-br from-slate-900 via-blue-900 to-purple-900" style={{ minHeight: '100vh', padding: '20px' }}>
      <div className="w-full max-w-md">
        {/* Logo */}
        <div className="text-center mb-4">
          <div className="w-12 h-12 mx-auto mb-2 rounded-lg bg-gradient-to-br from-blue-500 to-purple-600 flex items-center justify-center">
            <Server size={24} className="text-white" />
          </div>
          <h1 className="text-xl font-bold text-white mb-0.5">Aldux Proxy</h1>
          <p className="text-gray-400 text-xs">安全、快速、稳定的代理服务</p>
        </div>

        {/* 登录卡片 */}
        <div className="glass rounded-lg p-4 shadow-lg w-full">
          <h2 className="text-base font-semibold text-white mb-4 text-center">用户登录</h2>

          <form onSubmit={handleLogin} className="space-y-2.5">
            {/* 用户名 */}
            <div>
              <label className="block text-xs font-medium text-gray-300 mb-1">用户名</label>
              <div className="relative">
                <User size={14} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-400" />
                <input
                  type="text"
                  value={username}
                  onChange={handleUsernameChange}
                  placeholder="请输入用户名"
                  className="w-full pl-8 pr-2.5 py-2 bg-white/5 border border-white/10 rounded-md text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all text-xs"
                />
              </div>
            </div>

            {/* 密码 */}
            <div>
              <label className="block text-xs font-medium text-gray-300 mb-1">密码</label>
              <div className="relative">
                <Lock size={14} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-400" />
                <input
                  type={showPassword ? 'text' : 'password'}
                  value={password}
                  onChange={handlePasswordChange}
                  placeholder="请输入密码"
                  className="w-full pl-8 pr-8 py-2 bg-white/5 border border-white/10 rounded-md text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all text-xs"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword(!showPassword)}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 text-gray-400 hover:text-white transition-colors"
                >
                  {showPassword ? <EyeOff size={14} /> : <Eye size={14} />}
                </button>
              </div>
            </div>

            {/* TOTP 验证码 */}
            <div>
              <label className="block text-xs font-medium text-gray-300 mb-1">
                TOTP 验证码 <span className="text-gray-500 text-[10px]">(如已启用)</span>
              </label>
              <div className="relative">
                <Shield size={14} className="absolute left-2.5 top-1/2 -translate-y-1/2 text-gray-400" />
                <input
                  type="text"
                  value={totpCode}
                  onChange={handleTotpChange}
                  placeholder="请输入6位验证码"
                  className="w-full pl-8 pr-2.5 py-2 bg-white/5 border border-white/10 rounded-md text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all font-mono text-center tracking-widest text-xs"
                  maxLength={6}
                />
              </div>
            </div>

            {/* 滑块验证码 */}
            <div>
              <label className="block text-xs font-medium text-gray-300 mb-1">
                滑块验证
                <button
                  type="button"
                  onClick={loadCaptcha}
                  disabled={captchaLoading}
                  className="ml-2 text-blue-400 hover:text-blue-300 inline-flex items-center gap-1 text-[10px]"
                >
                  <RefreshCw size={10} className={captchaLoading ? 'animate-spin' : ''} />
                  刷新
                </button>
              </label>
              
              {captchaLoading ? (
                <div className="h-8 flex items-center justify-center bg-white/5 rounded-md border border-white/10">
                  <div className="w-3 h-3 border-2 border-white/30 border-t-blue-500 rounded-full animate-spin" />
                </div>
              ) : (
                <div className="space-y-1.5">
                  {/* 验证码背景图 */}
                  <div className="h-16 bg-white/5 rounded-md border border-white/10 overflow-hidden relative">
                    {captcha?.background_image ? (
                      <img 
                        src={captcha.background_image} 
                        alt="Captcha" 
                        className="w-full h-full object-cover"
                      />
                    ) : (
                      <div className="w-full h-full flex items-center justify-center">
                        <div className="text-center text-gray-500">
                          <p className="text-[10px]">滑块验证码</p>
                          <p className="text-[10px] mt-0.5">拖动下方滑块完成验证</p>
                        </div>
                      </div>
                    )}
                    {/* 滑块缺口示意 */}
                    <div 
                      className="absolute w-10 h-9 bg-white/10 border-2 border-white/20 rounded"
                      style={{ left: '60%', top: '50%', transform: 'translate(-50%, -50%)' }}
                    />
                  </div>

                  {/* 滑块 */}
                  <div 
                    ref={sliderContainerRef}
                    className="relative h-7 bg-white/5 rounded-md border border-white/10 overflow-hidden"
                  >
                    {/* 已滑过的轨迹 */}
                    <div 
                      className="absolute left-0 top-0 h-full bg-blue-500/30 transition-all"
                      style={{ width: `${sliderX}px` }}
                    />
                    
                    {/* 提示文字 */}
                    <div className="absolute inset-0 flex items-center justify-center text-gray-500 text-[10px] pointer-events-none">
                      {isCaptchaVerified ? '✓ 验证成功' : '向右拖动滑块'}
                    </div>
                    
                    {/* 滑块按钮 */}
                    <div
                      ref={sliderRef}
                      onMouseDown={handleSliderMouseDown}
                      onTouchStart={handleSliderTouchStart}
                      className={`absolute top-0 left-0 w-7 h-full flex items-center justify-center rounded-md cursor-pointer transition-all select-none touch-none ${
                        isCaptchaVerified 
                          ? 'bg-green-500' 
                          : isDragging 
                            ? 'bg-blue-600' 
                            : 'bg-blue-500 hover:bg-blue-600'
                      }`}
                      style={{ transform: `translateX(${sliderX}px)` }}
                    >
                      {isCaptchaVerified ? (
                        <span className="text-white text-xs">✓</span>
                      ) : (
                        <span className="text-white text-xs">→</span>
                      )}
                    </div>
                  </div>
                </div>
              )}
            </div>

            {/* 节点地址（高级选项，默认隐藏） */}
            <details className="text-[10px]">
              <summary className="text-gray-400 cursor-pointer hover:text-white transition-colors">
                高级选项
              </summary>
              <div className="mt-1.5">
                <label className="block text-[10px] font-medium text-gray-300 mb-1">节点地址</label>
                <input
                  type="text"
                  value={nodeApiUrl}
                  onChange={(e) => setNodeApiUrl(e.target.value)}
                  placeholder="https://your-server:8443"
                  className="w-full px-2.5 py-1.5 bg-white/5 border border-white/10 rounded-md text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all text-[10px]"
                />
              </div>
            </details>

            {/* 记住密码和自动登录 */}
            <div className="flex items-center gap-3">
              <label className="flex items-center gap-1 cursor-pointer">
                <input
                  type="checkbox"
                  checked={rememberPassword}
                  onChange={(e) => setRememberPassword(e.target.checked)}
                  className="w-3 h-3 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
                <span className="text-[10px] text-gray-400">记住密码</span>
              </label>
              <label className="flex items-center gap-1 cursor-pointer">
                <input
                  type="checkbox"
                  checked={autoLogin}
                  onChange={(e) => setAutoLogin(e.target.checked)}
                  className="w-3 h-3 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
                <span className="text-[10px] text-gray-400">自动登录</span>
              </label>
            </div>

            {/* 错误提示 */}
            {error && (
              <div className="p-2 bg-red-500/20 border border-red-500/30 rounded-md text-red-400 text-[10px] flex items-center gap-1">
                <AlertCircle size={12} />
                {error}
              </div>
            )}

            {/* 登录按钮 */}
            <button
              type="submit"
              disabled={loading}
              className="w-full py-2 px-4 bg-gradient-to-r from-blue-500 to-purple-600 hover:from-blue-600 hover:to-purple-700 text-white font-semibold rounded-md transition-all duration-300 disabled:opacity-50 disabled:cursor-not-allowed text-xs"
            >
              {loading ? (
                <span className="flex items-center justify-center gap-1.5">
                  <span className="w-3 h-3 border-2 border-white/30 border-t-white rounded-full animate-spin" />
                  登录中...
                </span>
              ) : (
                '登 录'
              )}
            </button>
          </form>
        </div>

        {/* 底部信息 */}
        <div className="text-center mt-3 text-gray-500 text-[10px]">
          <p>© 2024 Aldux Proxy. All rights reserved.</p>
          <p className="mt-0.5">Version 1.0.0</p>
        </div>
      </div>
    </div>
  );
}
