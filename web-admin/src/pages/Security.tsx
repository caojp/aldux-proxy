import { useState, useEffect } from 'react';
import { Shield, Save, Clock, AlertTriangle, RefreshCw, Plus, X } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Input } from '@/components/Input';
import { securityAPI, type SecurityConfig } from '@/api/client';
import { successToast, errorToast, warningToast } from '@/components/Toast';

export function Security() {
  const [config, setConfig] = useState<SecurityConfig | null>(null);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [newIP, setNewIP] = useState('');

  const fetchConfig = async (showToast = false) => {
    try {
      if (showToast) {
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      const response = await securityAPI.getConfig();
      if (response.success && response.data) {
        setConfig(response.data);
        if (showToast) {
          successToast('配置已刷新');
        }
      } else {
        errorToast(response.message || '获取安全配置失败');
      }
    } catch (error) {
      console.error('Fetch security config error:', error);
      errorToast('获取安全配置失败');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    fetchConfig();
  }, []);

  const handleSave = async () => {
    if (!config) return;

    try {
      setSaving(true);
      const response = await securityAPI.updateConfig(config);
      if (response.success) {
        successToast('配置保存成功');
      } else {
        errorToast(response.message || '保存配置失败');
      }
    } catch (error) {
      console.error('Update security config error:', error);
      errorToast('保存配置失败');
    } finally {
      setSaving(false);
    }
  };

  const handleAddIP = () => {
    if (!newIP.trim()) {
      warningToast('请输入 IP 地址');
      return;
    }
    if (!config) return;

    if (config.ip_whitelist.includes(newIP.trim())) {
      warningToast('该 IP 已在白名单中');
      return;
    }

    setConfig({
      ...config,
      ip_whitelist: [...config.ip_whitelist, newIP.trim()],
    });
    setNewIP('');
  };

  const handleRemoveIP = (ip: string) => {
    if (!config) return;
    setConfig({
      ...config,
      ip_whitelist: config.ip_whitelist.filter((i) => i !== ip),
    });
  };

  if (loading) {
    return (
      <Layout>
        <div className="py-12 text-center text-dark-400">加载中...</div>
      </Layout>
    );
  }

  if (!config) {
    return (
      <Layout>
        <div className="py-12 text-center text-dark-400">无法加载配置</div>
      </Layout>
    );
  }

  return (
    <Layout>
      <div className="space-y-6 max-w-4xl">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">安全设置</h1>
            <p className="text-dark-400 mt-1">配置系统安全策略</p>
          </div>
          <div className="flex items-center gap-2">
            <Button variant="secondary" size="sm" onClick={() => fetchConfig(true)} loading={refreshing}>
              <RefreshCw className="w-4 h-4" />
              刷新
            </Button>
            <Button onClick={handleSave} loading={saving}>
              <Save className="w-4 h-4" />
              保存配置
            </Button>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <Clock className="w-5 h-5 text-primary-400" />
            JWT Token 配置
          </h2>
          <div className="space-y-4">
            <div>
              <label className="block text-sm text-dark-400 mb-1">Token 过期时间（小时）</label>
              <Input
                type="number"
                value={config.jwt_expire_hours}
                onChange={(e) => setConfig({ ...config, jwt_expire_hours: Number(e.target.value) })}
              />
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <Shield className="w-5 h-5 text-primary-400" />
            登录安全
          </h2>
          <div className="space-y-4">
            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="block text-sm text-dark-400 mb-1">最大登录尝试次数</label>
                <Input
                  type="number"
                  value={config.max_login_attempts}
                  onChange={(e) => setConfig({ ...config, max_login_attempts: Number(e.target.value) })}
                />
              </div>
              <div>
                <label className="block text-sm text-dark-400 mb-1">锁定时间（分钟）</label>
                <Input
                  type="number"
                  value={config.lockout_minutes}
                  onChange={(e) => setConfig({ ...config, lockout_minutes: Number(e.target.value) })}
                />
              </div>
            </div>
            <div className="flex items-center justify-between">
              <div>
                <span className="text-white">强制强密码</span>
                <p className="text-dark-400 text-sm">要求密码包含大小写字母、数字和特殊字符</p>
              </div>
              <label className="relative inline-flex items-center cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.require_strong_password}
                  onChange={(e) => setConfig({ ...config, require_strong_password: e.target.checked })}
                  className="sr-only peer"
                />
                <div className="w-11 h-6 bg-dark-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary-500"></div>
              </label>
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <Clock className="w-5 h-5 text-primary-400" />
            会话管理
          </h2>
          <div className="space-y-4">
            <div>
              <label className="block text-sm text-dark-400 mb-1">会话超时（分钟）</label>
              <Input
                type="number"
                value={config.session_timeout_minutes}
                onChange={(e) => setConfig({ ...config, session_timeout_minutes: Number(e.target.value) })}
              />
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <AlertTriangle className="w-5 h-5 text-yellow-400" />
            IP 白名单
          </h2>
          <div className="space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <span className="text-white">启用 IP 白名单</span>
                <p className="text-dark-400 text-sm">启用后，只有白名单中的 IP 可以访问系统</p>
              </div>
              <label className="relative inline-flex items-center cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.ip_whitelist_enabled}
                  onChange={(e) => setConfig({ ...config, ip_whitelist_enabled: e.target.checked })}
                  className="sr-only peer"
                />
                <div className="w-11 h-6 bg-dark-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary-500"></div>
              </label>
            </div>
            {config.ip_whitelist_enabled && (
              <div className="space-y-4 pt-4 border-t border-dark-700">
                <div className="flex gap-2">
                  <Input
                    placeholder="输入 IP 地址或网段 (如 192.168.1.0/24)"
                    value={newIP}
                    onChange={(e) => setNewIP(e.target.value)}
                    className="flex-1"
                    onKeyDown={(e) => e.key === 'Enter' && handleAddIP()}
                  />
                  <Button onClick={handleAddIP}>
                    <Plus className="w-4 h-4" />
                    添加
                  </Button>
                </div>
                <div className="flex flex-wrap gap-2">
                  {config.ip_whitelist.length === 0 ? (
                    <p className="text-dark-500 text-sm">暂无白名单 IP</p>
                  ) : (
                    config.ip_whitelist.map((ip, index) => (
                      <span
                        key={index}
                        className="inline-flex items-center gap-1 px-3 py-1.5 bg-dark-700 text-white rounded-lg text-sm"
                      >
                        {ip}
                        <button
                          onClick={() => handleRemoveIP(ip)}
                          className="ml-1 text-dark-400 hover:text-red-400 transition-colors"
                        >
                          <X className="w-3.5 h-3.5" />
                        </button>
                      </span>
                    ))
                  )}
                </div>
              </div>
            )}
          </div>
        </div>
      </div>
    </Layout>
  );
}
