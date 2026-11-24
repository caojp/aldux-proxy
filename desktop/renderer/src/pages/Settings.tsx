import { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  Settings as SettingsIcon,
  Shield,
  Network,
  Bell,
  Lock,
  Eye,
  EyeOff,
  Check,
  AlertCircle,
  Globe,
  Monitor,
  Sun,
  Moon,
  Palette,
  RefreshCw,
  Power,
  Download,
  Rocket,
  Router,
} from 'lucide-react';
import { useAppStore } from '../store';
import { changePassword, getUserPreferences, updateUserPreferences } from '../utils/api';
import type { TunRuntimeStatus } from '../types';

type ThemeMode = 'system' | 'light' | 'dark';

const THEME_OPTIONS: { value: ThemeMode; label: string; Icon: typeof Monitor }[] = [
  { value: 'system', label: '跟随系统', Icon: Monitor },
  { value: 'light', label: '亮色', Icon: Sun },
  { value: 'dark', label: '深色', Icon: Moon },
];

const REFRESH_OPTIONS = [
  { value: 0, label: '不自动刷新' },
  { value: 10, label: '每 10 秒' },
  { value: 20, label: '每 20 秒' },
  { value: 30, label: '每 30 秒' },
  { value: 60, label: '每 60 秒' },
];

function SectionCard({
  icon,
  title,
  desc,
  children,
}: {
  icon: React.ReactNode;
  title: string;
  desc?: string;
  children: React.ReactNode;
}) {
  return (
    <div className="card p-6">
      <div className="flex items-center gap-3 mb-1">
        <div
          className="w-9 h-9 rounded-lg flex items-center justify-center shrink-0"
          style={{ background: 'rgb(var(--brand) / 0.12)', color: 'rgb(var(--brand))' }}
        >
          {icon}
        </div>
        <div>
          <h2 className="text-[15px] font-semibold text-fg-primary">{title}</h2>
          {desc && <p className="text-xs text-fg-tertiary">{desc}</p>}
        </div>
      </div>
      <div className="mt-5 space-y-4">{children}</div>
    </div>
  );
}

function SwitchRow({
  title,
  desc,
  checked,
  onChange,
  disabled,
}: {
  title: string;
  desc?: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
}) {
  return (
    <label className={`flex items-center justify-between gap-4 ${disabled ? 'opacity-60' : 'cursor-pointer'}`}>
      <span className="min-w-0">
        <span className="block text-sm text-fg-primary">{title}</span>
        {desc && <span className="block text-xs text-fg-tertiary mt-0.5">{desc}</span>}
      </span>
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        onChange={(e) => onChange(e.target.checked)}
        className="w-[18px] h-[18px] shrink-0 rounded"
        style={{ accentColor: 'rgb(var(--brand))' }}
      />
    </label>
  );
}

