import { useState, useEffect } from 'react';
import { User, Key, Eye, EyeOff, RefreshCw } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Input } from '@/components/Input';
import { useAuthStore } from '@/stores/useAuthStore';
import { userAPI } from '@/api/client';
import { successToast, errorToast, warningToast } from '@/components/Toast';
import { formatBytes } from '@/lib/utils';

export function Profile() {
  const { user, fetchUserProfile } = useAuthStore();
  const [currentPassword, setCurrentPassword] = useState('');
  const [newPassword, setNewPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showCurrentPassword, setShowCurrentPassword] = useState(false);
  const [showNewPassword, setShowNewPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  useEffect(() => {
    if (!user) {
      fetchUserProfile();
    }
  }, []);

  const handleRefresh = async () => {
    try {
      setRefreshing(true);
      await fetchUserProfile();
      successToast('个人信息已刷新');
    } catch (error) {
      errorToast('刷新失败');
    } finally {
      setRefreshing(false);
    }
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

    if (newPassword.length < 6) {
      warningToast('新密码长度不能少于6位');
      return;
    }

    try {
      setLoading(true);
      const response = await userAPI.changePassword(currentPassword, newPassword);
      if (response.success) {
        successToast('密码修改成功！');
        setCurrentPassword('');
        setNewPassword('');
        setConfirmPassword('');
      } else {
        errorToast(response.message || '密码修改失败');
      }
    } catch (error) {
      console.error('Change password error:', error);
      errorToast('密码修改失败，请稍后重试');
    } finally {
      setLoading(false);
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
          <Button variant="secondary" size="sm" onClick={handleRefresh} loading={refreshing}>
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
                <div>
                  <label className="block text-sm text-dark-400 mb-1">用户名</label>
                  <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white">
                    {user.username || '-'}
                  </div>
                </div>
                <div>
                  <label className="block text-sm text-dark-400 mb-1">状态</label>
                  <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg">
                    <span className={`inline-flex px-2 py-0.5 text-xs font-medium rounded-full ${
                      user.enabled 
                        ? 'bg-emerald-500/10 text-emerald-400' 
                        : 'bg-red-500/10 text-red-400'
                    }`}>
                      {user.enabled ? '正常' : '禁用'}
                    </span>
                  </div>
                </div>
              </div>
              <div>
                <label className="block text-sm text-dark-400 mb-1">邮箱</label>
                <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white">
                  {user.email || '-'}
                </div>
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm text-dark-400 mb-1">总流量</label>
                  <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white">
                    {formatBytes(user.traffic_total || 0)}
                  </div>
                </div>
                <div>
                  <label className="block text-sm text-dark-400 mb-1">已用流量</label>
                  <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white">
                    {formatBytes(user.traffic_used || 0)}
                  </div>
                </div>
              </div>
              <div className="grid grid-cols-2 gap-4">
                <div>
                  <label className="block text-sm text-dark-400 mb-1">创建时间</label>
                  <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white text-sm">
                    {formatDate(user.created_at)}
                  </div>
                </div>
                <div>
                  <label className="block text-sm text-dark-400 mb-1">过期时间</label>
                  <div className="px-4 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white text-sm">
                    {formatDate(user.expires_at)}
                  </div>
                </div>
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
            <div>
              <label className="block text-sm text-dark-400 mb-1">当前密码</label>
              <div className="relative">
                <Input
                  type={showCurrentPassword ? 'text' : 'password'}
                  value={currentPassword}
                  onChange={(e) => setCurrentPassword(e.target.value)}
                  placeholder="请输入当前密码"
                  className="pr-12"
                />
                <button
                  type="button"
                  onClick={() => setShowCurrentPassword(!showCurrentPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-dark-400 hover:text-dark-200"
                >
                  {showCurrentPassword ? <EyeOff className="w-5 h-5" /> : <Eye className="w-5 h-5" />}
                </button>
              </div>
            </div>
            <div>
              <label className="block text-sm text-dark-400 mb-1">新密码</label>
              <div className="relative">
                <Input
                  type={showNewPassword ? 'text' : 'password'}
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  placeholder="请输入新密码（至少6位）"
                  className="pr-12"
                />
                <button
                  type="button"
                  onClick={() => setShowNewPassword(!showNewPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-dark-400 hover:text-dark-200"
                >
                  {showNewPassword ? <EyeOff className="w-5 h-5" /> : <Eye className="w-5 h-5" />}
                </button>
              </div>
            </div>
            <div>
              <label className="block text-sm text-dark-400 mb-1">确认新密码</label>
              <div className="relative">
                <Input
                  type={showConfirmPassword ? 'text' : 'password'}
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  placeholder="请再次输入新密码"
                  className="pr-12"
                />
                <button
                  type="button"
                  onClick={() => setShowConfirmPassword(!showConfirmPassword)}
                  className="absolute right-3 top-1/2 -translate-y-1/2 text-dark-400 hover:text-dark-200"
                >
                  {showConfirmPassword ? <EyeOff className="w-5 h-5" /> : <Eye className="w-5 h-5" />}
                </button>
              </div>
            </div>
            <Button
              type="submit"
              className="w-full"
              loading={loading}
            >
              修改密码
            </Button>
          </form>
        </div>
      </div>
    </Layout>
  );
}
