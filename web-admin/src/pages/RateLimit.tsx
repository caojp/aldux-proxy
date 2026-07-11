import { useState, useEffect } from 'react';
import { Gauge, Save, RefreshCw, Plus, X, User, Shield } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Input } from '@/components/Input';
import { rateLimitAPI } from '@/api/client';
import type { RateLimitConfig } from '@/types';
import { successToast, errorToast, warningToast } from '@/components/Toast';

const defaultConfig: RateLimitConfig = {
  GlobalEnabled: true,
  GlobalRate: 1000,
  GlobalBurst: 2000,
  IPEnabled: true,
  IPRate: 100,
  IPBurst: 200,
  UserEnabled: true,
  UserRate: 50,
  UserBurst: 100,
  AuthEnabled: true,
  AuthRate: 10,
  AuthBurst: 20,
  WhitelistIPs: [],
  WhitelistUsers: [],
};

export function RateLimit() {
  const [config, setConfig] = useState<RateLimitConfig>(defaultConfig);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  const [newIP, setNewIP] = useState('');
  const [newUser, setNewUser] = useState('');

  const fetchConfig = async (showToast = false) => {
    try {
      if (showToast) {
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      const response = await rateLimitAPI.getConfig();
      if (response.success && response.data) {
        // 确保白名单数组不为 null（后端 nil 切片会序列化为 null）
        const data = {
          ...response.data,
          WhitelistIPs: response.data.WhitelistIPs || [],
          WhitelistUsers: response.data.WhitelistUsers || [],
        };
        setConfig(data);
        if (showToast) {
          successToast('配置已刷新');
        }
      } else {
        setConfig(defaultConfig);
        warningToast(response.message || '使用默认配置');
      }
    } catch (error) {
      console.error('Fetch rate limit config error:', error);
      setConfig(defaultConfig);
      warningToast('获取配置失败，使用默认值');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    fetchConfig();
  }, []);

  const handleSave = async () => {

    try {
      setSaving(true);
      const response = await rateLimitAPI.updateConfig(config);
      if (response.success) {
        successToast('配置保存成功');
      } else {
        errorToast(response.message || '保存配置失败');
      }
    } catch (error) {
      console.error('Update rate limit config error:', error);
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
    
    if (config.WhitelistIPs.includes(newIP.trim())) {
      warningToast('该 IP 已在白名单中');
      return;
    }
    
    setConfig({
      ...config,
      WhitelistIPs: [...config.WhitelistIPs, newIP.trim()],
    });
    setNewIP('');
  };

  const handleRemoveIP = (ip: string) => {
    setConfig({
      ...config,
      WhitelistIPs: config.WhitelistIPs.filter((i) => i !== ip),
    });
  };

  const handleAddUser = () => {
    if (!newUser.trim()) {
      warningToast('请输入用户名');
      return;
    }
    
    if (config.WhitelistUsers.includes(newUser.trim())) {
      warningToast('该用户已在白名单中');
      return;
    }
    
    setConfig({
      ...config,
      WhitelistUsers: [...config.WhitelistUsers, newUser.trim()],
    });
    setNewUser('');
  };

  const handleRemoveUser = (user: string) => {
    setConfig({
      ...config,
      WhitelistUsers: config.WhitelistUsers.filter((u) => u !== user),
    });
  };

  const handleReset = async (type: 'all' | 'ip' | 'user') => {
    try {
      const response = await rateLimitAPI.reset(type);
      if (response.success) {
        successToast(type === 'all' ? '所有限流器已重置' : `${type.toUpperCase()} 限流器已重置`);
      } else {
        errorToast(response.message || '重置失败');
      }
    } catch (error) {
      console.error('Reset rate limiter error:', error);
      errorToast('重置失败');
    }
  };

  if (loading) {
    return (
      <Layout>
        <div className="py-12 text-center text-dark-400">加载中...</div>
      </Layout>
    );
  }

  return (
    <Layout>
      <div className="space-y-6 max-w-4xl">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">限流配置</h1>
            <p className="text-dark-400 mt-1">配置API请求限流规则</p>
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
            <Gauge className="w-5 h-5 text-primary-400" />
            全局限流
          </h2>
          <div className="space-y-4">
            <div className="flex items-center justify-between">
              <span className="text-dark-300">启用全局限流</span>
              <label className="relative inline-flex items-center cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.GlobalEnabled}
                  onChange={(e) => setConfig({ ...config, GlobalEnabled: e.target.checked })}
                  className="sr-only peer"
                />
                <div className="w-11 h-6 bg-dark-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary-500"></div>
              </label>
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="block text-sm text-dark-400 mb-1">每秒请求数</label>
                <Input
                  type="number"
                  value={config.GlobalRate}
                  onChange={(e) => setConfig({ ...config, GlobalRate: Number(e.target.value) })}
                />
              </div>
              <div>
                <label className="block text-sm text-dark-400 mb-1">突发请求数</label>
                <Input
                  type="number"
                  value={config.GlobalBurst}
                  onChange={(e) => setConfig({ ...config, GlobalBurst: Number(e.target.value) })}
                />
              </div>
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4">IP 限流</h2>
          <div className="space-y-4">
            <div className="flex items-center justify-between">
              <span className="text-dark-300">启用IP限流</span>
              <label className="relative inline-flex items-center cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.IPEnabled}
                  onChange={(e) => setConfig({ ...config, IPEnabled: e.target.checked })}
                  className="sr-only peer"
                />
                <div className="w-11 h-6 bg-dark-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary-500"></div>
              </label>
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="block text-sm text-dark-400 mb-1">每秒请求数</label>
                <Input
                  type="number"
                  value={config.IPRate}
                  onChange={(e) => setConfig({ ...config, IPRate: Number(e.target.value) })}
                />
              </div>
              <div>
                <label className="block text-sm text-dark-400 mb-1">突发请求数</label>
                <Input
                  type="number"
                  value={config.IPBurst}
                  onChange={(e) => setConfig({ ...config, IPBurst: Number(e.target.value) })}
                />
              </div>
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4">用户限流</h2>
          <div className="space-y-4">
            <div className="flex items-center justify-between">
              <span className="text-dark-300">启用用户限流</span>
              <label className="relative inline-flex items-center cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.UserEnabled}
                  onChange={(e) => setConfig({ ...config, UserEnabled: e.target.checked })}
                  className="sr-only peer"
                />
                <div className="w-11 h-6 bg-dark-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary-500"></div>
              </label>
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="block text-sm text-dark-400 mb-1">每秒请求数</label>
                <Input
                  type="number"
                  value={config.UserRate}
                  onChange={(e) => setConfig({ ...config, UserRate: Number(e.target.value) })}
                />
              </div>
              <div>
                <label className="block text-sm text-dark-400 mb-1">突发请求数</label>
                <Input
                  type="number"
                  value={config.UserBurst}
                  onChange={(e) => setConfig({ ...config, UserBurst: Number(e.target.value) })}
                />
              </div>
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4">认证接口限流</h2>
          <div className="space-y-4">
            <div className="flex items-center justify-between">
              <span className="text-dark-300">启用认证限流</span>
              <label className="relative inline-flex items-center cursor-pointer">
                <input
                  type="checkbox"
                  checked={config.AuthEnabled}
                  onChange={(e) => setConfig({ ...config, AuthEnabled: e.target.checked })}
                  className="sr-only peer"
                />
                <div className="w-11 h-6 bg-dark-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary-500"></div>
              </label>
            </div>
            <div className="grid grid-cols-2 gap-4">
              <div>
                <label className="block text-sm text-dark-400 mb-1">每秒请求数</label>
                <Input
                  type="number"
                  value={config.AuthRate}
                  onChange={(e) => setConfig({ ...config, AuthRate: Number(e.target.value) })}
                />
              </div>
              <div>
                <label className="block text-sm text-dark-400 mb-1">突发请求数</label>
                <Input
                  type="number"
                  value={config.AuthBurst}
                  onChange={(e) => setConfig({ ...config, AuthBurst: Number(e.target.value) })}
                />
              </div>
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <Shield className="w-5 h-5 text-primary-400" />
            IP 白名单
          </h2>
          <div className="space-y-4">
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
              {config.WhitelistIPs.length === 0 ? (
                <p className="text-dark-500 text-sm">暂无白名单 IP</p>
              ) : (
                config.WhitelistIPs.map((ip, index) => (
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
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <User className="w-5 h-5 text-primary-400" />
            用户白名单
          </h2>
          <div className="space-y-4">
            <div className="flex gap-2">
              <Input
                placeholder="输入用户名"
                value={newUser}
                onChange={(e) => setNewUser(e.target.value)}
                className="flex-1"
                onKeyDown={(e) => e.key === 'Enter' && handleAddUser()}
              />
              <Button onClick={handleAddUser}>
                <Plus className="w-4 h-4" />
                添加
              </Button>
            </div>
            <div className="flex flex-wrap gap-2">
              {config.WhitelistUsers.length === 0 ? (
                <p className="text-dark-500 text-sm">暂无白名单用户</p>
              ) : (
                config.WhitelistUsers.map((user, index) => (
                  <span
                    key={index}
                    className="inline-flex items-center gap-1 px-3 py-1.5 bg-dark-700 text-white rounded-lg text-sm"
                  >
                    {user}
                    <button
                      onClick={() => handleRemoveUser(user)}
                      className="ml-1 text-dark-400 hover:text-red-400 transition-colors"
                    >
                      <X className="w-3.5 h-3.5" />
                    </button>
                  </span>
                ))
              )}
            </div>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4">重置限流器</h2>
          <p className="text-dark-400 text-sm mb-4">重置所有或特定类型的限流器计数器</p>
          <div className="flex flex-wrap gap-2">
            <Button variant="danger" size="sm" onClick={() => handleReset('all')}>
              重置所有
            </Button>
            <Button variant="secondary" size="sm" onClick={() => handleReset('ip')}>
              重置 IP 限流器
            </Button>
            <Button variant="secondary" size="sm" onClick={() => handleReset('user')}>
              重置用户限流器
            </Button>
          </div>
        </div>
      </div>
    </Layout>
  );
}
