import { useState, useEffect } from 'react';
import { AlertTriangle, AlertCircle, Info, Search, RefreshCw } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { logAPI } from '@/api/client';
import { errorToast, infoToast } from '@/components/Toast';

const levelIcons: Record<string, React.ReactNode> = {
  error: <AlertCircle className="w-4 h-4" />,
  warning: <AlertTriangle className="w-4 h-4" />,
  info: <Info className="w-4 h-4" />,
};

const levelColors: Record<string, string> = {
  error: 'bg-red-500/10 text-red-400',
  warning: 'bg-amber-500/10 text-amber-400',
  info: 'bg-primary-500/10 text-primary-400',
};

interface ErrorLogItem {
  id: number;
  level: string;
  message: string;
  node_id?: string;
  username?: string;
  connection_id?: string;
  module?: string;
  timestamp: string;
  created_at: string;
}

export function ErrorLogs() {
  const [search, setSearch] = useState('');
  const [logs, setLogs] = useState<ErrorLogItem[]>([]);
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
      const response = await logAPI.getErrorLogs({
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
        errorToast(response.message || '获取错误日志失败');
      }
    } catch (error) {
      console.error('Fetch error logs error:', error);
      errorToast('获取错误日志失败');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    fetchLogs();
  }, [page]);

  const filteredLogs = logs.filter((log) => {
    const matchSearch = !search || 
      log.message?.toLowerCase().includes(search.toLowerCase()) ||
      log.node_id?.toLowerCase().includes(search.toLowerCase());
    return matchSearch;
  });

  const formatTimestamp = (timestamp: string | Date) => {
    if (!timestamp) return '-';
    const date = typeof timestamp === 'string' ? new Date(timestamp) : timestamp;
    return date.toLocaleString('zh-CN');
  };

  const getLogTime = (log: ErrorLogItem) => {
    return log.timestamp || log.created_at;
  };

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">错误日志</h1>
            <p className="text-dark-400 mt-1">系统错误和警告记录</p>
          </div>
          <Button variant="secondary" size="sm" onClick={() => fetchLogs(true)} loading={refreshing}>
            <RefreshCw className="w-4 h-4" />
            刷新
          </Button>
        </div>

        <div className="relative max-w-md">
          <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-dark-400" />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="搜索日志内容..."
            className="w-full pl-10 pr-4 py-2 bg-dark-800 border border-dark-700 rounded-lg text-white placeholder-dark-500 focus:outline-none focus:border-primary-500"
          />
        </div>

        <div className="space-y-3">
          {loading ? (
            <div className="py-12 text-center text-dark-400">加载中...</div>
          ) : filteredLogs.length === 0 ? (
            <div className="py-12 text-center text-dark-400">暂无日志数据</div>
          ) : (
            filteredLogs.map((log) => (
              <div
                key={log.id}
                className="bg-dark-800 rounded-xl p-4 border border-dark-700 hover:border-dark-600 transition-colors"
              >
                <div className="flex items-start gap-4">
                  <div className={`p-2 rounded-lg ${levelColors[log.level] || levelColors.info}`}>
                    {levelIcons[log.level] || levelIcons.info}
                  </div>
                  <div className="flex-1 min-w-0">
                    <p className="text-white font-medium">{log.message}</p>
                    <div className="flex flex-wrap items-center gap-4 mt-2 text-sm text-dark-400">
                      {log.module && <span>模块: {log.module}</span>}
                      {log.node_id && <span>节点: {log.node_id}</span>}
                      {log.username && <span>用户: {log.username}</span>}
                      {log.connection_id && <span>连接: {log.connection_id}</span>}
                      <span>{formatTimestamp(getLogTime(log))}</span>
                    </div>
                  </div>
                  <span className={`px-2.5 py-1 text-xs font-medium rounded-full capitalize ${levelColors[log.level] || levelColors.info}`}>
                    {log.level || 'info'}
                  </span>
                </div>
              </div>
            ))
          )}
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
