import { useState } from 'react';
import { Search, Plus, Edit2, Trash2, RefreshCw, KeyRound, UserX } from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { DataTable, type Column } from '@/components/DataTable';
import { Modal, ModalFooter } from '@/components/Modal';
import { Input, Select } from '@/components/Input';
import { Pagination } from '@/components/Pagination';
import { EnabledPill } from '@/components/StatusPill';
import { userAPI, type CreateUserData, type UpdateUserData } from '@/api/client';
import { useAsyncAction, useListData } from '@/hooks/useApi';
import { errorToast, successToast, warningToast } from '@/components/Toast';
import { runApi } from '@/lib/api';
import { formatBytes } from '@/lib/utils';
import type { User } from '@/types';

const PAGE_SIZE = 20;

interface UserFormData {
  username: string;
  password: string;
  role: string;
  traffic_total: number;
  expire_days: number;
  enabled: boolean;
}

const defaultFormData: UserFormData = {
  username: '',
  password: '',
  role: 'user',
  traffic_total: 100,
  expire_days: 30,
  enabled: true,
};

/** 已用流量占比（0-100）。 */
function trafficPercent(used: number, total: number): number {
  if (!total) return 0;
  return Math.min((used / total) * 100, 100);
}

function formatDate(value: string | undefined): string {
  if (!value) return '-';
  return typeof value === 'string' ? value.split('T')[0] : new Date(value).toLocaleDateString();
}

