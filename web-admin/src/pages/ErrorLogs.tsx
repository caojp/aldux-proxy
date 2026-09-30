import { useState } from 'react';
import { AlertCircle, AlertTriangle, Info, RefreshCw, Search } from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Pagination } from '@/components/Pagination';
import { StatusPill, type PillTone } from '@/components/StatusPill';
import { logAPI } from '@/api/client';
import { useListData } from '@/hooks/useApi';
import type { ErrorLog } from '@/types';

const PAGE_SIZE = 50;

const levelIcons: Record<string, React.ReactNode> = {
  error: <AlertCircle className="w-4 h-4" />,
  warning: <AlertTriangle className="w-4 h-4" />,
  info: <Info className="w-4 h-4" />,
};

const levelIconBg: Record<string, string> = {
  error: 'bg-red-500/10 text-red-400',
  warning: 'bg-amber-500/10 text-amber-400',
  info: 'bg-primary-500/10 text-primary-400',
};

const levelTone: Record<string, PillTone> = {
  error: 'danger',
  warning: 'warning',
  info: 'info',
};

function formatTimestamp(timestamp: string | undefined): string {
  if (!timestamp) return '-';
  return new Date(timestamp).toLocaleString('zh-CN');
}

export function ErrorLogs() {
  const [search, setSearch] = useState('');

  const list = useListData<ErrorLog>(
    (page, pageSize) => logAPI.getErrorLogs({ page, page_size: pageSize }),
    { pageSize: PAGE_SIZE },
  );

  // 搜索是对当前页的客户端过滤（后端暂未提供关键字检索）
  const keyword = search.toLowerCase();
  const filteredLogs = list.items.filter(
    (log) =>
      !keyword ||
      log.message?.toLowerCase().includes(keyword) ||
      log.node_id?.toLowerCase().includes(keyword),
  );

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">错误日志</h1>
            <p className="text-dark-400 mt-1">系统错误和警告记录</p>
          </div>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => list.reload()}
            loading={list.loading}
          >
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
          {list.loading ? (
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
                  <div
                    className={`p-2 rounded-lg ${levelIconBg[log.level] || levelIconBg.info}`}
                  >
                    {levelIcons[log.level] || levelIcons.info}
                  </div>
                  <div className="flex-1 min-w-0">
                    <p className="text-white font-medium">{log.message}</p>
                    <div className="flex flex-wrap items-center gap-4 mt-2 text-sm text-dark-400">
                      {log.module && <span>模块: {log.module}</span>}
                      {log.node_id && <span>节点: {log.node_id}</span>}
                      {log.username && <span>用户: {log.username}</span>}
                      {log.connection_id && <span>连接: {log.connection_id}</span>}
                      <span>{formatTimestamp(log.timestamp || log.created_at)}</span>
                    </div>
                  </div>
                  <StatusPill tone={levelTone[log.level] || 'info'} className="capitalize">
                    {log.level || 'info'}
                  </StatusPill>
                </div>
              </div>
            ))
          )}
        </div>

        <Pagination
          page={list.page}
          totalPages={list.totalPages}
          total={list.total}
          unit="记录"
          onPageChange={list.setPage}
        />
      </div>
    </Layout>
  );
}
