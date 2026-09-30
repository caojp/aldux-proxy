import { useCallback, useEffect, useState } from 'react';
import { Gauge, RefreshCw, Save, Shield, User } from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Input } from '@/components/Input';
import { Toggle } from '@/components/Toggle';
import { WhitelistEditor } from '@/components/WhitelistEditor';
import { rateLimitAPI } from '@/api/client';
import { runApi } from '@/lib/api';
import { useAsyncAction } from '@/hooks/useApi';
import { errorToast, successToast, warningToast } from '@/components/Toast';
import type { RateLimitConfig } from '@/types';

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

/** 后端 nil 切片会序列化为 null，这里统一兜底为空数组。 */
function normalize(config: RateLimitConfig): RateLimitConfig {
  return {
    ...config,
    WhitelistIPs: config.WhitelistIPs || [],
    WhitelistUsers: config.WhitelistUsers || [],
  };
}

export function RateLimit() {
  const [config, setConfig] = useState<RateLimitConfig>(defaultConfig);
  const [loading, setLoading] = useState(true);
  const saveAction = useAsyncAction();

  const loadConfig = useCallback(async (notify = false) => {
    setLoading(true);
    const result = await runApi(() => rateLimitAPI.getConfig(), '获取配置失败');
    if (result.status === 'error' || !result.data) {
      // 拉取失败或数据缺失时退回默认值，保证页面仍可编辑
      setConfig(defaultConfig);
      warningToast(result.status === 'error' ? result.message : '使用默认配置');
      setLoading(false);
      return;
    }
    setConfig(normalize(result.data));
    if (notify) successToast('配置已刷新');
    setLoading(false);
  }, []);

  useEffect(() => {
    void loadConfig();
  }, [loadConfig]);

  const handleSave = async () => {
    await saveAction.runApiCall(() => rateLimitAPI.updateConfig(config), {
      successMessage: '配置保存成功',
      errorMessage: '保存配置失败',
    });
  };

  /** 通用白名单新增：空值 / 重复时提示并返回 false。 */
  const addToWhitelist = (field: 'WhitelistIPs' | 'WhitelistUsers', value: string, label: string): boolean => {
    const trimmed = value.trim();
    if (!trimmed) {
      warningToast(`请输入${label}`);
      return false;
    }
    if (config[field].includes(trimmed)) {
      warningToast(`该${label}已在白名单中`);
      return false;
    }
    setConfig({ ...config, [field]: [...config[field], trimmed] });
    return true;
  };

  const removeFromWhitelist = (field: 'WhitelistIPs' | 'WhitelistUsers', value: string) => {
    setConfig({ ...config, [field]: config[field].filter((item) => item !== value) });
  };

  const handleReset = async (type: 'all' | 'ip' | 'user') => {
    const result = await runApi(() => rateLimitAPI.reset(type), '重置失败');
    if (result.status === 'ok') {
      successToast(type === 'all' ? '所有限流器已重置' : `${type.toUpperCase()} 限流器已重置`);
    } else {
      errorToast(result.message);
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

        <RateLimitGroup
          title="全局限流"
          toggleLabel="启用全局限流"
          icon={<Gauge className="w-5 h-5 text-primary-400" />}
          enabled={config.GlobalEnabled}
          onEnabledChange={(v) => setConfig({ ...config, GlobalEnabled: v })}
          rate={config.GlobalRate}
          onRateChange={(v) => setConfig({ ...config, GlobalRate: v })}
          burst={config.GlobalBurst}
          onBurstChange={(v) => setConfig({ ...config, GlobalBurst: v })}
        />

        <RateLimitGroup
          title="IP 限流"
          toggleLabel="启用IP限流"
          enabled={config.IPEnabled}
          onEnabledChange={(v) => setConfig({ ...config, IPEnabled: v })}
          rate={config.IPRate}
          onRateChange={(v) => setConfig({ ...config, IPRate: v })}
          burst={config.IPBurst}
          onBurstChange={(v) => setConfig({ ...config, IPBurst: v })}
        />

        <RateLimitGroup
          title="用户限流"
          toggleLabel="启用用户限流"
          enabled={config.UserEnabled}
          onEnabledChange={(v) => setConfig({ ...config, UserEnabled: v })}
          rate={config.UserRate}
          onRateChange={(v) => setConfig({ ...config, UserRate: v })}
          burst={config.UserBurst}
          onBurstChange={(v) => setConfig({ ...config, UserBurst: v })}
        />

        <RateLimitGroup
          title="认证接口限流"
          toggleLabel="启用认证限流"
          enabled={config.AuthEnabled}
          onEnabledChange={(v) => setConfig({ ...config, AuthEnabled: v })}
          rate={config.AuthRate}
          onRateChange={(v) => setConfig({ ...config, AuthRate: v })}
          burst={config.AuthBurst}
          onBurstChange={(v) => setConfig({ ...config, AuthBurst: v })}
        />

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <Shield className="w-5 h-5 text-primary-400" />
            IP 白名单
          </h2>
          <WhitelistEditor
            values={config.WhitelistIPs}
            onAdd={(v) => addToWhitelist('WhitelistIPs', v, 'IP 地址')}
            onRemove={(v) => removeFromWhitelist('WhitelistIPs', v)}
            placeholder="输入 IP 地址或网段 (如 192.168.1.0/24)"
            emptyText="暂无白名单 IP"
          />
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <User className="w-5 h-5 text-primary-400" />
            用户白名单
          </h2>
          <WhitelistEditor
            values={config.WhitelistUsers}
            onAdd={(v) => addToWhitelist('WhitelistUsers', v, '用户名')}
            onRemove={(v) => removeFromWhitelist('WhitelistUsers', v)}
            placeholder="输入用户名"
            emptyText="暂无白名单用户"
          />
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

/** 单组限流配置卡片（全局限流 / IP 限流 / 用户限流 / 认证限流的骨架完全一致）。 */
function RateLimitGroup({
  title,
  toggleLabel,
  icon,
  enabled,
  onEnabledChange,
  rate,
  onRateChange,
  burst,
  onBurstChange,
}: {
  title: string;
  toggleLabel: string;
  icon?: React.ReactNode;
  enabled: boolean;
  onEnabledChange: (value: boolean) => void;
  rate: number;
  onRateChange: (value: number) => void;
  burst: number;
  onBurstChange: (value: number) => void;
}) {
  return (
    <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
      <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
        {icon}
        {title}
      </h2>
      <div className="space-y-4">
        <Toggle checked={enabled} onChange={onEnabledChange} label={toggleLabel} />
        <div className="grid grid-cols-2 gap-4">
          <Input
            label="每秒请求数"
            type="number"
            value={rate}
            onChange={(e) => onRateChange(Number(e.target.value))}
          />
          <Input
            label="突发请求数"
            type="number"
            value={burst}
            onChange={(e) => onBurstChange(Number(e.target.value))}
          />
        </div>
      </div>
    </div>
  );
}