export function Users() {
  const [search, setSearch] = useState('');
  const [addModalOpen, setAddModalOpen] = useState(false);
  const [editModalOpen, setEditModalOpen] = useState(false);
  const [deleteModalOpen, setDeleteModalOpen] = useState(false);
  const [resetModalOpen, setResetModalOpen] = useState(false);
  const [resetPassword, setResetPassword] = useState('');
  const [resetPassword2, setResetPassword2] = useState('');
  const [selectedUser, setSelectedUser] = useState<User | null>(null);
  const [formData, setFormData] = useState<UserFormData>(defaultFormData);
  const [kicking, setKicking] = useState<string | null>(null);

  const list = useListData<User>((page, pageSize) => userAPI.list(page, pageSize), {
    pageSize: PAGE_SIZE,
  });
  const action = useAsyncAction();

  // ---------- 写操作 ----------

  const handleAddUser = async () => {
    if (!formData.username || !formData.password) {
      warningToast('请填写用户名和密码');
      return;
    }
    const payload: CreateUserData = {
      username: formData.username,
      password: formData.password,
      role: formData.role,
      traffic_total: formData.traffic_total,
      expire_days: formData.expire_days,
    };
    const result = await action.runApiCall(() => userAPI.create(payload), {
      successMessage: '用户创建成功',
      errorMessage: '创建用户失败',
    });
    if (result.status === 'ok') {
      setAddModalOpen(false);
      setFormData(defaultFormData);
      list.reloadFromStart();
    }
  };

  const handleUpdateUser = async () => {
    if (!selectedUser) return;
    const payload: UpdateUserData = {
      traffic_total: formData.traffic_total,
      enabled: formData.enabled,
      expire_days: formData.expire_days,
      role: formData.role,
    };
    const result = await action.runApiCall(() => userAPI.update(selectedUser.id, payload), {
      successMessage: '用户更新成功',
      errorMessage: '更新用户失败',
    });
    if (result.status === 'ok') {
      setEditModalOpen(false);
      setSelectedUser(null);
      list.reload();
    }
  };

  const handleDeleteUser = async () => {
    if (!selectedUser) return;
    const result = await action.runApiCall(() => userAPI.delete(selectedUser.id), {
      successMessage: '用户删除成功',
      errorMessage: '删除用户失败',
    });
    if (result.status === 'ok') {
      setDeleteModalOpen(false);
      setSelectedUser(null);
      list.reloadFromStart();
    }
  };

  const openResetModal = (user: User) => {
    setSelectedUser(user);
    setResetPassword('');
    setResetPassword2('');
    setResetModalOpen(true);
  };

  const handleResetPassword = async () => {
    if (!selectedUser) return;
    if (resetPassword.length < 8) {
      warningToast('密码长度至少 8 位');
      return;
    }
    if (resetPassword !== resetPassword2) {
      warningToast('两次输入的密码不一致');
      return;
    }
    const result = await action.runApiCall(
      () => userAPI.update(selectedUser.id, { password: resetPassword }),
      {
        successMessage: `已重置 ${selectedUser.username} 的密码`,
        errorMessage: '重置密码失败',
      },
    );
    if (result.status === 'ok') {
      setResetModalOpen(false);
      setSelectedUser(null);
    }
  };

  // 踢出用独立的 loading（不复用 action.loading，避免弹窗按钮同时转圈）
  const handleKickUser = async (user: User) => {
    setKicking(user.username);
    try {
      const result = await runApi(
        () => userAPI.kickUser(user.username, '管理员操作'),
        '踢出用户失败',
      );
      if (result.status === 'ok') {
        successToast(`已踢出 ${result.data?.kicked_connections || 0} 个连接`);
      } else {
        errorToast(result.message);
      }
    } finally {
      setKicking(null);
    }
  };

  // ---------- 交互 ----------

  const openEditModal = (user: User) => {
    setSelectedUser(user);
    setFormData({
      username: user.username,
      password: '',
      role: user.role || 'user',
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

  const keyword = search.toLowerCase();
  const filteredUsers = list.items.filter((user) => user.username.toLowerCase().includes(keyword));

  // ---------- 表格列 ----------

  const columns: Column<User>[] = [
    {
      header: '用户名',
      render: (user) => <span className="font-medium text-white">{user.username}</span>,
    },
    {
      header: '类型',
      render: (user) => {
        const role = user.role || 'user';
        const label = role === 'admin' ? '管理员' : role === 'viewer' ? '只读' : '普通用户';
        const cls =
          role === 'admin'
            ? 'bg-primary-500/15 text-primary-400 border-primary-500/30'
            : 'bg-dark-700 text-dark-300 border-dark-600';
        return (
          <span className={`inline-flex items-center px-2 py-0.5 rounded-full text-xs border ${cls}`}>
            {label}
          </span>
        );
      },
    },
    {
      header: '已用流量',
      render: (user) => (
        <div className="flex items-center gap-3">
          <div className="w-24 h-2 bg-dark-700 rounded-full overflow-hidden">
            <div
              className="h-full bg-primary-500 rounded-full"
              style={{
                width: `${trafficPercent(Number(user.traffic_used), Number(user.traffic_total) * 1024 * 1024 * 1024)}%`,
              }}
            />
          </div>
          <span className="text-dark-300 text-sm">
            {formatBytes(Number(user.traffic_used))} / {Number(user.traffic_total)} GB
          </span>
        </div>
      ),
    },
    { header: '状态', render: (user) => <EnabledPill enabled={user.enabled} /> },
    { header: '创建时间', render: (user) => <span className="text-dark-300">{formatDate(user.created_at)}</span> },
    {
      header: '操作',
      align: 'right',
      render: (user) => (
        <div className="flex items-center justify-end gap-1">
          <RowAction title="编辑" hover="hover:text-primary-400" onClick={() => openEditModal(user)}>
            <Edit2 className="w-4 h-4" />
          </RowAction>
          <RowAction
            title="重置密码"
            hover="hover:text-amber-400"
            onClick={() => openResetModal(user)}
          >
            <KeyRound className="w-4 h-4" />
          </RowAction>
          <RowAction
            title="踢出用户"
            hover="hover:text-purple-400"
            disabled={kicking === user.username}
            onClick={() => handleKickUser(user)}
          >
            <UserX className="w-4 h-4" />
          </RowAction>
          <RowAction title="删除" hover="hover:text-red-400" onClick={() => openDeleteModal(user)}>
            <Trash2 className="w-4 h-4" />
          </RowAction>
        </div>
      ),
    },
  ];

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">用户管理</h1>
            <p className="text-dark-400 mt-1">管理系统用户和流量配额</p>
          </div>
          <div className="flex items-center gap-3">
            <Button variant="secondary" size="sm" onClick={() => list.reload()}>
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

        <DataTable
          columns={columns}
          rows={filteredUsers}
          rowKey={(user) => user.id}
          loading={list.loading}
          emptyText="暂无用户数据"
        />

        <Pagination
          page={list.page}
          totalPages={list.totalPages}
          total={list.total}
          unit="用户"
          onPageChange={list.setPage}
        />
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
          <Select
            label="用户类型"
            value={formData.role}
            onChange={(e) => setFormData({ ...formData, role: e.target.value })}
            options={[
              { value: 'user', label: '普通用户（仅客户端）' },
              { value: 'admin', label: '管理员（可登录管理端）' },
            ]}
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
          <Button variant="secondary" onClick={() => setAddModalOpen(false)}>
            取消
          </Button>
          <Button onClick={handleAddUser} loading={action.loading}>
            创建
          </Button>
        </ModalFooter>
      </Modal>

      <Modal isOpen={editModalOpen} onClose={() => setEditModalOpen(false)} title="编辑用户" size="md">
        <div className="space-y-4">
          <Input label="用户名" value={formData.username} disabled />
          <Select
            label="用户类型"
            value={formData.role}
            onChange={(e) => setFormData({ ...formData, role: e.target.value })}
            options={[
              { value: 'user', label: '普通用户（仅客户端）' },
              { value: 'admin', label: '管理员（可登录管理端）' },
            ]}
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
          <Button variant="secondary" onClick={() => setEditModalOpen(false)}>
            取消
          </Button>
          <Button onClick={handleUpdateUser} loading={action.loading}>
            保存
          </Button>
        </ModalFooter>
      </Modal>

      <Modal isOpen={deleteModalOpen} onClose={() => setDeleteModalOpen(false)} title="确认删除" size="sm">
        <p className="text-dark-300">
          确定要删除用户 <span className="text-white font-medium">{selectedUser?.username}</span> 吗？
        </p>
        <p className="text-dark-400 text-sm mt-2">此操作不可撤销</p>
        <ModalFooter>
          <Button variant="secondary" onClick={() => setDeleteModalOpen(false)}>
            取消
          </Button>
          <Button variant="danger" onClick={handleDeleteUser} loading={action.loading}>
            删除
          </Button>
        </ModalFooter>
      </Modal>

      <Modal
        isOpen={resetModalOpen}
        onClose={() => setResetModalOpen(false)}
        title={`重置密码 - ${selectedUser?.username ?? ''}`}
        size="md"
      >
        <div className="space-y-4">
          <Input
            label="新密码"
            type="password"
            value={resetPassword}
            onChange={(e) => setResetPassword(e.target.value)}
            placeholder="至少 8 位，建议包含字母和数字"
          />
          <Input
            label="确认新密码"
            type="password"
            value={resetPassword2}
            onChange={(e) => setResetPassword2(e.target.value)}
            placeholder="再次输入新密码"
          />
          <p className="text-xs text-amber-400/80">
            重置后该用户将使用新密码登录（桌面客户端与 Web 管理端通用）。
          </p>
        </div>
        <ModalFooter>
          <Button variant="secondary" onClick={() => setResetModalOpen(false)}>
            取消
          </Button>
          <Button onClick={handleResetPassword} loading={action.loading}>
            重置
          </Button>
        </ModalFooter>
      </Modal>
    </Layout>
  );
}

/** 表格行内的图标按钮（此前每个图标都重复一长串 className）。 */
function RowAction({
  title,
  hover,
  disabled,
  onClick,
  children,
}: {
  title: string;
  hover: string;
  disabled?: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      type="button"
      title={title}
      disabled={disabled}
      onClick={onClick}
      className={`p-2 text-dark-400 hover:bg-dark-700 rounded-lg transition-colors disabled:opacity-50 ${hover}`}
    >
      {children}
    </button>
  );
}
