import { useState, useEffect } from 'react';
import { Layout } from '@/components/layout/Layout';
import { sessionAPI } from '@/api/client';
import type { UserSession } from '@/types';
import { Monitor, Trash2, LogOut, AlertCircle, CheckCircle, Loader2 } from 'lucide-react';
import { successToast, errorToast } from '@/components/Toast';
import { useAuthStore } from '@/stores/useAuthStore';

export function Sessions() {
  const { user } = useAuthStore();
  const isAdmin = user?.role === 'admin';
  const [sessions, setSessions] = useState<UserSession[]>([]);
  const [allSessions, setAllSessions] = useState<UserSession[]>([]);
  const [loading, setLoading] = useState(true);
  const [revokingId, setRevokingId] = useState<number | null>(null);
  const [viewMode, setViewMode] = useState<'my' | 'all'>(isAdmin ? 'my' : 'my');
  const [currentPage, setCurrentPage] = useState(1);
  const [totalPages, setTotalPages] = useState(1);
  const pageSize = 20;

  const fetchMySessions = async () => {
    try {
      setLoading(true);
      const response = await sessionAPI.getMySessions();
      if (response.success && response.data) {
        setSessions(response.data);
      }
    } catch (error) {
      errorToast('加载会话列表失败');
    } finally {
      setLoading(false);
    }
  };

  const fetchAllSessions = async (page: number) => {
    try {
      setLoading(true);
      const response = await sessionAPI.listAllSessions(page, pageSize);
      if (response.success && response.data) {
        setAllSessions(response.data.sessions || []);
        setTotalPages(Math.ceil((response.data.total || 0) / pageSize));
      }
    } catch (error) {
      errorToast('加载所有会话失败');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (viewMode === 'my') {
      fetchMySessions();
    } else {
      fetchAllSessions(currentPage);
    }
  }, [viewMode, currentPage]);

  const handleRevokeSession = async (sessionId: number) => {
    if (!confirm('确定要撤销此会话吗？该设备将被强制登出。')) {
      return;
    }

    try {
      setRevokingId(sessionId);
      const response = await sessionAPI.revokeSession(sessionId);
      if (response.success) {
        successToast('会话已撤销');
        if (viewMode === 'my') {
          fetchMySessions();
        } else {
          fetchAllSessions(currentPage);
        }
      } else {
        errorToast(response.message || '撤销失败');
      }
    } catch (error) {
      errorToast('撤销失败');
    } finally {
      setRevokingId(null);
    }
  };

  const handleRevokeAllSessions = async () => {
    if (!confirm('确定要撤销所有会话吗？您将被强制登出。')) {
      return;
    }

    try {
      const response = await sessionAPI.revokeAllSessions();
      if (response.success) {
        successToast('所有会话已撤销');
        // 触发登出
        window.dispatchEvent(new CustomEvent('auth:logout'));
      } else {
        errorToast(response.message || '撤销失败');
      }
    } catch (error) {
      errorToast('撤销失败');
    }
  };

  const formatDate = (dateStr: string) => {
    return new Date(dateStr).toLocaleString('zh-CN', {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    });
  };

  const getDeviceInfo = (userAgent: string) => {
    // 简单的UserAgent解析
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
  };

  const currentSessions = viewMode === 'my' ? sessions : allSessions;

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
                <button
                  onClick={() => setViewMode('my')}
                  className={`px-4 py-2 rounded-md text-sm font-medium transition-colors ${
                    viewMode === 'my'
                      ? 'bg-primary-500 text-white'
                      : 'text-dark-400 hover:text-white'
                  }`}
                >
                  我的会话
                </button>
                <button
                  onClick={() => setViewMode('all')}
                  className={`px-4 py-2 rounded-md text-sm font-medium transition-colors ${
                    viewMode === 'all'
                      ? 'bg-primary-500 text-white'
                      : 'text-dark-400 hover:text-white'
                  }`}
                >
                  所有会话
                </button>
              </div>
            )}

            {viewMode === 'my' && (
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
        {viewMode === 'my' && (
          <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
            <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
              <div className="flex items-center justify-between">
                <div>
                  <p className="text-dark-400 text-sm">活动会话</p>
                  <p className="text-2xl font-bold text-white mt-1">{sessions.length}</p>
                </div>
                <div className="w-12 h-12 rounded-lg bg-green-500/20 flex items-center justify-center">
                  <CheckCircle className="w-6 h-6 text-green-500" />
                </div>
              </div>
            </div>
          </div>
        )}

        {/* 会话列表 */}
        <div className="bg-dark-800 rounded-xl border border-dark-700 overflow-hidden">
          <div className="p-4 border-b border-dark-700">
            <h2 className="text-sm font-semibold text-white">
              {viewMode === 'my' ? '我的登录会话' : '所有用户会话'}
            </h2>
          </div>

          {loading ? (
            <div className="flex items-center justify-center py-12">
              <Loader2 className="w-8 h-8 text-primary-500 animate-spin" />
            </div>
          ) : currentSessions.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-12 text-center">
              <AlertCircle className="w-12 h-12 text-dark-500 mb-3" />
              <p className="text-dark-400">暂无会话记录</p>
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full">
                <thead>
                  <tr className="border-b border-dark-700">
                    <th className="text-left px-6 py-3 text-xs font-medium text-dark-400 uppercase tracking-wider">
                      设备信息
                    </th>
                    <th className="text-left px-6 py-3 text-xs font-medium text-dark-400 uppercase tracking-wider">
                      IP 地址
                    </th>
                    {viewMode === 'all' && (
                      <th className="text-left px-6 py-3 text-xs font-medium text-dark-400 uppercase tracking-wider">
                        用户名
                      </th>
                    )}
                    <th className="text-left px-6 py-3 text-xs font-medium text-dark-400 uppercase tracking-wider">
                      最后活跃
                    </th>
                    <th className="text-left px-6 py-3 text-xs font-medium text-dark-400 uppercase tracking-wider">
                      过期时间
                    </th>
                    <th className="text-right px-6 py-3 text-xs font-medium text-dark-400 uppercase tracking-wider">
                      操作
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-dark-700">
                  {currentSessions.map((session) => {
                    const { browser, os } = getDeviceInfo(session.user_agent);
                    return (
                      <tr key={session.id} className="hover:bg-dark-750 transition-colors">
                        <td className="px-6 py-4">
                          <div className="flex items-center gap-3">
                            <div className="w-10 h-10 rounded-lg bg-dark-700 flex items-center justify-center">
                              <Monitor className="w-5 h-5 text-dark-400" />
                            </div>
                            <div>
                              <p className="text-sm font-medium text-white">{os}</p>
                              <p className="text-xs text-dark-400">{browser}</p>
                            </div>
                          </div>
                        </td>
                        <td className="px-6 py-4">
                          <span className="text-sm text-dark-300">{session.ip_address || '未知'}</span>
                        </td>
                        {viewMode === 'all' && (
                          <td className="px-6 py-4">
                            <span className="text-sm text-dark-300">{session.username}</span>
                          </td>
                        )}
                        <td className="px-6 py-4">
                          <span className="text-sm text-dark-300">{formatDate(session.last_active)}</span>
                        </td>
                        <td className="px-6 py-4">
                          <span className="text-sm text-dark-300">{formatDate(session.expires_at)}</span>
                        </td>
                        <td className="px-6 py-4 text-right">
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
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}

          {/* 分页 */}
          {viewMode === 'all' && totalPages > 1 && (
            <div className="p-4 border-t border-dark-700 flex items-center justify-between">
              <p className="text-sm text-dark-400">
                第 {currentPage} / {totalPages} 页
              </p>
              <div className="flex gap-2">
                <button
                  onClick={() => setCurrentPage((p) => Math.max(1, p - 1))}
                  disabled={currentPage === 1}
                  className="px-3 py-1 bg-dark-700 hover:bg-dark-600 disabled:opacity-50 disabled:cursor-not-allowed rounded text-sm text-white transition-colors"
                >
                  上一页
                </button>
                <button
                  onClick={() => setCurrentPage((p) => Math.min(totalPages, p + 1))}
                  disabled={currentPage === totalPages}
                  className="px-3 py-1 bg-dark-700 hover:bg-dark-600 disabled:opacity-50 disabled:cursor-not-allowed rounded text-sm text-white transition-colors"
                >
                  下一页
                </button>
              </div>
            </div>
          )}
        </div>
      </div>
    </Layout>
  );
}
