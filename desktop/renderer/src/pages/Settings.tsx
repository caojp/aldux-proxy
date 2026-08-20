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
} from 'lucide-react';
import { useAppStore } from '../store';
import { changePassword, getUserPreferences, updateUserPreferences } from '../utils/api';

export default function Settings() {
  const navigate = useNavigate();
  const { config, updateConfig, addLog, token } = useAppStore();

  const [socksPort, setSocksPort] = useState(config.socksPort);
  const [httpPort, setHttpPort] = useState(config.httpPort);
  const [backendPort, setBackendPort] = useState(config.backendPort);
  const [backendPortStatus, setBackendPortStatus] = useState<{ type: 'idle' | 'success' | 'warning' | 'error'; message: string }>({ type: 'idle', message: '' });
  const [proxyType, setProxyType] = useState<'http' | 'socks5'>(config.proxyType);
  const [autoConnect, setAutoConnect] = useState(config.autoConnect);
  const [closeToTray, setCloseToTray] = useState(config.closeToTray);
  const [managerApiUrl, setManagerApiUrl] = useState(config.managerApiUrl);
  const [systemProxySupported, setSystemProxySupported] = useState(true);
  const [systemProxyEnabled, setSystemProxyEnabled] = useState(false);
  const [systemProxyLoading, setSystemProxyLoading] = useState(false);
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
    // 获取系统代理状态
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
    
    // 从后端加载用户偏好设置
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
  }, []);

  const handleSaveNetwork = async () => {
    setPreferencesLoading(true);

    // Validate backend port range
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

    // 保存到本地配置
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
    });

    // 通过 IPC 同步后端端口到主进程（持久化到 config.json）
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

    // 同步到后端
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
      addLog('info', '网络设置已保存');
    }

    setPreferencesLoading(false);
  };

  const handleToggleSystemProxy = async (enabled: boolean) => {
    if (window.electronAPI?.setSystemProxy) {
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
      } catch (error) {
        addLog('error', '设置系统代理失败');
      } finally {
        setSystemProxyLoading(false);
      }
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
      const result = await changePassword(
        oldPassword,
        newPassword,
        managerApiUrl
      );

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

  return (
    <div className="h-screen flex flex-col">
      {/* 顶部导航栏 */}
      <header className="glass border-b border-white/10 px-6 py-4">
        <div className="flex items-center gap-4">
          <button
            onClick={() => navigate('/dashboard')}
            className="p-2 rounded-lg hover:bg-white/10 text-gray-400 hover:text-white transition-all"
          >
            <ArrowLeft size={20} />
          </button>
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-blue-500 to-purple-600 flex items-center justify-center">
              <SettingsIcon size={20} className="text-white" />
            </div>
            <div>
              <h1 className="text-lg font-bold text-white">设置</h1>
              <p className="text-xs text-gray-400">配置客户端参数</p>
            </div>
          </div>
        </div>
      </header>

      {/* 主内容区 */}
      <div className="flex-1 overflow-y-auto p-6">
        <div className="max-w-2xl mx-auto space-y-6">
          {/* 网络设置 */}
          <div className="glass rounded-xl p-6">
            <div className="flex items-center gap-3 mb-6">
              <div className="w-10 h-10 rounded-lg bg-blue-500/20 flex items-center justify-center">
                <Network size={20} className="text-blue-400" />
              </div>
              <h2 className="text-lg font-semibold text-white">网络设置</h2>
            </div>

            <div className="space-y-5">
              <div>
                <label className="block text-sm font-medium text-gray-300 mb-2">
                  代理类型
                </label>
                <select
                  value={proxyType}
                  onChange={(e) => setProxyType(e.target.value as 'http' | 'socks5')}
                  className="w-full px-4 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                >
                  <option value="http" className="bg-gray-800 text-white">HTTP</option>
                  <option value="socks5" className="bg-gray-800 text-white">SOCKS5</option>
                </select>
              </div>

              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm font-medium text-gray-300 mb-2">
                    SOCKS5 端口
                  </label>
                  <input
                    type="number"
                    value={socksPort}
                    onChange={(e) => setSocksPort(parseInt(e.target.value) || 7891)}
                    min={1024}
                    max={65535}
                    className="w-full px-4 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                  />
                </div>
                <div>
                  <label className="block text-sm font-medium text-gray-300 mb-2">
                    HTTP 端口
                  </label>
                  <input
                    type="number"
                    value={httpPort}
                    onChange={(e) => setHttpPort(parseInt(e.target.value) || 7890)}
                    min={1024}
                    max={65535}
                    className="w-full px-4 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                  />
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-300 mb-2">
                  后端 API 端口
                  <span className="ml-2 text-xs text-gray-500">(Electron ↔ Go 后端通信，修改后需重启应用生效)</span>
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
                  className="w-full px-4 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                />
                {backendPortStatus.type !== 'idle' && (
                  <div
                    className={
                      'mt-2 text-xs flex items-center gap-1.5 ' +
                      (backendPortStatus.type === 'success'
                        ? 'text-green-400'
                        : backendPortStatus.type === 'warning'
                        ? 'text-yellow-400'
                        : 'text-red-400')
                    }
                  >
                    {backendPortStatus.type === 'success' && <Check size={12} />}
                    {backendPortStatus.type === 'warning' && <AlertCircle size={12} />}
                    {backendPortStatus.type === 'error' && <AlertCircle size={12} />}
                    <span>{backendPortStatus.message}</span>
                  </div>
                )}
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-300 mb-2">
                  管理面板 API 地址
                </label>
                <input
                  type="text"
                  value={managerApiUrl}
                  onChange={(e) => setManagerApiUrl(e.target.value)}
                  placeholder="https://your-server:9090/api"
                  className="w-full px-4 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                />
              </div>

              <label className="flex items-center gap-3 cursor-pointer">
                <input
                  type="checkbox"
                  checked={autoConnect}
                  onChange={(e) => setAutoConnect(e.target.checked)}
                  className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
                <span className="text-gray-300">启动后自动连接代理</span>
              </label>

              <div className="pt-4 border-t border-white/10">
                <div className="flex items-center gap-3 mb-4">
                  <div className="w-8 h-8 rounded-lg bg-indigo-500/20 flex items-center justify-center">
                    <Lock size={16} className="text-indigo-400" />
                  </div>
                  <span className="text-white font-medium">登录设置</span>
                </div>
                
                <label className="flex items-center gap-3 cursor-pointer mb-3">
                  <input
                    type="checkbox"
                    checked={rememberPassword}
                    onChange={(e) => setRememberPassword(e.target.checked)}
                    className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                  />
                  <span className="text-gray-300">记住密码</span>
                </label>
                
                <label className="flex items-center gap-3 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={autoLogin}
                    onChange={(e) => setAutoLogin(e.target.checked)}
                    className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                  />
                  <span className="text-gray-300">自动登录</span>
                </label>
              </div>

              {systemProxySupported && (
                <>
                  <div className="pt-4 border-t border-white/10">
                    <div className="flex items-center gap-3 mb-2">
                      <div className="w-8 h-8 rounded-lg bg-cyan-500/20 flex items-center justify-center">
                        <Globe size={16} className="text-cyan-400" />
                      </div>
                      <span className="text-white font-medium">系统代理设置</span>
                    </div>
                    <p className="text-sm text-gray-400 mb-4 ml-11">
                      自动配置 Windows 系统代理，让所有应用程序自动使用代理
                    </p>
                  </div>

                  <label className="flex items-center gap-3 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={systemProxyEnabled}
                      onChange={(e) => handleToggleSystemProxy(e.target.checked)}
                      disabled={systemProxyLoading}
                      className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0 disabled:opacity-50"
                    />
                    <span className="text-gray-300">
                      {systemProxyEnabled ? '系统代理已启用' : '启用系统代理'}
                    </span>
                  </label>
                </>
              )}

              <button
                onClick={handleSaveNetwork}
                disabled={preferencesLoading}
                className="w-full py-3 px-4 bg-gradient-to-r from-blue-500 to-purple-600 hover:from-blue-600 hover:to-purple-700 text-white font-semibold rounded-xl transition-all duration-300 transform hover:scale-[1.02] active:scale-[0.98] disabled:opacity-50 disabled:cursor-not-allowed"
              >
                {preferencesLoading ? '保存中...' : '保存网络设置'}
              </button>
            </div>
          </div>

          {/* 安全设置 - 修改密码 */}
          <div className="glass rounded-xl p-6">
            <div className="flex items-center gap-3 mb-6">
              <div className="w-10 h-10 rounded-lg bg-green-500/20 flex items-center justify-center">
                <Shield size={20} className="text-green-400" />
              </div>
              <h2 className="text-lg font-semibold text-white">安全设置</h2>
            </div>

            <form onSubmit={handleChangePassword} className="space-y-5">
              <div>
                <label className="block text-sm font-medium text-gray-300 mb-2">
                  当前密码
                </label>
                <div className="relative">
                  <Lock size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                  <input
                    type={showOldPassword ? 'text' : 'password'}
                    value={oldPassword}
                    onChange={(e) => setOldPassword(e.target.value)}
                    placeholder="请输入当前密码"
                    className="w-full pl-10 pr-10 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                  />
                  <button
                    type="button"
                    onClick={() => setShowOldPassword(!showOldPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-white transition-colors"
                  >
                    {showOldPassword ? <EyeOff size={18} /> : <Eye size={18} />}
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-300 mb-2">
                  新密码
                </label>
                <div className="relative">
                  <Lock size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                  <input
                    type={showNewPassword ? 'text' : 'password'}
                    value={newPassword}
                    onChange={(e) => setNewPassword(e.target.value)}
                    placeholder="请输入新密码（至少6位）"
                    className="w-full pl-10 pr-10 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                  />
                  <button
                    type="button"
                    onClick={() => setShowNewPassword(!showNewPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-white transition-colors"
                  >
                    {showNewPassword ? <EyeOff size={18} /> : <Eye size={18} />}
                  </button>
                </div>
              </div>

              <div>
                <label className="block text-sm font-medium text-gray-300 mb-2">
                  确认新密码
                </label>
                <div className="relative">
                  <Lock size={18} className="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
                  <input
                    type={showConfirmPassword ? 'text' : 'password'}
                    value={confirmPassword}
                    onChange={(e) => setConfirmPassword(e.target.value)}
                    placeholder="请再次输入新密码"
                    className="w-full pl-10 pr-10 py-3 bg-white/5 border border-white/10 rounded-xl text-white placeholder-gray-500 focus:outline-none focus:border-blue-500 focus:ring-1 focus:ring-blue-500 transition-all"
                  />
                  <button
                    type="button"
                    onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                    className="absolute right-3 top-1/2 -translate-y-1/2 text-gray-400 hover:text-white transition-colors"
                  >
                    {showConfirmPassword ? <EyeOff size={18} /> : <Eye size={18} />}
                  </button>
                </div>
              </div>

              {passwordError && (
                <div className="flex items-center gap-2 p-3 bg-red-500/20 border border-red-500/30 rounded-xl text-red-400 text-sm">
                  <AlertCircle size={16} />
                  {passwordError}
                </div>
              )}

              {passwordSuccess && (
                <div className="flex items-center gap-2 p-3 bg-green-500/20 border border-green-500/30 rounded-xl text-green-400 text-sm">
                  <Check size={16} />
                  {passwordSuccess}
                </div>
              )}

              <button
                type="submit"
                disabled={passwordLoading}
                className="w-full py-3 px-4 bg-gradient-to-r from-green-500 to-emerald-600 hover:from-green-600 hover:to-emerald-700 text-white font-semibold rounded-xl transition-all duration-300 disabled:opacity-50 disabled:cursor-not-allowed transform hover:scale-[1.02] active:scale-[0.98]"
              >
                {passwordLoading ? (
                  <span className="flex items-center justify-center gap-2">
                    <span className="w-5 h-5 border-2 border-white/30 border-t-white rounded-full animate-spin" />
                    修改中...
                  </span>
                ) : (
                  '修改密码'
                )}
              </button>
            </form>
          </div>

          {/* 窗口设置 */}
          <div className="glass rounded-xl p-6">
            <div className="flex items-center gap-3 mb-6">
              <div className="w-10 h-10 rounded-lg bg-purple-500/20 flex items-center justify-center">
                <Monitor size={20} className="text-purple-400" />
              </div>
              <h2 className="text-lg font-semibold text-white">窗口设置</h2>
            </div>

            <label className="flex items-center justify-between cursor-pointer">
              <div>
                <span className="text-gray-300 block">关闭时最小化到系统托盘</span>
                <span className="text-sm text-gray-500">关闭后应用将后台运行，可从托盘恢复窗口</span>
              </div>
              <input
                type="checkbox"
                checked={closeToTray}
                onChange={(e) => setCloseToTray(e.target.checked)}
                className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
              />
            </label>
          </div>

          {/* 通知设置 */}
          <div className="glass rounded-xl p-6">
            <div className="flex items-center gap-3 mb-6">
              <div className="w-10 h-10 rounded-lg bg-yellow-500/20 flex items-center justify-center">
                <Bell size={20} className="text-yellow-400" />
              </div>
              <h2 className="text-lg font-semibold text-white">通知设置</h2>
            </div>

            <div className="space-y-4">
              <label className="flex items-center justify-between cursor-pointer">
                <span className="text-gray-300">连接成功通知</span>
                <input
                  type="checkbox"
                  defaultChecked
                  className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
              </label>
              <label className="flex items-center justify-between cursor-pointer">
                <span className="text-gray-300">断开连接通知</span>
                <input
                  type="checkbox"
                  defaultChecked
                  className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
              </label>
              <label className="flex items-center justify-between cursor-pointer">
                <span className="text-gray-300">流量预警通知</span>
                <input
                  type="checkbox"
                  defaultChecked
                  className="w-5 h-5 rounded border-white/20 bg-white/5 text-blue-500 focus:ring-blue-500 focus:ring-offset-0"
                />
              </label>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
