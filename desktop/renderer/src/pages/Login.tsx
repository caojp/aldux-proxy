import { useState, useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  User,
  Lock,
  Server,
  Eye,
  EyeOff,
  Shield,
  RefreshCw,
  AlertCircle,
  Check,
  Activity,
  X,
  Monitor,
  Sun,
  Moon,
  ShieldCheck,
  Zap,
  Globe2,
} from 'lucide-react';
import { useAppStore } from '../store';
import { login, getSliderCaptcha, verifySliderCaptcha } from '../utils/api';
import type { SliderCaptcha } from '../types';
import NetworkDiagnoseModal from '../components/NetworkDiagnoseModal';

type ThemeMode = 'system' | 'light' | 'dark';

const THEME_CYCLE: ThemeMode[] = ['system', 'light', 'dark'];
const THEME_LABEL: Record<ThemeMode, string> = {
  system: '跟随系统',
  light: '亮色',
  dark: '深色',
};

/**
 * 服务器地址规范化：补全缺失的协议头。
 * 用户手动更新 Manager 地址时常只填 "www.aldus.cn:8443"，不带协议会导致
 * axios 报 "Invalid URL"，这里统一补 https://（本产品服务端默认 TLS）。
 */
function normalizeServerUrl(raw: string): string {
  const trimmed = (raw || '').trim();
  if (!trimmed) return trimmed;
  if (/^https?:\/\//i.test(trimmed)) return trimmed;
  return `https://${trimmed}`;
}

export default function Login() {
  const navigate = useNavigate();

  const config = useAppStore((state) => state.config);
  const updateConfig = useAppStore((state) => state.updateConfig);

  const [username, setUsername] = useState(config.username || '');
  // 记住的密码以密文（safeStorage）落盘，启动后经解密填充，初始不显示密文
  const [password, setPassword] = useState('');
  const [nodeApiUrl, setNodeApiUrl] = useState(config.nodeApiUrl || config.managerApiUrl || '');
  const [rememberPassword, setRememberPassword] = useState(config.rememberPassword);
  const [autoLogin, setAutoLogin] = useState(config.autoLogin);
  const [showPassword, setShowPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [totpCode, setTotpCode] = useState('');
  const [captchaToken, setCaptchaToken] = useState('');
  const [appVersion, setAppVersion] = useState('1.0.0');
  const [showDiagnose, setShowDiagnose] = useState(false);

  // 滑块验证码状态
  const [captcha, setCaptcha] = useState<SliderCaptcha | null>(null);
  const [captchaLoading, setCaptchaLoading] = useState(false);
  const [isDragging, setIsDragging] = useState(false);
  const [sliderX, setSliderX] = useState(0);
  const [sliderStartX, setSliderStartX] = useState(0);
  const [isCaptchaVerified, setIsCaptchaVerified] = useState(false);
  const [showCaptcha, setShowCaptcha] = useState(false);
  const sliderRef = useRef<HTMLDivElement>(null);
  const sliderContainerRef = useRef<HTMLDivElement>(null);

  // captcha 弹层内部的错误提示（区别于表单级 error state）
  const [captchaError, setCaptchaError] = useState('');

  const loadCaptcha = async () => {
    setCaptchaLoading(true);
    setCaptchaError('');
    setIsCaptchaVerified(false);
    setSliderX(0);

    // 统一规范化地址，保证验证码请求与登录请求打到同一地址
    const normalized = normalizeServerUrl(nodeApiUrl);
    if (normalized !== nodeApiUrl) setNodeApiUrl(normalized);

    // captcha 是公开接口，不需要 username/password。但 nodeApiUrl 为空时不能请求
    if (!normalized) {
      setCaptchaError('请先填写服务器地址');
      setCaptcha(null);
      setCaptchaLoading(false);
      return;
    }

    try {
      // 纯净 GET，不携带任何认证头（Manager / Node 代理层 captcha 接口无 auth:true）
      const result = await getSliderCaptcha(normalized);

      console.log('[login] loadCaptcha result:', {
        success: result.success,
        hasBg: !!result.background_image,
        hasSlider: !!result.slider_image,
        bgLength: result.background_image?.length || 0,
      });

      if (result.success && result.background_image && result.slider_image) {
        setCaptcha(result);
      } else {
        // 不用 mock 假装成功 —— 直接让弹层显示"加载失败"提示，
        // 避免用户看到一个灰色占位图却以为是服务端返回的真图片
        setCaptcha(null);
        setCaptchaError(result.message || '验证码加载失败，请检查服务器地址后点击刷新');
      }
    } catch (e: any) {
      console.error('[login] loadCaptcha 异常:', e);
      setCaptcha(null);
      const statusText = e?.code === 'ECONNABORTED' || e?.code === 'ERR_CANCELED'
        ? '请求超时'
        : e?.response?.status
          ? `服务端返回 ${e.response.status}`
          : '网络错误';
      setCaptchaError(`验证码加载失败（${statusText}），请检查服务器地址后点击刷新`);
    } finally {
      setCaptchaLoading(false);
    }
  };

  // 启动时异步解密"记住的密码"（密文在 safeStorage 中），解密完成后按需自动登录
  useEffect(() => {
    const stored = config.password || '';
    const tryLogin = (plain: string) => {
      if (autoLogin && username && plain) {
        handleLogin();
      }
    };

    if (!stored) return;
    if (window.electronAPI?.decryptSecret) {
      window.electronAPI
        .decryptSecret(stored)
        .then((r) => {
          const plain = r?.ok ? r.value : '';
          setPassword(plain);
          tryLogin(plain);
        })
        .catch(() => {
          // 解密失败（系统钥匙串不可用/数据损坏）：不填充密码，由用户手动输入
          setPassword('');
        });
    } else {
      // 旧版环境（无 preload 加密能力）：按明文兼容处理
      setPassword(stored);
      tryLogin(stored);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    if (window.electronAPI?.getAppVersion) {
      window.electronAPI
        .getAppVersion()
        .then((v: string) => v && setAppVersion(v))
        .catch(() => {});
    }
  }, []);

  // 拖动开始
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
    handleSliderStart(e.touches[0].clientX);
  };

  // 拖动中
  useEffect(() => {
    const handleMove = (clientX: number) => {
      if (!isDragging || !sliderContainerRef.current) return;
      const containerRect = sliderContainerRef.current.getBoundingClientRect();
      const maxX = containerRect.width - 40;
      let newX = clientX - containerRect.left - sliderStartX;
      newX = Math.max(0, Math.min(maxX, newX));
      setSliderX(newX);
    };

    const handleMouseMove = (e: MouseEvent) => handleMove(e.clientX);
    const handleTouchMove = (e: TouchEvent) => {
      e.preventDefault();
      handleMove(e.touches[0].clientX);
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

  // 拖动结束后校验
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

        const puzzleWidth = captcha.slider_width || 50;
        const offset = (sliderButtonWidth - puzzleWidth) / 2;
        const actualSliderX = Math.round(sliderX + offset);

        const result = await verifySliderCaptcha(nodeApiUrl, captcha.captcha_id, actualSliderX);

        if (result.success) {
          setIsCaptchaVerified(true);
          setCaptchaToken(result.token || '');
          setError('');
          // 验证成功后短暂停留再关闭弹层，让用户看到成功反馈
          setTimeout(() => setShowCaptcha(false), 550);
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
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isDragging]);

  const openCaptcha = () => {
    const normalized = normalizeServerUrl(nodeApiUrl);
    if (!normalized) {
      setError('请先填写服务器地址');
      return;
    }
    setError('');
    setShowCaptcha(true);
    if (!captcha || !isCaptchaVerified) {
      loadCaptcha();
    }
  };

  const handleLogin = async (e?: React.FormEvent) => {
    if (e) e.preventDefault();

    if (!username || !password) {
      setError('请输入用户名和密码');
      return;
    }

    // 登录前规范化地址（兜底 onBlur）：确保下面的登录/验证码/保存都使用同一地址
    const finalNodeApiUrl = normalizeServerUrl(nodeApiUrl);
    if (finalNodeApiUrl !== nodeApiUrl) {
      setNodeApiUrl(finalNodeApiUrl);
    }

    // 未完成验证时，引导用户打开验证弹层，而不是让按钮"点了没反应"
    if (!isCaptchaVerified && !autoLogin) {
      setError('请先完成滑块验证');
      setShowCaptcha(true);
      if (!captcha) loadCaptcha();
      return;
    }

    setLoading(true);
    setError('');

    try {
      const result = await login(
        username,
        password,
        finalNodeApiUrl,
        captcha?.captcha_id || '',
        captchaToken || '',
        totpCode || undefined
      );

      if (!result.success) {
        if (result.message?.includes('TOTP') || result.message?.includes('验证码')) {
          setError(result.message);
          setLoading(false);
          if (!autoLogin) {
            setIsCaptchaVerified(false);
            setCaptchaToken('');
            loadCaptcha();
          }
          return;
        }

        setError(result.message || '登录失败');
        setLoading(false);
        if (!autoLogin) {
          setIsCaptchaVerified(false);
          setCaptchaToken('');
          loadCaptcha();
        }
        return;
      }

      const loginData = (result as any).data || result;
      const token = loginData.token || '';
      const userInfo = loginData.user_info || loginData.user;
      const nodes = loginData.nodes || loginData.servers || [];

      const user: any = userInfo
        ? {
            id: userInfo.id,
            username: userInfo.username,
            email: userInfo.email,
            trafficTotal: userInfo.traffic_total ?? userInfo.trafficTotal ?? 0,
            trafficUsed: userInfo.traffic_used ?? userInfo.trafficUsed ?? 0,
            expiresAt: userInfo.expires_at ?? userInfo.expiresAt ?? '',
            enabled: userInfo.enabled ?? true,
          }
        : null;

      const servers = Array.isArray(nodes)
        ? nodes.map((node: any) => ({
            id: node.id || '',
            name: node.name || '',
            address: node.address || '',
            port: node.port || 0,
            wsPath: node.ws_path || node.wsPath || '/ws',
            location: node.location || '',
            status: (node.status || 'online') as 'online' | 'offline',
          }))
        : [];

      useAppStore.getState().login(user, servers, token, password);

      // 记住密码时以 safeStorage 密文落盘；加密不可用（如 Linux 无钥匙串）时回退明文并告警
      let storedPassword = '';
      if (rememberPassword) {
        try {
          const enc = await window.electronAPI?.encryptSecret?.(password);
          if (enc?.ok) {
            storedPassword = enc.value;
          } else {
            storedPassword = password;
            useAppStore
              .getState()
              .addLog('warn', `密码将明文保存：系统安全存储不可用（${enc?.message || '未知原因'}）`);
          }
        } catch {
          storedPassword = password;
          useAppStore.getState().addLog('warn', '密码加密失败，已回退为明文保存');
        }
      }
      updateConfig({
        username: rememberPassword ? username : '',
        password: storedPassword,
        rememberPassword,
        autoLogin,
        // 手动更新的服务器地址同时写入 nodeApiUrl 与 managerApiUrl：
        // nodeApiUrl 供登录/Dashboard API 调用，managerApiUrl 供代理客户端 -manager 使用
        nodeApiUrl: finalNodeApiUrl,
        managerApiUrl: finalNodeApiUrl,
      });

      setTimeout(() => {
        navigate('/dashboard');
      }, 200);
    } catch (err: any) {
      setError(err.message || '登录失败，请重试');
      if (!autoLogin) {
        setIsCaptchaVerified(false);
        setCaptchaToken('');
        loadCaptcha();
      }
    } finally {
      setLoading(false);
    }
  };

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

  const cycleTheme = () => {
    const idx = THEME_CYCLE.indexOf(config.themeMode as ThemeMode);
    const next = THEME_CYCLE[(idx + 1) % THEME_CYCLE.length];
    updateConfig({ themeMode: next });
  };

  const ThemeIcon = config.themeMode === 'light' ? Sun : config.themeMode === 'dark' ? Moon : Monitor;

  const captchaReady = !captchaLoading && !!captcha;

  return (
    <div className="relative h-full w-full overflow-y-auto app-bg">
      {/* 背景光斑 */}
      <div aria-hidden className="pointer-events-none absolute inset-0 overflow-hidden">
        <div
          className="absolute -left-40 -top-40 w-[560px] h-[560px] rounded-full blur-3xl"
          style={{ background: 'radial-gradient(circle, rgb(var(--brand) / 0.16), transparent 68%)' }}
        />
        <div
          className="absolute -right-28 top-1/3 w-[440px] h-[440px] rounded-full blur-3xl"
          style={{ background: 'radial-gradient(circle, rgb(139 92 246 / 0.14), transparent 70%)' }}
        />
      </div>

      <div className="relative min-h-full flex flex-col items-center justify-center px-6 py-10">
        <div className="w-full max-w-[1000px] fade-in-up">
          <div
            className="overflow-hidden grid md:grid-cols-[1.1fr_minmax(0,432px)] rounded-[20px]"
            style={{
              background: 'rgb(var(--bg-surface))',
              border: '1px solid rgb(var(--border-subtle))',
              boxShadow:
                'inset 0 1px 0 var(--card-top-highlight), 0 1px 2px rgb(var(--shadow) / 0.06), 0 28px 64px -28px rgb(var(--shadow) / 0.5)',
            }}
          >
            {/* ── 左：品牌面板 ── */}
            <aside
              className="hidden md:flex relative flex-col justify-between p-10 overflow-hidden"
              style={{ background: 'var(--brand-panel)' }}
            >
              {/* 点阵纹理 */}
              <div
                aria-hidden
                className="pointer-events-none absolute inset-0"
                style={{
                  backgroundImage: 'radial-gradient(rgb(var(--brand) / 0.18) 1px, transparent 1px)',
                  backgroundSize: '22px 22px',
                  WebkitMaskImage: 'linear-gradient(160deg, #000 0%, transparent 70%)',
                  maskImage: 'linear-gradient(160deg, #000 0%, transparent 70%)',
                }}
              />
              {/* 品牌光晕 */}
              <div
                aria-hidden
                className="pointer-events-none absolute -right-28 -top-28 w-[340px] h-[340px] rounded-full blur-3xl"
                style={{ background: 'radial-gradient(circle, rgb(var(--brand) / 0.26), transparent 70%)' }}
              />

              <div className="relative">
                <div className="flex items-center gap-3.5">
                  <div className="relative">
                    <div
                      className="w-12 h-12 rounded-2xl flex items-center justify-center"
                      style={{
                        background: 'linear-gradient(145deg, rgb(var(--brand)) 0%, rgb(var(--brand-hover)) 100%)',
                        color: 'rgb(var(--brand-fg))',
                        boxShadow: '0 12px 26px -12px rgb(var(--brand) / 0.95)',
                      }}
                    >
                      <Shield size={23} />
                    </div>
                    <span
                      aria-hidden
                      className="absolute -bottom-1 -right-1 w-[15px] h-[15px] rounded-full"
                      style={{ background: 'rgb(var(--ok))', border: '2px solid rgb(var(--bg-surface))' }}
                    />
                  </div>
                  <div>
                    <h1 className="text-[17px] font-semibold tracking-tight" style={{ color: 'rgb(var(--fg-primary))' }}>
                      Aldux Proxy
                    </h1>
                    <p className="text-xs mt-0.5" style={{ color: 'rgb(var(--fg-secondary))' }}>
                      安全代理客户端
                    </p>
                  </div>
                </div>

                <p className="mt-8 text-[13.5px] leading-relaxed" style={{ color: 'rgb(var(--fg-secondary))' }}>
                  加密隧道传输、多节点智能调度，一键接管系统代理，
                  让所有应用的流量都走安全通道。
                </p>

                <ul className="mt-8 space-y-2.5">
                  {[
                    { Icon: ShieldCheck, title: 'TLS 1.3 加密', desc: 'X25519 密钥交换，流量全程加密' },
                    { Icon: Zap, title: '多路复用', desc: '单连接承载多流，延迟更低' },
                    { Icon: Globe2, title: '系统代理接管', desc: '连接后自动配置，无需手动设置' },
                  ].map(({ Icon, title, desc }) => (
                    <li
                      key={title}
                      className="flex items-start gap-3 rounded-xl px-3 py-2.5"
                      style={{
                        background: 'rgb(var(--bg-surface) / 0.55)',
                        border: '1px solid rgb(var(--border-subtle) / 0.7)',
                      }}
                    >
                      <div
                        className="mt-0.5 w-8 h-8 rounded-lg flex items-center justify-center shrink-0"
                        style={{ background: 'rgb(var(--brand) / 0.14)', color: 'rgb(var(--brand))' }}
                      >
                        <Icon size={15} />
                      </div>
                      <div>
                        <p className="text-[13px] font-medium" style={{ color: 'rgb(var(--fg-primary))' }}>
                          {title}
                        </p>
                        <p className="text-[11.5px] mt-0.5" style={{ color: 'rgb(var(--fg-secondary))' }}>
                          {desc}
                        </p>
                      </div>
                    </li>
                  ))}
                </ul>
              </div>

              <div className="relative mt-9 flex items-center justify-between gap-3">
                <p className="text-xs" style={{ color: 'rgb(var(--fg-tertiary))' }}>
                  © 2024 Aldux Proxy · v{appVersion}
                </p>
                <span className="chip chip-ok !text-[11px] !px-2.5 !py-1">
                  <ShieldCheck size={12} />
                  本地加密存储
                </span>
              </div>
            </aside>

            {/* ── 右：登录表单 ── */}
            <section className="p-8 sm:p-10 bg-surface">
              <div className="md:hidden flex items-center gap-3 mb-7">
                <div
                  className="w-10 h-10 rounded-xl flex items-center justify-center"
                  style={{
                    background: 'linear-gradient(145deg, rgb(var(--brand)) 0%, rgb(var(--brand-hover)) 100%)',
                    color: 'rgb(var(--brand-fg))',
                    boxShadow: '0 10px 22px -12px rgb(var(--brand) / 0.95)',
                  }}
                >
                  <Shield size={20} />
                </div>
                <div>
                  <h1 className="text-base font-semibold text-fg-primary tracking-tight">Aldux Proxy</h1>
                  <p className="text-xs text-fg-secondary">安全代理客户端</p>
                </div>
              </div>

              <div className="flex items-start justify-between gap-4">
                <div>
                  <h2 className="text-[22px] font-semibold text-fg-primary tracking-tight">欢迎回来</h2>
                  <p className="text-[13px] text-fg-secondary mt-1.5">请登录以继续使用代理服务</p>
                </div>
                <button
                  type="button"
                  onClick={cycleTheme}
                  className="chip-btn"
                  title={`主题：${THEME_LABEL[config.themeMode as ThemeMode]}（点击切换）`}
                >
                  <ThemeIcon size={14} />
                  {THEME_LABEL[config.themeMode as ThemeMode]}
                </button>
              </div>

              <form onSubmit={handleLogin} className="mt-7 space-y-4">
                <div>
                  <label className="label">用户名</label>
                  <div className="relative">
                    <User size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-fg-tertiary pointer-events-none" />
                    <input
                      type="text"
                      value={username}
                      onChange={handleUsernameChange}
                      placeholder="请输入用户名"
                      autoComplete="username"
                      className="input !pl-10"
                    />
                  </div>
                </div>

                <div>
                  <label className="label">密码</label>
                  <div className="relative">
                    <Lock size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-fg-tertiary pointer-events-none" />
                    <input
                      type={showPassword ? 'text' : 'password'}
                      value={password}
                      onChange={handlePasswordChange}
                      placeholder="请输入密码"
                      autoComplete="current-password"
                      className="input !pl-10 !pr-10"
                    />
                    <button
                      type="button"
                      onClick={() => setShowPassword(!showPassword)}
                      className="absolute right-2 top-1/2 -translate-y-1/2 p-1.5 rounded-md text-fg-tertiary hover:text-fg-primary hover:bg-hover transition-colors"
                      title={showPassword ? '隐藏密码' : '显示密码'}
                    >
                      {showPassword ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  </div>
                </div>

                <div>
                  <label className="label">
                    TOTP 验证码 <span className="text-fg-tertiary font-normal">（如已启用双因素认证）</span>
                  </label>
                  <div className="relative">
                    <Shield size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-fg-tertiary pointer-events-none" />
                    <input
                      type="text"
                      value={totpCode}
                      onChange={handleTotpChange}
                      placeholder="6 位数字，可留空"
                      maxLength={6}
                      className="input !pl-10 font-mono tracking-[0.3em] text-center"
                    />
                  </div>
                </div>

                {/* 滑块验证状态行 —— 验证码本体在弹层里，不再撑高卡片 */}
                <div className="card-inset p-3 flex items-center justify-between gap-3">
                  <div className="flex items-center gap-2.5 min-w-0">
                    <div
                      className="w-8 h-8 rounded-lg flex items-center justify-center shrink-0"
                      style={{
                        background: isCaptchaVerified ? 'rgb(var(--ok) / 0.14)' : 'rgb(var(--warn) / 0.14)',
                        color: isCaptchaVerified ? 'rgb(var(--ok))' : 'rgb(var(--warn))',
                      }}
                    >
                      {isCaptchaVerified ? <Check size={16} /> : <Shield size={16} />}
                    </div>
                    <div className="min-w-0">
                      <p className="text-[13px] font-medium text-fg-primary">
                        {isCaptchaVerified ? '安全验证已通过' : '需要完成安全验证'}
                      </p>
                      <p className="text-xs text-fg-tertiary truncate">
                        {isCaptchaVerified ? '可以点击登录了' : '拖动滑块完成拼图验证'}
                      </p>
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={openCaptcha}
                    className={`btn ${isCaptchaVerified ? 'btn-ghost' : 'btn-soft'} !px-3 !py-1.5 text-xs shrink-0`}
                  >
                    {isCaptchaVerified ? '重新验证' : '开始验证'}
                  </button>
                </div>

                <div>
                  <label className="label">
                    服务器地址 <span className="text-fg-tertiary font-normal">（Manager API，证书/服务器变更后在此手动更新）</span>
                  </label>
                  <div className="relative">
                    <Server size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-fg-tertiary pointer-events-none" />
                    <input
                      type="text"
                      value={nodeApiUrl}
                      onChange={(e) => {
                        setNodeApiUrl(e.target.value);
                        if (error) setError('');
                      }}
                      onBlur={() => setNodeApiUrl(normalizeServerUrl(nodeApiUrl))}
                      placeholder="https://your-server.example.com:8443"
                      className="input !pl-10 font-mono text-xs"
                      spellCheck={false}
                    />
                  </div>
                  <p className="text-[11px] text-fg-tertiary mt-1">
                    登录与代理连接都会使用该地址；不填协议时默认补全 https://
                  </p>
                </div>

                <div className="flex items-center gap-5 pt-1">
                  <label className="flex items-center gap-2 cursor-pointer select-none">
                    <input
                      type="checkbox"
                      checked={rememberPassword}
                      onChange={(e) => setRememberPassword(e.target.checked)}
                      className="w-4 h-4 rounded"
                      style={{ accentColor: 'rgb(var(--brand))' }}
                    />
                    <span className="text-[13px] text-fg-secondary">记住密码</span>
                  </label>
                  <label className="flex items-center gap-2 cursor-pointer select-none">
                    <input
                      type="checkbox"
                      checked={autoLogin}
                      onChange={(e) => setAutoLogin(e.target.checked)}
                      className="w-4 h-4 rounded"
                      style={{ accentColor: 'rgb(var(--brand))' }}
                    />
                    <span className="text-[13px] text-fg-secondary">自动登录</span>
                  </label>
                </div>

                {error && (
                  <div
                    className="flex items-start gap-2 p-3 rounded-lg text-[13px]"
                    style={{
                      background: 'rgb(var(--danger) / 0.1)',
                      border: '1px solid rgb(var(--danger) / 0.3)',
                      color: 'rgb(var(--danger))',
                    }}
                  >
                    <AlertCircle size={15} className="mt-0.5 shrink-0" />
                    <span className="leading-relaxed">{error}</span>
                  </div>
                )}

                <button
                  type="submit"
                  disabled={loading}
                  className="btn w-full !py-3 text-[15px] font-semibold tracking-[0.02em] mt-1"
                  style={{
                    background: 'linear-gradient(135deg, rgb(var(--brand)) 0%, rgb(var(--brand-hover)) 100%)',
                    color: 'rgb(var(--brand-fg))',
                    boxShadow: '0 14px 30px -16px rgb(var(--brand) / 0.9)',
                  }}
                >
                  {loading ? (
                    <>
                      <span
                        className="w-4 h-4 rounded-full animate-spin"
                        style={{
                          border: '2px solid rgb(var(--brand-fg) / 0.35)',
                          borderTopColor: 'rgb(var(--brand-fg))',
                        }}
                      />
                      登录中...
                    </>
                  ) : (
                    '登 录'
                  )}
                </button>

                <button
                  type="button"
                  onClick={() => setShowDiagnose(true)}
                  className="btn btn-quiet w-full text-[13px]"
                  style={{ color: 'rgb(var(--fg-secondary))' }}
                >
                  <Activity size={15} />
                  网络环境检查
                </button>
              </form>
            </section>
          </div>

          <p className="text-center text-xs text-fg-tertiary mt-5 md:hidden">
            © 2024 Aldux Proxy · v{appVersion}
          </p>
        </div>
      </div>

      {/* ── 滑块验证弹层 ── */}
      {showCaptcha && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center p-4 overlay-in"
          style={{ background: 'rgb(var(--shadow) / 0.55)' }}
          onClick={() => setShowCaptcha(false)}
        >
          <div
            className="card-raised modal-in w-full max-w-[400px] p-5"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between mb-4">
              <div className="flex items-center gap-2.5">
                <div
                  className="w-9 h-9 rounded-lg flex items-center justify-center"
                  style={{ background: 'rgb(var(--brand) / 0.14)', color: 'rgb(var(--brand))' }}
                >
                  <Shield size={17} />
                </div>
                <div>
                  <h3 className="text-sm font-semibold text-fg-primary">安全验证</h3>
                  <p className="text-xs text-fg-tertiary">拖动滑块，使拼图对齐缺口</p>
                </div>
              </div>
              <div className="flex items-center gap-1">
                <button
                  type="button"
                  onClick={loadCaptcha}
                  disabled={captchaLoading}
                  className="icon-btn !w-8 !h-8"
                  title="刷新验证码"
                >
                  <RefreshCw size={15} className={captchaLoading ? 'animate-spin' : ''} />
                </button>
                <button
                  type="button"
                  onClick={() => setShowCaptcha(false)}
                  className="icon-btn !w-8 !h-8"
                  title="关闭"
                >
                  <X size={16} />
                </button>
              </div>
            </div>

            <div className="flex flex-col items-center gap-3">
              {/* 背景图：固定 320x160 与后端生成尺寸一致，保证像素对齐 */}
              <div
                className="rounded-xl overflow-hidden relative"
                style={{
                  width: 320,
                  height: 160,
                  background: 'rgb(var(--bg-inset))',
                  border: '1px solid rgb(var(--border-default))',
                }}
              >
                {captchaLoading ? (
                  <div className="w-full h-full flex items-center justify-center">
                    <span className="w-5 h-5 border-2 border-line border-t-brand rounded-full animate-spin" />
                  </div>
                ) : captchaError ? (
                  <div
                    className="w-full h-full flex flex-col items-center justify-center gap-2 text-center px-3"
                    style={{ color: 'rgb(var(--danger))' }}
                  >
                    <AlertCircle size={20} />
                    <p className="text-xs leading-relaxed">{captchaError}</p>
                    <p className="text-[11px] text-fg-tertiary mt-1">点击右上角 🔄 按钮重试</p>
                  </div>
                ) : captcha?.background_image ? (
                  <img
                    src={captcha.background_image}
                    alt="验证码背景"
                    width={320}
                    height={160}
                    style={{ width: 320, height: 160, objectFit: 'none', display: 'block' }}
                    draggable={false}
                  />
                ) : (
                  <div className="w-full h-full flex items-center justify-center text-fg-tertiary text-xs">
                    验证码加载失败，请点击刷新
                  </div>
                )}

                {!captchaLoading && captcha?.slider_image && captcha?.slider_y !== undefined && (
                  <img
                    src={captcha.slider_image}
                    alt="拼图块"
                    className="absolute pointer-events-none"
                    width={captcha.slider_width || 50}
                    height={captcha.slider_height || 50}
                    style={{
                      left: `${sliderX - 5}px`,
                      top: `${captcha.slider_y}px`,
                      width: `${captcha.slider_width || 50}px`,
                      height: `${captcha.slider_height || 50}px`,
                      objectFit: 'none',
                    }}
                    draggable={false}
                  />
                )}
              </div>

              {/* 滑轨：固定 320px 与背景图一致 */}
              <div
                ref={sliderContainerRef}
                className="relative rounded-xl overflow-hidden select-none"
                style={{
                  width: 320,
                  height: 40,
                  background: 'rgb(var(--bg-inset))',
                  border: '1px solid rgb(var(--border-default))',
                }}
              >
                <div
                  className="absolute left-0 top-0 h-full transition-[width] duration-75"
                  style={{
                    width: `${sliderX}px`,
                    background: 'rgb(var(--brand) / 0.22)',
                  }}
                />

                <div className="absolute inset-0 flex items-center justify-center text-xs text-fg-tertiary pointer-events-none">
                  {isCaptchaVerified ? (
                    <span className="flex items-center gap-1.5" style={{ color: 'rgb(var(--ok))' }}>
                      <Check size={14} /> 验证成功
                    </span>
                  ) : isDragging ? (
                    '松开完成验证'
                  ) : (
                    '按住滑块向右拖动'
                  )}
                </div>

                <div
                  ref={sliderRef}
                  onMouseDown={handleSliderMouseDown}
                  onTouchStart={handleSliderTouchStart}
                  className="absolute top-0 left-0 h-full w-10 flex items-center justify-center rounded-xl cursor-grab active:cursor-grabbing touch-none"
                  style={{
                    transform: `translateX(${sliderX}px)`,
                    background: isCaptchaVerified ? 'rgb(var(--ok))' : 'rgb(var(--brand))',
                    color: 'rgb(var(--brand-fg))',
                    boxShadow: '0 2px 8px rgb(var(--shadow) / 0.25)',
                    transition: isDragging ? 'none' : 'transform 120ms ease',
                  }}
                >
                  {isCaptchaVerified ? (
                    <Check size={17} />
                  ) : (
                    <svg className="w-5 h-5" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                      <path strokeLinecap="round" strokeLinejoin="round" strokeWidth={2} d="M17 8l4 4m0 0l-4 4m4-4H3" />
                    </svg>
                  )}
                </div>
              </div>

              <p className="text-xs text-fg-tertiary h-4">
                {isCaptchaVerified ? '验证通过，正在返回登录…' : captchaReady ? '验证失败可点击右上角刷新' : ''}
              </p>
            </div>
          </div>
        </div>
      )}

      <NetworkDiagnoseModal
        open={showDiagnose}
        onClose={() => setShowDiagnose(false)}
        request={{
          managerApiUrl: config.managerApiUrl,
          nodeApiUrl: nodeApiUrl || config.nodeApiUrl,
          localProxyPort: config.proxyType === 'http' ? config.httpPort : config.socksPort,
        }}
      />
    </div>
  );
}
