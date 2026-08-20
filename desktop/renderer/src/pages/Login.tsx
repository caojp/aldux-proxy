import { useState, useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { User, Lock, Server, Eye, EyeOff, Shield, RefreshCw, AlertCircle, Check, Activity } from 'lucide-react';
import { useAppStore } from '../store';
import { login, getSliderCaptcha, verifySliderCaptcha } from '../utils/api';
import type { SliderCaptcha } from '../types';
import NetworkDiagnoseModal from '../components/NetworkDiagnoseModal';

export default function Login() {
  const navigate = useNavigate();
  
  const config = useAppStore((state) => state.config);
  const updateConfig = useAppStore((state) => state.updateConfig);
  
  const [username, setUsername] = useState(config.username || '');
  const [password, setPassword] = useState(config.password || '');
  const [nodeApiUrl, setNodeApiUrl] = useState(config.nodeApiUrl || config.managerApiUrl || 'https://www.aldus.cn:8443');
  const [rememberPassword, setRememberPassword] = useState(config.rememberPassword);
  const [autoLogin, setAutoLogin] = useState(config.autoLogin);
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [captchaToken, setCaptchaToken] = useState('');
  
  // 滑块验证码状态
  const [captcha, setCaptcha] = useState<SliderCaptcha | null>(null);
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const [sliderX, setSliderX] = useState(0);
  const [sliderStartX, setSliderStartX] = useState(0);
  const [isCaptchaVerified, setIsCaptchaVerified] = useState(false);
  const [showDiagnose, setShowDiagnose] = useState(false);
  const sliderRef = useRef<HTMLDivElement>(null);
  const sliderContainerRef = useRef<HTMLDivElement>(null);

  const createMockCaptcha = (): SliderCaptcha => {
    const bgImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iMzIwIiBoZWlnaHQ9IjE2MCIgeG1sbnM9Imh0dHA6Ly93d3cudzMub3JnLzIwMDAvc3ZnIj48cmVjdCB3aWR0aD0iMzIwIiBoZWlnaHQ9IjE2MCIgZmlsbD0iI2U0ZTZlOCIvPjxyZWN0IHg9IjE4MCIgeT0iNjAiIHdpZHRoPSI1MCIgaGVpZ2h0PSI1MCIgZmlsbD0icmdiYSgyNTUsIDI1NSwgMjU1LCAwLjUpIi8+PC9zdmc+';
    const sliderImage = 'data:image/svg+xml;base64,PHN2ZyB3aWR0aD0iNTAiIGhlaWdodD0iNTAiIHhtbG5zPSJodHRwOi8vd3d3LnczLm9yZy8yMDAwL3N2ZyI+PHJlY3Qgd2lkdGg9IjUwIiBoZWlnaHQ9IjUwIiBmaWxsPSIjNWUyMWZhIi8+PC9zdmc+';
    return {
      success: true,
      captcha_id: 'mock-captcha',
      slider_image: sliderImage,
      background_image: bgImage,
      slider_x: 180,
      slider_y: 60,
      slider_width: 50,
      slider_height: 50,
    };
  };

  const loadCaptcha = async () => {
    setCaptchaLoading(true);
    setIsCaptchaVerified(false);
    setSliderX(0);

    if (!username || !password) {
      console.log('Username or password not provided');
      setCaptcha(null);
      setCaptchaLoading(false);
      return;
    }

    try {
      const result = await getSliderCaptcha(nodeApiUrl, username, password);
      console.log('Captcha API result:', result);
      
      if (result.success && result.background_image && result.slider_image) {
        setCaptcha(result);
      } else {
        console.log('Server returned invalid data, using local captcha:', result.message);
        setCaptcha(createMockCaptcha());
      }
    } catch (err: any) {
      console.error('Captcha API error:', err);
      setCaptcha(createMockCaptcha());
    } finally {
      setCaptchaLoading(false);
    }
  };

  useEffect(() => {
    if (autoLogin && username && password) {
      console.log('Auto login enabled, attempting to login...');
      handleLogin();
      return;
    }
  }, []);

  useEffect(() => {
    if (username && password && !captcha) {
      loadCaptcha();
    }
  }, [username, password]);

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

  // 滑块释放时验证 - 调用后端验证接口
  useEffect(() => {
    const doVerify = async () => {
      if (!isDragging && sliderX > 0 && sliderContainerRef.current && !isCaptchaVerified && captcha) {
        const containerWidth = sliderContainerRef.current.clientWidth;
        const sliderButtonWidth = 40;
        const maxX = containerWidth - sliderButtonWidth;

        if (sliderX < maxX * 0.2) {
          setSliderX(0);
          return;
        }

        // 将滑块按钮的位置转换为背景图中拼图块的位置
        // 滑块轨道宽度(containerWidth)和背景图宽度(CaptchaWidth)一致（都是320px）
        // 但滑块按钮比拼图块窄，所以需要补偿偏移量
        // 后端期望的是拼图块(50x50)在背景图中的 X 坐标
        // 滑块按钮的 left 位置 + 按钮中心 = 拼图块的中心位置
        // 拼图块 X = 滑块 left + (sliderButtonWidth - puzzleWidth) / 2
        const puzzleWidth = captcha.slider_width || 50;
        const offset = (sliderButtonWidth - puzzleWidth) / 2;
        const actualSliderX = Math.round(sliderX + offset);

        const result = await verifySliderCaptcha(nodeApiUrl, captcha.captcha_id, actualSliderX);
        console.log('Captcha verify result:', result);

        if (result.success) {
          setIsCaptchaVerified(true);
          setCaptchaToken(result.token || '');
          setError('');
        } else {
          setError(result.message || '验证失败，请重试');
          setSliderX(0);
          setTimeout(() => setError(''), 2000);
        }
      }
    };

    if (!isDragging) {
      doVerify();
    }
  }, [isDragging]);

  const handleLogin = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();
    
    if (!username || !password) {
      setError('请输入用户名和密码');
      return;
    }

    if (!isCaptchaVerified && !autoLogin) {
      setError('请完成滑块验证');
      return;
    }

    setLoading(true);
    setError('');

    try {
      let result = await login(
        username, 
        password, 
        nodeApiUrl,
        captcha?.captcha_id || '',
        captchaToken || '',
        totpCode || undefined
      );
      
      console.log('Login result:', result);
      
      if (!result.success) {
        if (result.message?.includes('TOTP') || result.message?.includes('验证码')) {
          setError(result.message);
          setLoading(false);
          if (!autoLogin) {
            loadCaptcha();
          }
          return;
        }
        
        setError(result.message || '登录失败');
        setLoading(false);
        if (!autoLogin) {
          loadCaptcha();
        }
        return;
      }
      
      // 后端返回的数据结构: result.data.token, result.data.user_info, result.data.nodes
      const loginData = (result as any).data || result;
      const token = loginData.token || '';
      const userInfo = loginData.user_info || loginData.user;
      const nodes = loginData.nodes || loginData.servers || [];
      
      // 转换用户信息
      const user: any = userInfo ? {
        id: userInfo.id,
        username: userInfo.username,
        email: userInfo.email,
        trafficTotal: userInfo.traffic_total ?? userInfo.trafficTotal ?? 0,
        trafficUsed: userInfo.traffic_used ?? userInfo.trafficUsed ?? 0,
        expiresAt: userInfo.expires_at ?? userInfo.expiresAt ?? '',
        enabled: userInfo.enabled ?? true,
      } : null;
      
      // 转换节点列表
      const servers = Array.isArray(nodes) ? nodes.map((node: any) => ({
        id: node.id || '',
        name: node.name || '',
        address: node.address || '',
        port: node.port || 0,
        wsPath: node.ws_path || node.wsPath || '/ws',
        location: node.location || '',
        status: (node.status || 'online') as 'online' | 'offline',
      })) : [];
      
      console.log('Login data extracted:', { token, user, servers });
      useAppStore.getState().login(user, servers, token, password);

      updateConfig({
        username: rememberPassword ? username : '',
        password: rememberPassword ? password : '',
        rememberPassword,
        autoLogin,
        managerApiUrl: nodeApiUrl,
      });

      setTimeout(() => {
        const storeUser = useAppStore.getState().user;
        const storeServers = useAppStore.getState().servers;
        console.log('After login - store user:', storeUser);
        console.log('After login - store servers:', storeServers);
        console.log('After login - isLoggedIn:', useAppStore.getState().isLoggedIn);
        console.log('Navigating to dashboard...');
        navigate('/dashboard');
      }, 300);
    } catch (err: any) {
      console.error('Login error:', err);
      setError(err.message || '登录失败，请重试');
      if (!autoLogin) {
        loadCaptcha();
      }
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
            {(username && password) && (
              <div className="w-full">
                <label className="block text-xs font-medium text-gray-300 mb-2">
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
                  <div className="h-8 flex items-center justify-center bg-white/5 rounded-lg border border-white/10">
                    <div className="w-3 h-3 border-2 border-white/30 border-t-blue-500 rounded-full animate-spin" />
                  </div>
                ) : (
                  <div className="space-y-2 flex flex-col items-center">
                    {/* 验证码背景图 - 固定320x160与后端生成尺寸一致，确保像素位置准确 */}
                    <div 
                      className="bg-white/5 rounded-lg border border-white/10 overflow-hidden relative shadow-inner" 
                      style={{ width: '320px', height: '160px', minWidth: '320px', minHeight: '160px' }}
                    >
                      {captcha?.background_image ? (
                        <img 
                          src={captcha.background_image} 
                          alt="Captcha" 
                          width={320}
                          height={160}
                          style={{ width: '320px', height: '160px', objectFit: 'none', display: 'block' }}
                        />
                      ) : (
                        <div className="w-full h-full flex items-center justify-center bg-gradient-to-br from-blue-900/30 to-purple-900/30">
                          <div className="text-center text-gray-500">
                            <p className="text-xs">滑块验证码</p>
                            <p className="text-xs mt-1">拖动下方滑块完成验证</p>
                          </div>
                        </div>
                      )}
                      {captcha?.slider_image && captcha?.slider_y !== undefined && (
                        <img
                          src={captcha.slider_image}
                          alt="Slider"
                          className="absolute pointer-events-none"
                          width={captcha.slider_width || 50}
                          height={captcha.slider_height || 50}
                          style={{
                            // 滑块图像中心对齐滑块按钮中心，让拼图块和缺口视觉对齐
                            // 滑块按钮宽度 40px，滑块图像宽度 50px
                            // 偏移 = (按钮宽度 - 图像宽度) / 2 = (40-50)/2 = -5
                            left: `${sliderX - 5}px`,
                            top: `${captcha.slider_y}px`,
                            width: `${captcha.slider_width || 50}px`,
                            height: `${captcha.slider_height || 50}px`,
                            objectFit: 'none',
                          }}
                        />
                      )}
                    </div>

                    {/* 滑块 - 固定320px宽度与背景图一致 */}
                    <div 
                      ref={sliderContainerRef}
                      className="relative h-9 bg-gradient-to-r from-gray-800/50 to-gray-700/50 rounded-lg border border-white/10 overflow-hidden shadow-inner"
                      style={{ width: '320px' }}
                    >
                      {/* 已滑过的轨迹 */}
                      <div 
                        className="absolute left-0 top-0 h-full bg-gradient-to-r from-blue-500/50 to-purple-500/50 transition-all"
                        style={{ width: `${sliderX}px` }}
                      />
                      
                      {/* 提示文字 */}
                      <div className="absolute inset-0 flex items-center justify-center text-gray-400 text-xs pointer-events-none">
                        {isCaptchaVerified ? (
                          <span className="text-green-400 flex items-center gap-1">
                            <Check size={12} /> 验证成功
                          </span>
                        ) : isDragging ? '松开完成验证' : '向右拖动滑块'}
                      </div>
                      
                      {/* 滑块按钮 */}
                      <div
                        ref={sliderRef}
                        onMouseDown={handleSliderMouseDown}
                        onTouchStart={handleSliderTouchStart}
                        className={`absolute top-0 left-0 w-9 h-full flex items-center justify-center rounded-lg cursor-pointer transition-all select-none touch-none shadow-lg ${
                          isCaptchaVerified 
                            ? 'bg-gradient-to-r from-green-500 to-green-400' 
                            : isDragging 
                              ? 'bg-gradient-to-r from-blue-500 to-blue-400 scale-105' 
                              : 'bg-gradient-to-r from-blue-600 to-blue-500 hover:from-blue-500 hover:to-blue-400'
                        }`}
                        style={{ transform: `translateX(${sliderX}px)` }}
                      >
                        {isCaptchaVerified ? (
                          <Check size={16} className="text-white" />
                        ) : (
                          <svg className="w-5 h-5 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                            <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M17 8l4 4m0 0l-4 4m4-4H3" />
                          </svg>
                        )}
                      </div>
                    </div>
                  </div>
                )}
              </div>
            )}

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
              disabled={loading || !username || !password || !isCaptchaVerified}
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

            {/* 网络检查按钮 */}
            <button
              type="button"
              onClick={() => setShowDiagnose(true)}
              className="mt-3 w-full py-2 px-4 bg-white/5 hover:bg-white/10 text-gray-300 text-xs rounded-md border border-white/10 flex items-center justify-center gap-1.5 transition"
            >
              <Activity size={14} className="text-indigo-400" />
              网络环境检查
            </button>
          </form>
        </div>

        {/* 底部信息 */}
        <div className="text-center mt-3 text-gray-500 text-[10px]">
          <p>© 2024 Aldux Proxy. All rights reserved.</p>
          <p className="mt-0.5">Version 1.0.0</p>
        </div>
      </div>

      {/* 网络诊断弹窗 */}
      <NetworkDiagnoseModal
        open={showDiagnose}
        onClose={() => setShowDiagnose(false)}
        request={{
          managerApiUrl: config.managerApiUrl,
          nodeApiUrl: nodeApiUrl || config.nodeApiUrl,
        }}
      />
    </div>
  );
}
