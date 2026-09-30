import { useCallback, useEffect, useState } from 'react';
import { AlertTriangle, Clock, RefreshCw, Save, Shield } from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Input } from '@/components/Input';
import { Toggle } from '@/components/Toggle';
import { WhitelistEditor } from '@/components/WhitelistEditor';
import { securityAPI, type SecurityConfig } from '@/api/client';
import { runApi } from '@/lib/api';
import { useAsyncAction } from '@/hooks/useApi';
import { errorToast, successToast, warningToast } from '@/components/Toast';

export function Security() {
  const [config, setConfig] = useState<SecurityConfig | null>(null);
  const [loading, setLoading] = useState(true);
  const saveAction = useAsyncAction();

  const loadConfig = useCallback(async (notify = false) => {
    setLoading(true);
    const result = await runApi(() => securityAPI.getConfig(), '获取安全配置失败');
    if (result.status === 'error' || !result.data) {
      errorToast(result.status === 'error' ? result.message : '获取安全配置失败');
      setLoading(false);
      return;
    }
    setConfig(result.data);
    if (notify) successToast('配置已刷新');
    setLoading(false);
  }, []);

  useEffect(() => {
    void loadConfig();
  }, [loadConfig]);

  const handleSave = async () => {
    if (!config) return;
    await saveAction.runApiCall(() => securityAPI.updateConfig(config), {
      successMessage: '配置保存成功',
      errorMessage: '保存配置失败',
    });
  };

  const handleAddIP = (value: string): boolean => {
    if (!config) return false;
    const trimmed = value.trim();
    if (!trimmed) {
      warningToast('请输入 IP 地址');
      return false;
    }
    if (config.ip_whitelist.includes(trimmed)) {
      warningToast('该 IP 已在白名单中');
      return false;
    }
    setConfig({ ...config, ip_whitelist: [...config.ip_whitelist, trimmed] });
    return true;
  };

  const handleRemoveIP = (ip: string) => {
    if (!config) return;
    setConfig({ ...config, ip_whitelist: config.ip_whitelist.filter((item) => item !== ip) });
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
            <Button variant="secondary" size="sm" onClick={() => loadConfig(true)} loading={loading}>
              <RefreshCw className="w-4 h-4" />
              刷新
            </Button>
            <Button onClick={handleSave} loading={saveAction.loading}>
              <Save className="w-4 h-4" />
              保存配置
            </Button>
          </div>
        </div>

        <SettingsCard title="JWT Token 配置" icon={<Clock className="w-5 h-5 text-primary-400" />}>
          <Input
            label="Token 过期时间（小时）"
            type="number"
            value={config.jwt_expire_hours}
            onChange={(e) => setConfig({ ...config, jwt_expire_hours: Number(e.target.value) })}
          />
        </SettingsCard>

        <SettingsCard title="登录安全" icon={<Shield className="w-5 h-5 text-primary-400" />}>
          <div className="grid grid-cols-2 gap-4">
            <Input
              label="最大登录尝试次数"
              type="number"
              value={config.max_login_attempts}
              onChange={(e) => setConfig({ ...config, max_login_attempts: Number(e.target.value) })}
            />
            <Input
              label="锁定时间（分钟）"
              type="number"
              value={config.lockout_minutes}
              onChange={(e) => setConfig({ ...config, lockout_minutes: Number(e.target.value) })}
            />
          </div>
          <Toggle
            checked={config.require_strong_password}
            onChange={(v) => setConfig({ ...config, require_strong_password: v })}
            label="强制强密码"
            description="要求密码包含大小写字母、数字和特殊字符"
          />
        </SettingsCard>

        <SettingsCard title="会话管理" icon={<Clock className="w-5 h-5 text-primary-400" />}>
          <Input
            label="会话超时（分钟）"
            type="number"
            value={config.session_timeout_minutes}
            onChange={(e) => setConfig({ ...config, session_timeout_minutes: Number(e.target.value) })}
          />
        </SettingsCard>

        <SettingsCard
          title="IP 白名单"
          icon={<AlertTriangle className="w-5 h-5 text-yellow-400" />}
        >
          <Toggle
            checked={config.ip_whitelist_enabled}
            onChange={(v) => setConfig({ ...config, ip_whitelist_enabled: v })}
            label="启用 IP 白名单"
            description="启用后，只有白名单中的 IP 可以访问系统"
          />
          {config.ip_whitelist_enabled && (
            <div className="pt-4 border-t border-dark-700">
              <WhitelistEditor
                values={config.ip_whitelist}
                onAdd={handleAddIP}
                onRemove={handleRemoveIP}
                placeholder="输入 IP 地址或网段 (如 192.168.1.0/24)"
                emptyText="暂无白名单 IP"
              />
            </div>
          )}
        </SettingsCard>
      </div>
    </Layout>
  );
}

/** 设置项卡片（此前 4 张卡片的 title + icon + 内容结构重复了四遍）。 */
function SettingsCard({
  title,
  icon,
  children,
}: {
  title: string;
  icon: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
      <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
        {icon}
        {title}
      </h2>
      <div className="space-y-4">{children}</div>
    </div>
  );
}
