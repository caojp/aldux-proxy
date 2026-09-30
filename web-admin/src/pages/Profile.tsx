import { useState, useEffect } from 'react';
import { User, Key, RefreshCw } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { PasswordInput } from '@/components/PasswordInput';
import { StatusPill } from '@/components/StatusPill';
import { useAuthStore } from '@/stores/useAuthStore';
import { userAPI } from '@/api/client';
import { useAsyncAction } from '@/hooks/useApi';
import { warningToast } from '@/components/Toast';
import { formatBytes } from '@/lib/utils';

/** 密码最短长度（与后端校验保持一致）。 */
const MIN_PASSWORD_LENGTH = 6;

export function Profile() {
  const { user, fetchUserProfile } = useAuthStore();
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');

  const refreshAction = useAsyncAction();
  const passwordAction = useAsyncAction();

  useEffect(() => {
    if (!user) {
      void fetchUserProfile();
    }
    // 仅在挂载时补拉一次用户信息；user / fetchUserProfile 变化不应重新触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleRefresh = async () => {
    await refreshAction.run(() => fetchUserProfile(), {
      successMessage: '个人信息已刷新',
      errorMessage: '刷新失败',
    });
  };

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!currentPassword || !newPassword || !confirmPassword) {
      warningToast('请填写所有密码字段');
      return;
    }

    if (newPassword !== confirmPassword) {
      warningToast('两次输入的新密码不一致');
      return;
    }

    if (newPassword.length < MIN_PASSWORD_LENGTH) {
      warningToast(`新密码长度不能少于${MIN_PASSWORD_LENGTH}位`);
      return;
    }

    const result = await passwordAction.runApiCall(
      () => userAPI.changePassword(currentPassword, newPassword),
      { successMessage: '密码修改成功！', errorMessage: '密码修改失败，请稍后重试' },
    );
    if (result.status === 'ok') {
      setCurrentPassword('');
      setNewPassword('');
      setConfirmPassword('');
    }
  };

  const formatDate = (timestamp: number | string | Date | undefined) => {
    if (!timestamp) return '-';
    const date = typeof timestamp === 'number'
      ? new Date(timestamp * 1000)
      : new Date(timestamp);
    return date.toLocaleString('zh-CN');
  };

  return (
    <Layout>
      <div className="space-y-6 max-w-2xl">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">个人中心</h1>
            <p className="text-dark-400 mt-1">管理您的账户信息</p>
          </div>
          <Button
            variant="secondary"
            size="sm"
            onClick={handleRefresh}
            loading={refreshAction.loading}
          >
            <RefreshCw className="w-4 h-4" />
            刷新
          </Button>
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <User className="w-5 h-5 text-primary-400" />
            账户信息
          </h2>
          {user ? (
            <div className="space-y-4">
              <div className="grid grid-cols-2 gap-4">
                <InfoField label="用户名">{user.username || '-'}</InfoField>
                <div>
                  <label className="block text-sm text-dark-400 mb-1">状态</label>
                  <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg">
                    <StatusPill tone={user.enabled ? 'success' : 'danger'}>
                      {user.enabled ? '正常' : '禁用'}
                    </StatusPill>
                  </div>
                </div>
              </div>
              <InfoField label="邮箱">{user.email || '-'}</InfoField>
              <div className="grid grid-cols-2 gap-4">
                <InfoField label="总流量">{formatBytes(user.traffic_total || 0)}</InfoField>
                <InfoField label="已用流量">{formatBytes(user.traffic_used || 0)}</InfoField>
              </div>
              <div className="grid grid-cols-2 gap-4">
                <InfoField label="创建时间" small>{formatDate(user.created_at)}</InfoField>
                <InfoField label="过期时间" small>{formatDate(user.expires_at)}</InfoField>
              </div>
            </div>
          ) : (
            <div className="py-8 text-center text-dark-400">
              加载中...
            </div>
          )}
        </div>

        <div className="bg-dark-800 rounded-xl p-6 border border-dark-700">
          <h2 className="text-lg font-semibold text-white mb-4 flex items-center gap-2">
            <Key className="w-5 h-5 text-primary-400" />
            修改密码
          </h2>
          <form onSubmit={handleChangePassword} className="space-y-4">
            <PasswordInput
              label="当前密码"
              value={currentPassword}
              onChange={(e) => setCurrentPassword(e.target.value)}
              placeholder="请输入当前密码"
            />
            <PasswordInput
              label="新密码"
              value={newPassword}
              onChange={(e) => setNewPassword(e.target.value)}
              placeholder={`请输入新密码（至少${MIN_PASSWORD_LENGTH}位）`}
            />
            <PasswordInput
              label="确认新密码"
              value={confirmPassword}
              onChange={(e) => setConfirmPassword(e.target.value)}
              placeholder="请再次输入新密码"
            />
            <Button
              type="submit"
              className="w-full"
              loading={passwordAction.loading}
            >
              修改密码
            </Button>
          </form>
        </div>
      </div>
    </Layout>
  );
}

/** 只读信息字段（此前 6 处重复了同一段 label + 灰底 div 结构）。 */
function InfoField({
  label,
  small,
  children,
}: {
  label: string;
  small?: boolean;
  children: React.ReactNode;
}) {
  return (
    <div>
      <label className="block text-sm text-dark-400 mb-1">{label}</label>
      <div
        className={`px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white ${
          small ? 'text-sm' : ''
        }`}
      >
        {children}
      </div>
    </div>
  );
}
