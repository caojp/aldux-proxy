import { useState } from 'react';
import { FileText, Filter, RefreshCw, Search } from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { DataTable, type Column } from '@/components/DataTable';
import { Pagination } from '@/components/Pagination';
import { ResultPill, StatusPill } from '@/components/StatusPill';
import { logAPI } from '@/api/client';
import { useListData } from '@/hooks/useApi';
import type { AuditLog } from '@/types';

const PAGE_SIZE = 50;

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

/** 操作筛选下拉的选项（与 actionLabels 同源，避免两处各写一遍）。 */
const actionOptions = ['login', 'user_create', 'user_update', 'user_delete', 'password_change'];

function formatTimestamp(timestamp: string | Date): string {
  if (!timestamp) return '-';
  const date = typeof timestamp === 'string' ? new Date(timestamp) : timestamp;
  return date.toLocaleString('zh-CN');
}

export function AuditLogs() {
  const [search, setSearch] = useState('');
  const [actionFilter, setActionFilter] = useState('');

  const list = useListData<AuditLog>(
    (page, pageSize) =>
      logAPI.getAuditLogs({
        action: actionFilter || undefined,
        page,
        page_size: pageSize,
      }),
    { pageSize: PAGE_SIZE, reloadKey: actionFilter },
  );

  // 搜索是对当前页的客户端过滤（后端暂未提供关键字检索）
  const keyword = search.toLowerCase();
  const filteredLogs = list.items.filter(
    (log) =>
      !keyword ||
      log.username?.toLowerCase().includes(keyword) ||
      log.ip_address?.toLowerCase().includes(keyword),
  );

  const columns: Column<AuditLog>[] = [
    {
      header: '时间',
      render: (log) => (
        <span className="text-dark-300 text-sm font-mono">
          {formatTimestamp(log.timestamp)}
        </span>
      ),
    },
    {
      header: '用户',
      render: (log) => <span className="font-medium text-white">{log.username || '-'}</span>,
    },
    {
      header: '操作',
      render: (log) => (
        <StatusPill tone="info">
          <span className="inline-flex items-center gap-1.5">
            <FileText className="w-3.5 h-3.5" />
            {actionLabels[log.action] || log.action || '-'}
          </span>
        </StatusPill>
      ),
    },
    {
      header: 'IP地址',
      render: (log) => (
        <span className="text-dark-300 font-mono text-sm">{log.ip_address || '-'}</span>
      ),
    },
    { header: '状态', render: (log) => <ResultPill ok={log.status} /> },
  ];

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">审计日志</h1>
            <p className="text-dark-400 mt-1">记录所有系统操作</p>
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
              onChange={(e) => setActionFilter(e.target.value)}
              className="pl-10 pr-8 py-2 bg-dark-800 border border-dark-700 rounded-lg text-white focus:outline-none focus:border-primary-500 appearance-none cursor-pointer"
            >
              <option value="">所有操作</option>
              {actionOptions.map((action) => (
                <option key={action} value={action}>
                  {actionLabels[action]}
                </option>
              ))}
            </select>
          </div>
        </div>

        <DataTable
          columns={columns}
          rows={filteredLogs}
          rowKey={(log) => log.id}
          loading={list.loading}
          emptyText="暂无日志数据"
        />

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
