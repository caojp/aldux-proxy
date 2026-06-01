import { useState, useEffect } from 'react';
import { Search, Plus, Edit2, Trash2, RefreshCw, KeyRound, UserX } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Modal, ModalFooter } from '@/components/Modal';
import { Input } from '@/components/Input';
import { Select } from '@/components/Input';
import { userAPI } from '@/api/client';
import { successToast, errorToast, warningToast, infoToast } from '@/components/Toast';
import type { User } from '@/types';

interface UserFormData {
  username: string;
  password: string;
  traffic_total: number;
  expire_days: number;
  enabled: boolean;
}

const defaultFormData: UserFormData = {
  username: '',
  password: '',
  traffic_total: 100,
  expire_days: 30,
  enabled: true,
};

export function Users() {
  const [search, setSearch] = useState('');
  const [users, setUsers] = useState<User[]>([]);
  const [loading, setLoading] = useState(true);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [addModalOpen, setAddModalOpen] = useState(false);
  const [editModalOpen, setEditModalOpen] = useState(false);
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [selectedUser, setSelectedUser] = useState<User | null>(null);
  const [formData, setFormData] = useState<UserFormData>(defaultFormData);
  const [submitting, setSubmitting] = useState(false);
  const [kicking, setKicking] = useState<string | null>(null);

  const fetchUsers = async () => {
    try {
      setLoading(true);
      const response = await userAPI.list(page, 20);
      if (response.success && response.data) {
        const data = response.data as any;
        setUsers(data.items || []);
        setTotal(data.total || 0);
      } else {
        errorToast(response.message || '获取用户列表失败');
      }
    } catch (error) {
      console.error('Fetch users error:', error);
      errorToast('获取用户列表失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchUsers();
  }, [page]);

  const handleAddUser = async () => {
    if (!formData.username || !formData.password) {
      warningToast('请填写用户名和密码');
      return;
    }
    try {
      setSubmitting(true);
      const response = await userAPI.create({
        username: formData.username,
        password: formData.password,
        traffic_total: formData.traffic_total,
        expire_days: formData.expire_days,
      });
      if (response.success) {
        successToast('用户创建成功');
        setAddModalOpen(false);
        setFormData(defaultFormData);
        fetchUsers();
      } else {
        errorToast(response.message || '创建用户失败');
      }
    } catch (error) {
      console.error('Create user error:', error);
      errorToast('创建用户失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleUpdateUser = async () => {
    if (!selectedUser) return;
    try {
      setSubmitting(true);
      const response = await userAPI.update(selectedUser.id, {
        traffic_total: formData.traffic_total,
        enabled: formData.enabled,
        expire_days: formData.expire_days,
      });
      if (response.success) {
        successToast('用户更新成功');
        setEditModalOpen(false);
        setSelectedUser(null);
        fetchUsers();
      } else {
        errorToast(response.message || '更新用户失败');
      }
    } catch (error) {
      console.error('Update user error:', error);
      errorToast('更新用户失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeleteUser = async () => {
    if (!selectedUser) return;
    try {
      setSubmitting(true);
      const response = await userAPI.delete(selectedUser.id);
      if (response.success) {
        successToast('用户删除成功');
        setDeleteModalOpen(false);
        setSelectedUser(null);
        fetchUsers();
      } else {
        errorToast(response.message || '删除用户失败');
      }
    } catch (error) {
      console.error('Delete user error:', error);
      errorToast('删除用户失败');
    } finally {
      setSubmitting(false);
    }
  };

  const handleResetPassword = async (user: User) => {
    infoToast('重置密码功能开发中');
  };

  const handleKickUser = async (user: User) => {
    try {
      setKicking(user.username);
      const response = await userAPI.kickUser(user.username, '管理员操作');
      if (response.success) {
        successToast(`已踢出 ${response.data?.kicked_connections || 0} 个连接`);
      } else {
        errorToast(response.message || '踢出用户失败');
      }
    } catch (error) {
      console.error('Kick user error:', error);
      errorToast('踢出用户失败');
    } finally {
      setKicking(null);
    }
  };

  const openEditModal = (user: User) => {
    setSelectedUser(user);
    setFormData({
      username: user.username,
      password: '',
      traffic_total: Number(user.traffic_total) || 100,
      expire_days: 30,
      enabled: user.enabled,
    });
    setEditModalOpen(true);
  };

  const openDeleteModal = (user: User) => {
    setSelectedUser(user);
    setDeleteModalOpen(true);
  };

  const filteredUsers = users.filter((user) =>
    user.username.toLowerCase().includes(search.toLowerCase())
  );

  const getTrafficPercent = (used: number, total: number) => {
    return Math.min((used / total) * 100, 100);
  };

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">用户管理</h1>
            <p className="text-dark-400 mt-1">管理系统用户和流量配额</p>
          </div>
          <div className="flex items-center gap-3">
            <Button variant="secondary" size="sm" onClick={fetchUsers}>
              <RefreshCw className="w-4 h-4" />
              刷新
            </Button>
            <Button
              size="sm"
              onClick={() => {
                setFormData(defaultFormData);
                setAddModalOpen(true);
              }}
            >
              <Plus className="w-4 h-4" />
              添加用户
            </Button>
          </div>
        </div>

        <div className="flex items-center gap-4">
          <div className="relative flex-1 max-w-md">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-dark-400" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="搜索用户名..."
              className="w-full pl-10 pr-4 py-2 bg-dark-800 border border-dark-700 rounded-lg text-white placeholder-dark-500 focus:outline-none focus:border-primary-500"
            />
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl border border-dark-700 overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="border-b border-dark-700">
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">用户名</th>
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">已用流量</th>
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">状态</th>
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">创建时间</th>
                  <th className="px-6 py-4 text-right text-sm font-medium text-dark-400">操作</th>
                </tr>
              </thead>
              <tbody>
                {loading ? (
                  <tr>
                    <td colSpan={5} className="px-6 py-12 text-center text-dark-400">
                      加载中...
                    </td>
                  </tr>
                ) : filteredUsers.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-6 py-12 text-center text-dark-400">
                      暂无用户数据
                    </td>
                  </tr>
                ) : (
                  filteredUsers.map((user) => (
                    <tr key={user.id} className="border-b border-dark-700/50 hover:bg-dark-700/30 transition-colors">
                      <td className="px-6 py-4">
                        <span className="font-medium text-white">{user.username}</span>
                      </td>
                      <td className="px-6 py-4">
                        <div className="flex items-center gap-3">
                          <div className="w-24 h-2 bg-dark-700 rounded-full overflow-hidden">
                            <div
                              className="h-full bg-primary-500 rounded-full"
                              style={{ width: `${getTrafficPercent(Number(user.traffic_used), Number(user.traffic_total))}%` }}
                            />
                          </div>
                          <span className="text-dark-300 text-sm">
                            {Number(user.traffic_used).toFixed(2)} / {Number(user.traffic_total)} GB
                          </span>
                        </div>
                      </td>
                      <td className="px-6 py-4">
                        <span className={`inline-flex px-2.5 py-1 text-xs font-medium rounded-full ${
                          user.enabled
                            ? 'bg-emerald-500/10 text-emerald-400'
                            : 'bg-red-500/10 text-red-400'
                        }`}>
                          {user.enabled ? '启用' : '禁用'}
                        </span>
                      </td>
                      <td className="px-6 py-4 text-dark-300">
                        {typeof user.created_at === 'string'
                          ? user.created_at.split('T')[0]
                          : new Date(user.created_at).toLocaleDateString()}
                      </td>
                      <td className="px-6 py-4">
                        <div className="flex items-center justify-end gap-1">
                          <button
                            onClick={() => openEditModal(user)}
                            className="p-2 text-dark-400 hover:text-primary-400 hover:bg-dark-700 rounded-lg transition-colors"
                            title="编辑"
                          >
                            <Edit2 className="w-4 h-4" />
                          </button>
                          <button
                            onClick={() => handleResetPassword(user)}
                            className="p-2 text-dark-400 hover:text-amber-400 hover:bg-dark-700 rounded-lg transition-colors"
                            title="重置密码"
                          >
                            <KeyRound className="w-4 h-4" />
                          </button>
                          <button
                            onClick={() => handleKickUser(user)}
                            disabled={kicking === user.username}
                            className="p-2 text-dark-400 hover:text-purple-400 hover:bg-dark-700 rounded-lg transition-colors disabled:opacity-50"
                            title="踢出用户"
                          >
                            <UserX className="w-4 h-4" />
                          </button>
                          <button
                            onClick={() => openDeleteModal(user)}
                            className="p-2 text-dark-400 hover:text-red-400 hover:bg-dark-700 rounded-lg transition-colors"
                            title="删除"
                          >
                            <Trash2 className="w-4 h-4" />
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>

        {total > 0 && (
          <div className="flex items-center justify-between">
            <p className="text-dark-400 text-sm">共 {total} 个用户</p>
            <div className="flex items-center gap-2">
              <Button variant="secondary" size="sm" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                上一页
              </Button>
              <span className="text-dark-400 text-sm">第 {page} 页</span>
              <Button variant="secondary" size="sm" disabled={page * 20 >= total} onClick={() => setPage((p) => p + 1)}>
                下一页
              </Button>
            </div>
          </div>
        )}
      </div>

      <Modal isOpen={addModalOpen} onClose={() => setAddModalOpen(false)} title="添加用户" size="md">
        <div className="space-y-4">
          <Input
            label="用户名"
            value={formData.username}
            onChange={(e) => setFormData({ ...formData, username: e.target.value })}
            placeholder="请输入用户名"
          />
          <Input
            label="密码"
            type="password"
            value={formData.password}
            onChange={(e) => setFormData({ ...formData, password: e.target.value })}
            placeholder="请输入密码"
          />
          <Input
            label="流量配额 (GB)"
            type="number"
            value={formData.traffic_total}
            onChange={(e) => setFormData({ ...formData, traffic_total: Number(e.target.value) })}
            placeholder="请输入流量配额"
          />
          <Input
            label="有效期 (天)"
            type="number"
            value={formData.expire_days}
            onChange={(e) => setFormData({ ...formData, expire_days: Number(e.target.value) })}
            placeholder="请输入有效期"
          />
        </div>
        <ModalFooter>
          <Button variant="secondary" onClick={() => setAddModalOpen(false)}>取消</Button>
          <Button onClick={handleAddUser} loading={submitting}>创建</Button>
        </ModalFooter>
      </Modal>

      <Modal isOpen={editModalOpen} onClose={() => setEditModalOpen(false)} title="编辑用户" size="md">
        <div className="space-y-4">
          <Input label="用户名" value={formData.username} disabled />
          <Input
            label="流量配额 (GB)"
            type="number"
            value={formData.traffic_total}
            onChange={(e) => setFormData({ ...formData, traffic_total: Number(e.target.value) })}
            placeholder="请输入流量配额"
          />
          <Input
            label="有效期 (天)"
            type="number"
            value={formData.expire_days}
            onChange={(e) => setFormData({ ...formData, expire_days: Number(e.target.value) })}
            placeholder="请输入有效期"
          />
          <Select
            label="状态"
            value={formData.enabled ? 'true' : 'false'}
            onChange={(e) => setFormData({ ...formData, enabled: e.target.value === 'true' })}
            options={[
              { value: 'true', label: '启用' },
              { value: 'false', label: '禁用' },
            ]}
          />
        </div>
        <ModalFooter>
          <Button variant="secondary" onClick={() => setEditModalOpen(false)}>取消</Button>
          <Button onClick={handleUpdateUser} loading={submitting}>保存</Button>
        </ModalFooter>
      </Modal>

      <Modal isOpen={deleteModalOpen} onClose={() => setDeleteModalOpen(false)} title="确认删除" size="sm">
        <p className="text-dark-300">
          确定要删除用户 <span className="text-white font-medium">{selectedUser?.username}</span> 吗？
        </p>
        <p className="text-dark-400 text-sm mt-2">此操作不可撤销</p>
        <ModalFooter>
          <Button variant="secondary" onClick={() => setDeleteModalOpen(false)}>取消</Button>
          <Button variant="danger" onClick={handleDeleteUser} loading={submitting}>删除</Button>
        </ModalFooter>
      </Modal>
    </Layout>
  );
}
