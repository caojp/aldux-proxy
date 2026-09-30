import { useCallback, useEffect, useState } from 'react';
import { CheckCircle, Loader2, LogOut, Monitor, Trash2 } from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { DataTable, type Column } from '@/components/DataTable';
import { Pagination } from '@/components/Pagination';
import { sessionAPI } from '@/api/client';
import { useListData } from '@/hooks/useApi';
import { runApi } from '@/lib/api';
import { errorToast, successToast } from '@/components/Toast';
import { useAuthStore } from '@/stores/useAuthStore';
import type { UserSession } from '@/types';

const PAGE_SIZE = 20;

/** 由 UserAgent 粗解析出浏览器与系统名。 */
function getDeviceInfo(userAgent: string): { browser: string; os: string } {
  let browser = '未知浏览器';
  let os = '未知系统';

  if (userAgent.includes('Chrome')) browser = 'Chrome';
  else if (userAgent.includes('Firefox')) browser = 'Firefox';
  else if (userAgent.includes('Safari')) browser = 'Safari';
  else if (userAgent.includes('Edge')) browser = 'Edge';

  if (userAgent.includes('Windows')) os = 'Windows';
  else if (userAgent.includes('Mac')) os = 'macOS';
  else if (userAgent.includes('Linux')) os = 'Linux';
  else if (userAgent.includes('Android')) os = 'Android';
  else if (userAgent.includes('iPhone') || userAgent.includes('iPad')) os = 'iOS';

  return { browser, os };
}

