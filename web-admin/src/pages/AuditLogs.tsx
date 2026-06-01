import { useState, useEffect } from 'react';
import { FileText, Search, Filter, RefreshCw } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { logAPI } from '@/api/client';
import { errorToast, infoToast } from '@/components/Toast';
import type { AuditLog } from '@/types';

const actionLabels: Record<string, string> = {
  login: '登录',
  logout: '登出',
  user_create: '创建用户',
  user_update: '更新用户',
  user_delete: '删除用户',
  node_update: '更新节点',
  password_change: '修改密码',
  token_refresh: '刷新Token',
};

export function AuditLogs() {
  const [search, setSearch] = useState('');
  const [actionFilter, setActionFilter] = useState('');
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);

  const fetchLogs = async (showToast = false) => {
    try {
      if (showToast) {
        setRefreshing(true);
      } else {
        setLoading(true);
      }
      const response = await logAPI.getAuditLogs({
        action: actionFilter || undefined,
        page,
        page_size: 50,
      });
      if (response.success && response.data) {
        const data = response.data as any;
        setLogs(data.items || []);
        setTotal(data.total || 0);
        if (showToast) {
          infoToast('日志已刷新');
        }
      } else {
        errorToast(response.message || '获取审计日志失败');
      }
    } catch (error) {
      console.error('Fetch audit logs error:', error);
      errorToast('获取审计日志失败');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    fetchLogs();
  }, [page, actionFilter]);

  const filteredLogs = logs.filter((log) => {
    const matchSearch = !search || 
      log.username?.toLowerCase().includes(search.toLowerCase()) ||
      log.ip_address?.toLowerCase().includes(search.toLowerCase());
    return matchSearch;
  });

  const formatTimestamp = (timestamp: string | Date) => {
    if (!timestamp) return '-';
    const date = typeof timestamp === 'string' ? new Date(timestamp) : timestamp;
    return date.toLocaleString('zh-CN');
  };

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">审计日志</h1>
            <p className="text-dark-400 mt-1">记录所有系统操作</p>
          </div>
          <Button variant="secondary" size="sm" onClick={() => fetchLogs(true)} loading={refreshing}>
            <RefreshCw className="w-4 h-4" />
            刷新
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-4">
          <div className="relative flex-1 max-w-md">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-dark-400" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="搜索用户名或IP..."
              className="w-full pl-10 pr-4 py-2 bg-dark-800 border border-dark-700 rounded-lg text-white placeholder-dark-500 focus:outline-none focus:border-primary-500"
            />
          </div>
          <div className="relative">
            <Filter className="absolute left-3 top-1/2 -translate-y-1/2 w-4 h-4 text-dark-400" />
            <select
              value={actionFilter}
              onChange={(e) => {
                setActionFilter(e.target.value);
                setPage(1);
              }}
              className="pl-10 pr-8 py-2 bg-dark-800 border border-dark-700 rounded-lg text-white focus:outline-none focus:border-primary-500 appearance-none cursor-pointer"
            >
              <option value="">所有操作</option>
              <option value="login">登录</option>
              <option value="user_create">创建用户</option>
              <option value="user_update">更新用户</option>
              <option value="user_delete">删除用户</option>
              <option value="password_change">修改密码</option>
            </select>
          </div>
        </div>

        <div className="bg-dark-800 rounded-xl border border-dark-700 overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="border-b border-dark-700">
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">时间</th>
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">用户</th>
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">操作</th>
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">IP地址</th>
                  <th className="px-6 py-4 text-left text-sm font-medium text-dark-400">状态</th>
                </tr>
              </thead>
              <tbody>
                {loading ? (
                  <tr>
                    <td colSpan={5} className="px-6 py-12 text-center text-dark-400">
                      加载中...
                    </td>
                  </tr>
                ) : filteredLogs.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="px-6 py-12 text-center text-dark-400">
                      暂无日志数据
                    </td>
                  </tr>
                ) : (
                  filteredLogs.map((log) => (
                    <tr key={log.id} className="border-b border-dark-700/50 hover:bg-dark-700/30 transition-colors">
                      <td className="px-6 py-4 text-dark-300 text-sm font-mono">
                        {formatTimestamp(log.timestamp)}
                      </td>
                      <td className="px-6 py-4">
                        <span className="font-medium text-white">{log.username || '-'}</span>
                      </td>
                      <td className="px-6 py-4">
                        <span className="inline-flex items-center gap-1.5 px-2.5 py-1 bg-primary-500/10 text-primary-400 rounded-full text-sm">
                          <FileText className="w-3.5 h-3.5" />
                          {actionLabels[log.action] || log.action || '-'}
                        </span>
                      </td>
                      <td className="px-6 py-4 text-dark-300 font-mono text-sm">
                        {log.ip_address || '-'}
                      </td>
                      <td className="px-6 py-4">
                        <span className={`inline-flex px-2.5 py-1 text-xs font-medium rounded-full ${
                          log.status
                            ? 'bg-emerald-500/10 text-emerald-400'
                            : 'bg-red-500/10 text-red-400'
                        }`}>
                          {log.status ? '成功' : '失败'}
                        </span>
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
            <p className="text-dark-400 text-sm">共 {total} 条记录</p>
            <div className="flex items-center gap-2">
              <Button
                variant="secondary"
                size="sm"
                disabled={page <= 1}
                onClick={() => setPage((p) => p - 1)}
              >
                上一页
              </Button>
              <span className="text-dark-400 text-sm">第 {page} 页</span>
              <Button
                variant="secondary"
                size="sm"
                disabled={page * 50 >= total}
                onClick={() => setPage((p) => p + 1)}
              >
                下一页
              </Button>
            </div>
          </div>
        )}
      </div>
    </Layout>
  );
}