export default function Settings() {
  const navigate = useNavigate();
  const { config, updateConfig, addLog, token, connection } = useAppStore();

  const [socksPort, setSocksPort] = useState(config.socksPort);
  const [httpPort, setHttpPort] = useState(config.httpPort);
  const [backendPort, setBackendPort] = useState(config.backendPort);
  const [backendPortStatus, setBackendPortStatus] = useState<{ type: 'idle' | 'success' | 'warning' | 'error'; message: string }>({
    type: 'idle',
    message: '',
  });
  const [proxyType, setProxyType] = useState<'http' | 'socks5'>(config.proxyType);
  const [autoConnect, setAutoConnect] = useState(config.autoConnect);
  const [closeToTray, setCloseToTray] = useState(config.closeToTray);
  const [autoReconnectOnWake, setAutoReconnectOnWake] = useState(config.autoReconnectOnWake);
  // P1 改造：窗口置顶（即时生效，重启恢复默认）/ 开机自启（OS 持久化）
  const [alwaysOnTop, setAlwaysOnTopFlag] = useState(false);
  const [autoLaunch, setAutoLaunchFlag] = useState(false);
  const [appBehaviorNotice, setAppBehaviorNotice] = useState<{ type: 'success' | 'error'; message: string } | null>(null);
  // 软件更新（P2 改造）：状态机展示 + 静默自动下载开关
  const [updateStatus, setUpdateStatus] = useState<
    'idle' | 'checking' | 'available' | 'none' | 'downloading' | 'downloaded' | 'error'
  >('idle');
  const [updateVersion, setUpdateVersion] = useState('');
  const [updateProgress, setUpdateProgress] = useState(0);
  const [updateMessage, setUpdateMessage] = useState('');
  const [updateNotice, setUpdateNotice] = useState<{ type: 'success' | 'error' | 'info'; message: string } | null>(null);
  const [autoDownloadUpdate, setAutoDownloadUpdate] = useState(false);
  const [managerApiUrl, setManagerApiUrl] = useState(config.managerApiUrl);
  const [themeMode, setThemeMode] = useState<ThemeMode>(config.themeMode);
  const [refreshInterval, setRefreshInterval] = useState(config.refreshInterval);
  const [notifyOnConnect, setNotifyOnConnect] = useState(config.notifyOnConnect);
  const [notifyOnDisconnect, setNotifyOnDisconnect] = useState(config.notifyOnDisconnect);
  const [notifyOnTraffic, setNotifyOnTraffic] = useState(config.notifyOnTraffic);

  const [systemProxySupported, setSystemProxySupported] = useState(true);
  const [systemProxyEnabled, setSystemProxyEnabled] = useState(false);
  const [systemProxyLoading, setSystemProxyLoading] = useState(false);

  const [tunStatus, setTunStatus] = useState<TunRuntimeStatus>({
    supported: false,
    platform: '',
    enabled: false,
    starting: false,
    interfaceName: '',
    error: '',
  });
  const [tunLoading, setTunLoading] = useState(false);
  const [tunNotice, setTunNotice] = useState<{ type: 'success' | 'error' | 'info'; message: string } | null>(null);

  const [rememberPassword, setRememberPassword] = useState(config.rememberPassword);
  const [autoLogin, setAutoLogin] = useState(config.autoLogin);
  const [preferencesLoading, setPreferencesLoading] = useState(false);

  const [oldPassword, setOldPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showOldPassword, setShowOldPassword] = useState(false);
  const [showNewPassword, setShowNewPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [passwordLoading, setPasswordLoading] = useState(false);
  const [passwordError, setPasswordError] = useState('');
  const [passwordSuccess, setPasswordSuccess] = useState('');

  useEffect(() => {
    const checkSystemProxy = async () => {
      if (window.electronAPI?.getSystemProxyStatus) {
        const status = await window.electronAPI.getSystemProxyStatus();
        setSystemProxySupported(status.supported);
        setSystemProxyEnabled(status.enabled);
      } else {
        setSystemProxySupported(false);
      }
    };
    checkSystemProxy();

    const loadPreferences = async () => {
      if (token && config.nodeApiUrl) {
        const result = await getUserPreferences(config.nodeApiUrl);
        if (result.success && result.data) {
          setRememberPassword(result.data.remember_password);
          setAutoLogin(result.data.auto_login);
          setAutoConnect(result.data.auto_connect);
        }
      }
    };
    loadPreferences();

    const checkAutoLaunch = async () => {
      if (window.electronAPI?.getAutoLaunch) {
        const r = await window.electronAPI.getAutoLaunch();
        if (r?.success) setAutoLaunchFlag(r.enabled);
      }
    };
    checkAutoLaunch();

    // 订阅更新事件（P2 改造）
    if (window.electronAPI?.onUpdaterEvent) {
      const off = window.electronAPI.onUpdaterEvent((payload: any) => {
        switch (payload?.event) {
          case 'checking':
            setUpdateStatus('checking');
            setUpdateMessage('');
            break;
          case 'update-available':
            setUpdateStatus('available');
            setUpdateVersion(payload.version || '');
            setUpdateNotice({ type: 'info', message: `发现新版本 ${payload.version || ''}` });
            break;
          case 'update-not-available':
            setUpdateStatus('none');
            setUpdateNotice({ type: 'info', message: '已是最新版本' });
            break;
          case 'downloading':
            setUpdateStatus('downloading');
            break;
          case 'download-progress':
            setUpdateProgress(payload.percent ?? 0);
            break;
          case 'downloaded':
            setUpdateStatus('downloaded');
            setUpdateNotice({ type: 'success', message: `更新 ${payload.version || ''} 已下载完成，可重启安装` });
            break;
          case 'error':
            setUpdateStatus('error');
            setUpdateMessage(payload.message || '更新出错');
            setUpdateNotice({ type: 'error', message: payload.message || '更新出错' });
            break;
        }
      });
      return off;
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // TUN 运行时状态（用于展示接口名与错误，避免开关与真实状态不一致）
  useEffect(() => {
    const loadTunStatus = async () => {
      if (!window.electronAPI?.getTunStatus) return;
      const st = await window.electronAPI.getTunStatus();
      if (st) setTunStatus(st);
    };
    loadTunStatus();
  }, []);

  // P1 改造：窗口置顶 / 开机自启 即时生效
  const handleToggleAlwaysOnTop = async (v: boolean) => {
    if (!window.electronAPI?.setAlwaysOnTop) {
      setAppBehaviorNotice({ type: 'error', message: '当前环境不支持窗口置顶' });
      return;
    }
    const r = await window.electronAPI.setAlwaysOnTop(v);
    if (r?.success) {
      setAlwaysOnTopFlag(v);
      setAppBehaviorNotice({ type: 'success', message: v ? '已开启窗口置顶' : '已关闭窗口置顶' });
      useAppStore.getState().addLog('info', `窗口置顶：${v ? '开启' : '关闭'}`);
    } else {
      setAppBehaviorNotice({ type: 'error', message: r?.message || '设置窗口置顶失败' });
    }
  };

  const handleToggleAutoLaunch = async (v: boolean) => {
    if (!window.electronAPI?.setAutoLaunch) {
      setAppBehaviorNotice({ type: 'error', message: '当前环境不支持开机自启' });
      return;
    }
    const r = await window.electronAPI.setAutoLaunch(v);
    if (r?.success) {
      setAutoLaunchFlag(v);
      setAppBehaviorNotice({ type: 'success', message: v ? '已开启开机自启' : '已关闭开机自启' });
      useAppStore.getState().addLog('info', `开机自启：${v ? '开启' : '关闭'}`);
    } else {
      setAppBehaviorNotice({ type: 'error', message: r?.message || '设置开机自启失败' });
    }
  };

  // ---- 软件更新（P2 改造）----
  const handleCheckUpdate = async () => {
    if (!window.electronAPI?.checkUpdate) {
      setUpdateNotice({ type: 'error', message: '当前环境不支持更新检查' });
      return;
    }
    setUpdateStatus('checking');
    setUpdateNotice(null);
    useAppStore.getState().addLog('info', '开始检查更新');
    await window.electronAPI.checkUpdate();
  };

  const handleDownloadUpdate = async () => {
    if (!window.electronAPI?.downloadUpdate) return;
    setUpdateStatus('downloading');
    setUpdateProgress(0);
    setUpdateNotice({ type: 'info', message: '正在下载更新…' });
    useAppStore.getState().addLog('info', '开始下载更新');
    await window.electronAPI.downloadUpdate();
  };

  const handleInstallUpdate = async () => {
    if (!window.electronAPI?.installUpdate) return;
    useAppStore.getState().addLog('info', '退出并安装更新');
    await window.electronAPI.installUpdate();
  };

  const handleToggleAutoDownloadUpdate = async (v: boolean) => {
    if (!window.electronAPI?.setAutoDownloadUpdate) {
      setUpdateNotice({ type: 'error', message: '当前环境不支持静默自动下载' });
      return;
    }
    const r = await window.electronAPI.setAutoDownloadUpdate(v);
    if (r?.success) {
      setAutoDownloadUpdate(v);
      setUpdateNotice({ type: 'success', message: v ? '已开启：发现新版本将自动下载' : '已关闭自动下载' });
      useAppStore.getState().addLog('info', `自动下载更新：${v ? '开启' : '关闭'}`);
    } else {
      setUpdateNotice({ type: 'error', message: r?.message || '设置失败' });
    }
  };

  const handleSaveNetwork = async () => {
    setPreferencesLoading(true);

    if (!Number.isInteger(backendPort) || backendPort < 1024 || backendPort > 65535) {
      setBackendPortStatus({ type: 'error', message: '端口必须在 1024-65535 范围内' });
      setPreferencesLoading(false);
      return;
    }
    if (backendPort === socksPort || backendPort === httpPort) {
      setBackendPortStatus({ type: 'error', message: '后端端口不能与 SOCKS5/HTTP 端口相同' });
      setPreferencesLoading(false);
      return;
    }

    updateConfig({
      socksPort,
      httpPort,
      proxyType,
      autoConnect,
      managerApiUrl,
      rememberPassword,
      autoLogin,
      closeToTray,
      backendPort,
      themeMode,
      refreshInterval,
      autoReconnectOnWake,
      notifyOnConnect,
      notifyOnDisconnect,
      notifyOnTraffic,
    });

    if (window.electronAPI?.setBackendPort) {
      try {
        const result = await window.electronAPI.setBackendPort(backendPort);
        if (!result.success) {
          setBackendPortStatus({ type: 'error', message: result.message });
          setPreferencesLoading(false);
          return;
        }
        if (result.needsRestart) {
          setBackendPortStatus({ type: 'warning', message: `${result.message} 请重启应用使新端口生效。` });
          addLog('warn', `后端 API 端口已更新为 ${backendPort}，重启后生效`);
        } else {
          setBackendPortStatus({ type: 'success', message: result.message || '后端端口已生效' });
        }
      } catch (e) {
        setBackendPortStatus({ type: 'error', message: '同步端口失败: ' + String(e) });
      }
    }

    if (token && config.nodeApiUrl) {
      const result = await updateUserPreferences(config.nodeApiUrl, {
        remember_password: rememberPassword,
        auto_login: autoLogin,
        auto_connect: autoConnect,
        preferred_node: config.selectedServer || '',
      });

      if (result.success) {
        addLog('info', '设置已保存并同步到服务器');
      } else {
        addLog('error', '同步设置到服务器失败: ' + (result.message || '未知错误'));
      }
    } else {
      addLog('info', '设置已保存');
    }

    setPreferencesLoading(false);
  };

  const handleToggleSystemProxy = async (enabled: boolean) => {
    if (!window.electronAPI?.setSystemProxy) return;
    if (enabled && tunStatus.enabled) {
      setSystemProxyEnabled(false);
      addLog('warn', 'TUN 模式已启用，系统代理与 TUN 互斥，请先关闭 TUN');
      return;
    }
    try {
      setSystemProxyLoading(true);
      const port: number = proxyType === 'http' ? httpPort : socksPort;
      const success = await window.electronAPI.setSystemProxy(enabled, port, proxyType);
      if (success) {
        setSystemProxyEnabled(enabled);
        addLog('info', `系统代理已${enabled ? '启用' : '禁用'}`);
      } else {
        addLog('error', '设置系统代理失败');
      }
    } catch {
      addLog('error', '设置系统代理失败');
    } finally {
      setSystemProxyLoading(false);
    }
  };

  // TUN 开关：未连接时只保存偏好；已连接时立即启停（启用需管理员授权）
  const handleToggleTun = async (enabled: boolean) => {
    updateConfig({ tunMode: enabled });
    setTunNotice(null);

    if (!window.electronAPI?.setTunMode) {
      setTunNotice({ type: 'error', message: '当前环境不支持 TUN 模式' });
      return;
    }
    if (!connection.connected) {
      setTunNotice({
        type: 'info',
        message: enabled ? '已开启：下次连接成功后自动启用 TUN 模式' : '已关闭 TUN 模式',
      });
      return;
    }

    const port: number = proxyType === 'http' ? httpPort : socksPort;
    setTunLoading(true);
    setTunNotice({ type: 'info', message: enabled ? '正在请求管理员权限并启动 TUN…' : '正在停用 TUN…' });
    try {
      if (enabled) {
        // TUN 与系统代理互斥：启用前先关掉系统代理
        try {
          await window.electronAPI.setSystemProxy?.(false, port, proxyType);
          setSystemProxyEnabled(false);
        } catch {
          /* 清理失败不阻断，主进程启用 TUN 时还会再清理一次 */
        }
      }

      const st = await window.electronAPI.setTunMode(enabled);
      if (st) setTunStatus(st);

      if (enabled && st?.enabled) {
        const detail = st.interfaceName ? `（${st.interfaceName}）` : '';
        setTunNotice({ type: 'success', message: `TUN 模式已启用${detail}` });
        addLog('info', `TUN 模式已启用${detail}`);
      } else if (enabled) {
        const msg = st?.error || '启用失败（可能取消了管理员授权）';
        setTunNotice({ type: 'error', message: msg });
        addLog('error', `TUN 启用失败: ${msg}`);
        // 未能启用 TUN 时恢复系统代理，避免完全断网
        try {
          const ok = await window.electronAPI.setSystemProxy?.(true, port, proxyType);
          if (ok) setSystemProxyEnabled(true);
        } catch {
          /* 忽略 */
        }
      } else if (st?.error) {
        setTunNotice({ type: 'error', message: st.error });
        addLog('error', `TUN 停用失败: ${st.error}`);
      } else {
        setTunNotice({ type: 'success', message: 'TUN 模式已停用' });
        addLog('info', 'TUN 模式已停用');
        // 停用后仍保持连接 → 恢复系统代理
        try {
          const ok = await window.electronAPI.setSystemProxy?.(true, port, proxyType);
          if (ok) setSystemProxyEnabled(true);
        } catch {
          /* 忽略 */
        }
      }
    } catch (e: any) {
      setTunNotice({ type: 'error', message: String(e?.message || e) });
    } finally {
      setTunLoading(false);
    }
  };

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!oldPassword || !newPassword || !confirmPassword) {
      setPasswordError('请填写所有密码字段');
      return;
    }
    if (newPassword !== confirmPassword) {
      setPasswordError('两次输入的新密码不一致');
      return;
    }
    if (newPassword.length < 6) {
      setPasswordError('新密码长度至少为6位');
      return;
    }

    setPasswordLoading(true);
    setPasswordError('');
    setPasswordSuccess('');

    try {
      const result = await changePassword(oldPassword, newPassword, managerApiUrl);
      if (result.success) {
        setPasswordSuccess('密码修改成功');
        setOldPassword('');
        setNewPassword('');
        setConfirmPassword('');
        addLog('info', '用户密码修改成功');
      } else {
        setPasswordError(result.message || '密码修改失败');
      }
    } catch (err: any) {
      setPasswordError(err.message || '密码修改失败');
    } finally {
      setPasswordLoading(false);
    }
  };

  const passwordFields: {
    label: string;
    value: string;
    setValue: (v: string) => void;
    show: boolean;
    toggle: () => void;
    placeholder: string;
  }[] = [
    { label: '当前密码', value: oldPassword, setValue: setOldPassword, show: showOldPassword, toggle: () => setShowOldPassword(!showOldPassword), placeholder: '请输入当前密码' },
    { label: '新密码', value: newPassword, setValue: setNewPassword, show: showNewPassword, toggle: () => setShowNewPassword(!showNewPassword), placeholder: '请输入新密码（至少6位）' },
    { label: '确认新密码', value: confirmPassword, setValue: setConfirmPassword, show: showConfirmPassword, toggle: () => setShowConfirmPassword(!showConfirmPassword), placeholder: '请再次输入新密码' },
  ];

  return (
    <div className="h-screen flex flex-col app-bg">
      <header className="app-header shrink-0 border-b border-line-subtle px-6 py-3">
        <div className="flex items-center gap-3">
          <button onClick={() => navigate('/dashboard')} className="icon-btn" title="返回">
            <ArrowLeft size={19} />
          </button>
          <div
            className="w-10 h-10 rounded-xl flex items-center justify-center"
            style={{ background: 'rgb(var(--brand))', color: 'rgb(var(--brand-fg))' }}
          >
            <SettingsIcon size={19} />
          </div>
          <div>
            <h1 className="text-base font-semibold text-fg-primary leading-tight">设置</h1>
            <p className="text-xs text-fg-tertiary">配置客户端参数</p>
          </div>
        </div>
      </header>

      <div className="flex-1 overflow-y-auto p-6">
        <div className="max-w-2xl mx-auto space-y-5">
          {/* 外观 */}
          <SectionCard icon={<Palette size={17} />} title="外观" desc="界面主题与数据刷新频率">
            <div>
              <label className="label">主题模式</label>
              <div className="grid grid-cols-3 gap-2">
                {THEME_OPTIONS.map(({ value, label, Icon }) => {
                  const active = themeMode === value;
                  return (
                    <button
                      key={value}
                      type="button"
                      onClick={() => setThemeMode(value)}
                      className="flex flex-col items-center gap-2 py-3 rounded-xl border transition-colors"
                      style={{
                        background: active ? 'rgb(var(--brand-soft))' : 'rgb(var(--bg-inset))',
                        borderColor: active ? 'rgb(var(--brand) / 0.5)' : 'rgb(var(--border-subtle))',
                        color: active ? 'rgb(var(--brand))' : 'rgb(var(--fg-secondary))',
                      }}
                    >
                      <Icon size={18} />
                      <span className="text-xs font-medium">{label}</span>
                    </button>
                  );
                })}
              </div>
              <p className="text-xs text-fg-tertiary mt-2">选择「跟随系统」时，界面会随系统亮/暗模式自动切换。</p>
            </div>

            <div>
              <label className="label flex items-center gap-1.5">
                <RefreshCw size={13} />
                数据自动刷新
              </label>
              <select
                value={refreshInterval}
                onChange={(e) => setRefreshInterval(Number(e.target.value))}
                className="input"
              >
                {REFRESH_OPTIONS.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
              <p className="text-xs text-fg-tertiary mt-2">
                定时刷新流量用量、到期时间与节点在线状态；窗口最小化时自动暂停。
              </p>
            </div>
          </SectionCard>

          {/* 网络设置 */}
          <SectionCard icon={<Network size={17} />} title="网络设置" desc="代理类型、端口与服务器地址">
            <div>
              <label className="label">代理类型</label>
              <select
                value={proxyType}
                onChange={(e) => setProxyType(e.target.value as 'http' | 'socks5')}
                className="input"
              >
                <option value="http">HTTP</option>
                <option value="socks5">SOCKS5</option>
              </select>
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="label">SOCKS5 端口</label>
                <input
                  type="number"
                  value={socksPort}
                  onChange={(e) => setSocksPort(parseInt(e.target.value) || 7891)}
                  min={1024}
                  max={65535}
                  className="input"
                />
              </div>
              <div>
                <label className="label">HTTP 端口</label>
                <input
                  type="number"
                  value={httpPort}
                  onChange={(e) => setHttpPort(parseInt(e.target.value) || 7890)}
                  min={1024}
                  max={65535}
                  className="input"
                />
              </div>
            </div>

            <div>
              <label className="label">
                后端 API 端口
                <span className="ml-2 text-xs text-fg-tertiary font-normal">（客户端内部通信，修改后需重启应用）</span>
              </label>
              <input
                type="number"
                value={backendPort}
                onChange={(e) => {
                  setBackendPort(parseInt(e.target.value) || 18080);
                  setBackendPortStatus({ type: 'idle', message: '' });
                }}
                min={1024}
                max={65535}
                className="input"
              />
              {backendPortStatus.type !== 'idle' && (
                <div
                  className="mt-2 text-xs flex items-center gap-1.5"
                  style={{
                    color:
                      backendPortStatus.type === 'success'
                        ? 'rgb(var(--ok))'
                        : backendPortStatus.type === 'warning'
                        ? 'rgb(var(--warn))'
                        : 'rgb(var(--danger))',
                  }}
                >
                  {backendPortStatus.type === 'success' ? <Check size={12} /> : <AlertCircle size={12} />}
                  <span>{backendPortStatus.message}</span>
                </div>
              )}
            </div>

            <div>
              <label className="label">管理面板 API 地址</label>
              <input
                type="text"
                value={managerApiUrl}
                onChange={(e) => setManagerApiUrl(e.target.value)}
                placeholder="https://your-server:9090"
                className="input font-mono text-xs"
              />
            </div>

            <SwitchRow
              title="启动后自动连接代理"
              desc="登录后自动连接到首选节点"
              checked={autoConnect}
              onChange={setAutoConnect}
            />

            <div className="divider" />

            <SwitchRow title="记住密码" checked={rememberPassword} onChange={setRememberPassword} />
            <SwitchRow title="自动登录" checked={autoLogin} onChange={setAutoLogin} />
          </SectionCard>

          {/* 系统代理 */}
          {systemProxySupported && (
            <SectionCard icon={<Globe size={17} />} title="系统代理" desc="让所有应用自动使用代理">
              <SwitchRow
                title={systemProxyEnabled ? '系统代理已启用' : '启用系统代理'}
                desc="手动开关；连接代理时也会自动启用"
                checked={systemProxyEnabled}
                onChange={handleToggleSystemProxy}
                disabled={systemProxyLoading}
              />
            </SectionCard>
          )}

          {/* TUN 模式 */}
          <SectionCard icon={<Router size={17} />} title="TUN 模式" desc="接管系统全部流量（与系统代理互斥）">
            <SwitchRow
              title={tunStatus.enabled ? 'TUN 模式已启用' : '连接后启用 TUN 模式'}
              desc={
                tunStatus.enabled && tunStatus.interfaceName
                  ? `虚拟网卡：${tunStatus.interfaceName}`
                  : '开启后所有应用流量经虚拟网卡进入代理；启用时需要管理员授权'
              }
              checked={connection.connected ? tunStatus.enabled : config.tunMode}
              onChange={handleToggleTun}
              disabled={tunLoading}
            />
            <p className="text-xs text-fg-tertiary">
              启用后会自动关闭系统代理；停用时会按当前连接恢复系统代理。需要先连接代理节点。
            </p>
            {!tunStatus.supported && tunStatus.error && (
              <p className="text-xs" style={{ color: 'rgb(var(--warn))' }}>
                TUN 当前不可用：{tunStatus.error}
              </p>
            )}
            {tunLoading && (
              <p className="text-xs text-fg-tertiary">正在配置系统路由与网卡，请在弹出的授权框中确认…</p>
            )}
            {tunNotice && !tunLoading && (
              <p
                className="text-xs"
                style={
                  tunNotice.type === 'success'
                    ? { color: 'rgb(var(--ok))' }
                    : tunNotice.type === 'error'
                    ? { color: 'rgb(var(--error))' }
                    : undefined
                }
              >
                {tunNotice.message}
              </p>
            )}
          </SectionCard>

          {/* 行为 */}
          <SectionCard icon={<Power size={17} />} title="行为" desc="窗口与电源相关">
            <SwitchRow
              title="关闭时最小化到系统托盘"
              desc="关闭后应用将在后台运行，可从托盘恢复窗口；若此时代理仍在连接，会先弹窗确认"
              checked={closeToTray}
              onChange={setCloseToTray}
            />
            <SwitchRow
              title="睡眠唤醒后自动重连"
              desc="电脑从睡眠/休眠恢复后，自动重新建立代理并启用系统代理"
              checked={autoReconnectOnWake}
              onChange={setAutoReconnectOnWake}
            />
            {/* P1 改造：窗口置顶 / 开机自启 */}
            <SwitchRow
              title="窗口置顶"
              desc="窗口保持在其他应用之上（重启后恢复默认）"
              checked={alwaysOnTop}
              onChange={handleToggleAlwaysOnTop}
            />
            <SwitchRow
              title="开机自启"
              desc="登录系统后自动启动客户端（状态保存在操作系统中）"
              checked={autoLaunch}
              onChange={handleToggleAutoLaunch}
            />
            {appBehaviorNotice && (
              <p
                className={`text-xs mt-2 ${appBehaviorNotice.type === 'success' ? 'text-ok' : 'text-error'}`}
                style={
                  appBehaviorNotice.type === 'success'
                    ? { color: 'rgb(var(--ok))' }
                    : { color: 'rgb(var(--error))' }
                }
              >
                {appBehaviorNotice.message}
              </p>
            )}
          </SectionCard>

          {/* 通知 */}
          <SectionCard icon={<Bell size={17} />} title="通知" desc="系统通知开关">
            <SwitchRow title="连接成功通知" checked={notifyOnConnect} onChange={setNotifyOnConnect} />
            <SwitchRow title="断开连接通知" checked={notifyOnDisconnect} onChange={setNotifyOnDisconnect} />
            <SwitchRow
              title="流量预警通知"
              desc="用量达到 80% / 90% 时提醒"
              checked={notifyOnTraffic}
              onChange={setNotifyOnTraffic}
            />
          </SectionCard>

          {/* 软件更新（P2 改造：检查/下载/安装 + 静默自动下载） */}
          <SectionCard icon={<Rocket size={17} />} title="软件更新" desc="检查并安装新版本">
            <div className="flex items-center gap-2 flex-wrap">
              <button
                onClick={handleCheckUpdate}
                disabled={updateStatus === 'checking' || updateStatus === 'downloading'}
                className="btn btn-soft !px-3 !py-1.5 text-xs"
              >
                <RefreshCw size={14} className={updateStatus === 'checking' ? 'animate-spin' : ''} />
                检查更新
              </button>
              {(updateStatus === 'available' || updateStatus === 'downloading') && (
                <button onClick={handleDownloadUpdate} disabled={updateStatus === 'downloading'} className="btn btn-ghost !px-3 !py-1.5 text-xs">
                  <Download size={14} />
                  {updateStatus === 'downloading' ? `下载中 ${updateProgress.toFixed(0)}%` : '下载更新'}
                </button>
              )}
              {updateStatus === 'downloaded' && (
                <button onClick={handleInstallUpdate} className="btn !px-3 !py-1.5 text-xs">
                  <Rocket size={14} />
                  重启安装
                </button>
              )}
              <span className="text-xs text-fg-tertiary">
                {updateStatus === 'available' && updateVersion ? `新版本 ${updateVersion}` : ''}
                {updateStatus === 'downloaded' && updateVersion ? `已就绪 ${updateVersion}` : ''}
                {updateStatus === 'error' ? updateMessage || '更新出错' : ''}
              </span>
            </div>
            {updateStatus === 'downloading' && (
              <div className="mt-2 h-1.5 rounded-full overflow-hidden" style={{ background: 'rgb(var(--bg-inset))' }}>
                <div
                  className="h-full rounded-full transition-all"
                  style={{ width: `${updateProgress}%`, background: 'rgb(var(--brand))' }}
                />
              </div>
            )}
            <SwitchRow
              title="自动下载更新（静默）"
              desc="发现新版本后自动在后台下载，安装仍需您在「已下载」时重启；需配合发布服务器"
              checked={autoDownloadUpdate}
              onChange={handleToggleAutoDownloadUpdate}
            />
            {updateNotice && (
              <p
                className={`text-xs mt-2 ${
                  updateNotice.type === 'success' ? 'text-ok' : updateNotice.type === 'error' ? 'text-error' : 'text-fg-tertiary'
                }`}
                style={
                  updateNotice.type === 'success'
                    ? { color: 'rgb(var(--ok))' }
                    : updateNotice.type === 'error'
                    ? { color: 'rgb(var(--error))' }
                    : undefined
                }
              >
                {updateNotice.message}
              </p>
            )}
          </SectionCard>

          {/* 安全设置 */}
          <SectionCard icon={<Shield size={17} />} title="安全设置" desc="修改登录密码">
            <form onSubmit={handleChangePassword} className="space-y-4">
              {passwordFields.map(({ label, value, setValue, show, toggle, placeholder }) => (
                <div key={label}>
                  <label className="label">{label}</label>
                  <div className="relative">
                    <Lock size={16} className="absolute left-3 top-1/2 -translate-y-1/2 text-fg-tertiary pointer-events-none" />
                    <input
                      type={show ? 'text' : 'password'}
                      value={value}
                      onChange={(e) => setValue(e.target.value)}
                      placeholder={placeholder}
                      autoComplete="off"
                      className="input !pl-10 !pr-10"
                    />
                    <button
                      type="button"
                      onClick={toggle}
                      className="absolute right-2 top-1/2 -translate-y-1/2 p-1.5 rounded-md text-fg-tertiary hover:text-fg-primary hover:bg-hover transition-colors"
                    >
                      {show ? <EyeOff size={16} /> : <Eye size={16} />}
                    </button>
                  </div>
                </div>
              ))}

              {passwordError && (
                <div
                  className="flex items-center gap-2 p-3 rounded-lg text-sm"
                  style={{ background: 'rgb(var(--danger) / 0.1)', border: '1px solid rgb(var(--danger) / 0.3)', color: 'rgb(var(--danger))' }}
                >
                  <AlertCircle size={15} />
                  {passwordError}
                </div>
              )}

              {passwordSuccess && (
                <div
                  className="flex items-center gap-2 p-3 rounded-lg text-sm"
                  style={{ background: 'rgb(var(--ok) / 0.1)', border: '1px solid rgb(var(--ok) / 0.3)', color: 'rgb(var(--ok))' }}
                >
                  <Check size={15} />
                  {passwordSuccess}
                </div>
              )}

              <button type="submit" disabled={passwordLoading} className="btn btn-primary w-full !py-3">
                {passwordLoading ? (
                  <>
                    <span
                      className="w-4 h-4 rounded-full animate-spin"
                      style={{ border: '2px solid rgb(var(--brand-fg) / 0.35)', borderTopColor: 'rgb(var(--brand-fg))' }}
                    />
                    修改中...
                  </>
                ) : (
                  '修改密码'
                )}
              </button>
            </form>
          </SectionCard>

          {/* 保存 */}
          <div className="sticky bottom-0 pt-2 pb-1" style={{ background: 'rgb(var(--bg-app))' }}>
            <button onClick={handleSaveNetwork} disabled={preferencesLoading} className="btn btn-primary w-full !py-3">
              {preferencesLoading ? (
                <>
                  <span
                    className="w-4 h-4 rounded-full animate-spin"
                    style={{ border: '2px solid rgb(var(--brand-fg) / 0.35)', borderTopColor: 'rgb(var(--brand-fg))' }}
                  />
                  保存中...
                </>
              ) : (
                '保存设置'
              )}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