function formatDate(dateStr: string): string {
  return new Date(dateStr).toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function Sessions() {
  const { user } = useAuthStore();
  const isAdmin = user?.role === 'admin';

  const [viewMode, setViewMode] = useState<'my' | 'all'>('my');
  const [mySessions, setMySessions] = useState<UserSession[]>([]);
  const [myLoading, setMyLoading] = useState(true);
  const [revokingId, setRevokingId] = useState<number | null>(null);

  // "我的会话"接口不分页，返回完整数组，因此单独用一个轻量 loader
  const loadMySessions = useCallback(async () => {
    setMyLoading(true);
    const result = await runApi(() => sessionAPI.getMySessions(), '加载会话列表失败');
    if (result.status === 'ok') {
      setMySessions(result.data ?? []);
    } else {
      errorToast(result.message);
    }
    setMyLoading(false);
  }, []);

  // "所有会话"是分页接口：仅在管理员切到该视图时才拉取（enabled 同时作为翻页开关）
  const allList = useListData<UserSession>(
    (page, pageSize) => sessionAPI.listAllSessions(page, pageSize),
    { pageSize: PAGE_SIZE, enabled: viewMode === 'all' },
  );

  useEffect(() => {
    if (viewMode === 'my') void loadMySessions();
  }, [viewMode, loadMySessions]);

  const isMy = viewMode === 'my';
  const sessions = isMy ? mySessions : allList.items;
  const loading = isMy ? myLoading : allList.loading;

  const refresh = () => {
    if (isMy) void loadMySessions();
    else void allList.reload();
  };

  const handleRevokeSession = async (sessionId: number) => {
    if (!confirm('确定要撤销此会话吗？该设备将被强制登出。')) return;

    setRevokingId(sessionId);
    try {
      const result = await runApi(() => sessionAPI.revokeSession(sessionId), '撤销失败');
      if (result.status === 'ok') {
        successToast('会话已撤销');
        refresh();
      } else {
        errorToast(result.message);
      }
    } finally {
      setRevokingId(null);
    }
  };

  const handleRevokeAllSessions = async () => {
    if (!confirm('确定要撤销所有会话吗？您将被强制登出。')) return;

    const result = await runApi(() => sessionAPI.revokeAllSessions(), '撤销失败');
    if (result.status === 'ok') {
      successToast('所有会话已撤销');
      // 触发登出
      window.dispatchEvent(new CustomEvent('auth:logout'));
    } else {
      errorToast(result.message);
    }
  };

  const columns: Column<UserSession>[] = [
    {
      header: '设备信息',
      render: (session) => {
        const { browser, os } = getDeviceInfo(session.user_agent);
        return (
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-lg bg-dark-700 flex items-center justify-center">
              <Monitor className="w-5 h-5 text-dark-400" />
            </div>
            <div>
              <p className="text-sm font-medium text-white">{os}</p>
              <p className="text-xs text-dark-400">{browser}</p>
            </div>
          </div>
        );
      },
    },
    {
      header: 'IP 地址',
      render: (session) => (
        <span className="text-sm text-dark-300">{session.ip_address || '未知'}</span>
      ),
    },
    // 仅在"所有会话"视图展示用户名
    ...(isMy
      ? []
      : [
          {
            header: '用户名',
            render: (session: UserSession) => (
              <span className="text-sm text-dark-300">{session.username}</span>
            ),
          },
        ]),
    {
      header: '最后活跃',
      render: (session) => (
        <span className="text-sm text-dark-300">{formatDate(session.last_active)}</span>
      ),
    },
    {
      header: '过期时间',
      render: (session) => (
        <span className="text-sm text-dark-300">{formatDate(session.expires_at)}</span>
      ),
    },
    {
      header: '操作',
      align: 'right',
      render: (session) => (
        <button
          onClick={() => handleRevokeSession(session.id)}
          disabled={revokingId === session.id}
          className="p-2 text-red-400 hover:bg-red-500/10 rounded-lg transition-colors disabled:opacity-50"
          title="撤销会话"
        >
          {revokingId === session.id ? (
            <Loader2 className="w-4 h-4 animate-spin" />
          ) : (
            <Trash2 className="w-4 h-4" />
          )}
        </button>
      ),
    },
  ];

  return (
    <Layout>
      <div className="space-y-6">
        {/* 头部 */}
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-lg bg-primary-500/20 flex items-center justify-center">
              <Monitor className="w-5 h-5 text-primary-500" />
            </div>
            <div>
              <h1 className="text-xl font-bold text-white">会话管理</h1>
              <p className="text-sm text-dark-400">管理您的登录会话和活动设备</p>
            </div>
          </div>

          <div className="flex items-center gap-3">
            {/* 视图切换 - 仅管理员可查看所有会话 */}
            {isAdmin && (
              <div className="flex bg-dark-800 rounded-lg p-1">
                <ViewModeButton active={isMy} onClick={() => setViewMode('my')}>
                  我的会话
                </ViewModeButton>
                <ViewModeButton active={!isMy} onClick={() => setViewMode('all')}>
                  所有会话
                </ViewModeButton>
              </div>
            )}

            {isMy && (
              <button
                onClick={handleRevokeAllSessions}
                className="flex items-center gap-2 px-4 py-2 bg-red-500 hover:bg-red-600 text-white rounded-lg transition-colors"
              >
                <LogOut className="w-4 h-4" />
                撤销所有
              </button>
            )}
          </div>
        </div>

        {/* 统计卡片 */}
        {isMy && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
              <div className="flex items-center justify-between">
                <div>
                  <p className="text-dark-400 text-sm">活动会话</p>
                  <p className="text-2xl font-bold text-white mt-1">{mySessions.length}</p>
                </div>
                <div className="w-12 h-12 rounded-lg bg-green-500/20 flex items-center justify-center">
                  <CheckCircle className="w-6 h-6 text-green-500" />
                </div>
              </div>
            </div>
          </div>
        )}

        {/* 会话列表 */}
        <div className="space-y-4">
          <h2 className="text-sm font-semibold text-white">
            {isMy ? '我的登录会话' : '所有用户会话'}
          </h2>

          <DataTable
            columns={columns}
            rows={sessions}
            rowKey={(session) => session.id}
            loading={loading}
            emptyText="暂无会话记录"
          />

          {!isMy && (
            <Pagination
              page={allList.page}
              totalPages={allList.totalPages}
              total={allList.total}
              unit="会话"
              onPageChange={allList.setPage}
            />
          )}
        </div>
      </div>
    </Layout>
  );
}

/** 视图切换按钮（此前两个按钮的 className 表达式重复了一份）。 */
function ViewModeButton({
  active,
  onClick,
  children,
}: {
  active: boolean;
  onClick: () => void;
  children: React.ReactNode;
}) {
  return (
    <button
      onClick={onClick}
      className={`px-4 py-2 rounded-md text-sm font-medium transition-colors ${
        active ? 'bg-primary-500 text-white' : 'text-dark-400 hover:text-white'
      }`}
    >
      {children}
    </button>
  );
}
