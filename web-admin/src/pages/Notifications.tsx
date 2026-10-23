import { useState } from 'react';
import { AlertCircle, AlertTriangle, Bell, Check, CheckCircle, Info, RefreshCw, X } from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { StatusPill, type PillTone } from '@/components/StatusPill';
import { notificationAPI } from '@/api/client';
import { useAsyncData } from '@/hooks/useApi';
import { successToast } from '@/components/Toast';
import type { Notification } from '@/types';

// 通知类型样式映射
const notificationStyles: Record<
  string,
  { icon: typeof Info; tone: PillTone; iconBg: string; border: string; label: string }
> = {
  info: { icon: Info, tone: 'info', iconBg: 'bg-blue-500/10 text-blue-400', border: 'border-blue-500/30', label: '信息' },
  success: { icon: CheckCircle, tone: 'success', iconBg: 'bg-emerald-500/10 text-emerald-400', border: 'border-emerald-500/30', label: '成功' },
  warning: { icon: AlertTriangle, tone: 'warning', iconBg: 'bg-amber-500/10 text-amber-400', border: 'border-amber-500/30', label: '警告' },
  error: { icon: AlertCircle, tone: 'danger', iconBg: 'bg-red-500/10 text-red-400', border: 'border-red-500/30', label: '错误' },
};

const fallbackStyle = notificationStyles.info;

// 类型筛选选项
const filterOptions = [
  { value: 'all', label: '全部' },
  { value: 'unread', label: '未读' },
  { value: 'info', label: '信息' },
  { value: 'success', label: '成功' },
  { value: 'warning', label: '警告' },
  { value: 'error', label: '错误' },
];

export function Notifications() {
  const { data, setData, loading, reload } = useAsyncData(
    () => notificationAPI.getNotifications(),
    { errorMessage: '获取通知失败' },
  );
  const notifications = data ?? [];

  const [filter, setFilter] = useState('all');
  const [selectedId, setSelectedId] = useState<number | null>(null);

  const handleRefresh = async () => {
    const result = await reload();
    if (result.status === 'ok') successToast('通知已刷新');
  };

  // 标记单条已读（展开/收起）
  const handleToggle = (notif: Notification) => {
    if (!notif.read) {
      setData(notifications.map((n) => (n.id === notif.id ? { ...n, read: true } : n)));
    }
    setSelectedId((current) => (current === notif.id ? null : notif.id));
  };

  const handleMarkAllRead = () => {
    setData(notifications.map((n) => ({ ...n, read: true })));
    successToast('已全部标记为已读');
  };

  // 筛选通知
  const filteredNotifications = notifications.filter((n) => {
    if (filter === 'all') return true;
    if (filter === 'unread') return !n.read;
    return n.type === filter;
  });

  // 统计
  const unreadCount = notifications.filter((n) => !n.read).length;
  const stats = {
    total: notifications.length,
    unread: unreadCount,
    read: notifications.length - unreadCount,
  };

  // 仅首次加载时显示整块 loading，刷新时保留列表
  const showSpinner = loading && data === null;

  return (
    <Layout>
      <div className="space-y-6">
        {/* 头部 */}
        <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-lg bg-primary-500/20 flex items-center justify-center">
              <Bell className="w-5 h-5 text-primary-500" />
            </div>
            <div>
              <h1 className="text-xl font-bold text-white">通知消息</h1>
              <p className="text-sm text-dark-400">查看和管理您的通知消息</p>
            </div>
          </div>

          <div className="flex items-center gap-3">
            {unreadCount > 0 && (
              <button
                onClick={handleMarkAllRead}
                className="flex items-center gap-2 px-4 py-2 bg-primary-500 hover:bg-primary-600 text-white rounded-lg transition-colors text-sm"
              >
                <Check className="w-4 h-4" />
                全部已读
              </button>
            )}
            <button
              onClick={handleRefresh}
              disabled={loading}
              className="flex items-center gap-2 px-4 py-2 bg-dark-800 hover:bg-dark-700 text-dark-200 rounded-lg transition-colors text-sm border border-dark-700 disabled:opacity-50"
            >
              <RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />
              刷新
            </button>
          </div>
        </div>

        {/* 统计卡片 */}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <StatCard label="总通知数" value={stats.total} icon={Bell} iconClass="bg-primary-500/20 text-primary-500" />
          <StatCard label="未读通知" value={stats.unread} icon={AlertCircle} iconClass="bg-red-500/20 text-red-500" />
          <StatCard label="已读通知" value={stats.read} icon={CheckCircle} iconClass="bg-emerald-500/20 text-emerald-500" />
        </div>

        {/* 筛选栏 */}
        <div className="bg-dark-800 rounded-xl p-4 border border-dark-700">
          <div className="flex flex-wrap items-center gap-2">
            {filterOptions.map((opt) => (
              <button
                key={opt.value}
                onClick={() => setFilter(opt.value)}
                className={`px-3 py-1.5 rounded-lg text-sm font-medium transition-colors ${
                  filter === opt.value
                    ? 'bg-primary-500 text-white'
                    : 'bg-dark-700 text-dark-400 hover:text-white hover:bg-dark-600'
                }`}
              >
                {opt.label}
                {opt.value === 'unread' && unreadCount > 0 && (
                  <span className="ml-1.5 px-1.5 py-0.5 bg-red-500 text-white text-xs rounded-full">
                    {unreadCount}
                  </span>
                )}
              </button>
            ))}
          </div>
        </div>

        {/* 通知列表 */}
        <div className="bg-dark-800 rounded-xl border border-dark-700 overflow-hidden">
          <div className="p-4 border-b border-dark-700">
            <h2 className="text-sm font-semibold text-white">
              {filter === 'all'
                ? '全部通知'
                : filter === 'unread'
                  ? '未读通知'
                  : `${notificationStyles[filter]?.label || ''}通知`}
              <span className="ml-2 text-dark-400">({filteredNotifications.length})</span>
            </h2>
          </div>

          {showSpinner ? (
            <div className="flex items-center justify-center py-12">
              <RefreshCw className="w-8 h-8 text-primary-500 animate-spin" />
            </div>
          ) : filteredNotifications.length === 0 ? (
            <div className="flex flex-col items-center justify-center py-16 text-center">
              <Bell className="w-12 h-12 text-dark-600 mb-3" />
              <p className="text-dark-400">暂无通知消息</p>
            </div>
          ) : (
            <div className="divide-y divide-dark-700">
              {filteredNotifications.map((notif) => {
                const style = notificationStyles[notif.type] || fallbackStyle;
                const Icon = style.icon;
                const isSelected = selectedId === notif.id;
                return (
                  <div key={notif.id}>
                    <button
                      onClick={() => handleToggle(notif)}
                      className={`w-full text-left p-4 hover:bg-slate-100 dark:hover:bg-slate-700/50 transition-colors ${
                        !notif.read ? 'bg-primary-500/5' : ''
                      } ${isSelected ? 'bg-dark-700' : ''}`}
                    >
                      <div className="flex items-start gap-3">
                        <div className={`p-2.5 rounded-lg ${style.iconBg} flex-shrink-0`}>
                          <Icon className="w-5 h-5" />
                        </div>
                        <div className="flex-1 min-w-0">
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <p className="text-sm font-medium text-white">{notif.title}</p>
                              <StatusPill tone={style.tone}>{style.label}</StatusPill>
                              {!notif.read && (
                                <span className="w-2 h-2 bg-red-500 rounded-full flex-shrink-0" />
                              )}
                            </div>
                            <StatusPill tone={notif.read ? 'neutral' : 'info'}>
                              {notif.read ? '已读' : '未读'}
                            </StatusPill>
                          </div>
                          <p className="text-sm text-dark-300 mt-1.5 line-clamp-2">
                            {notif.message}
                          </p>
                          <p className="text-xs text-dark-500 mt-1.5">
                            {notif.created_at}
                          </p>
                        </div>
                      </div>
                    </button>
                    {/* 通知详情展开 */}
                    {isSelected && (
                      <div className="px-4 pb-4 bg-white dark:bg-slate-900/50">
                        <div className={`p-4 bg-dark-800 rounded-lg border ${style.border}`}>
                          <div className="flex items-center justify-between mb-3">
                            <p className="text-xs text-dark-300 font-medium">完整内容</p>
                            <button
                              onClick={() => setSelectedId(null)}
                              className="text-dark-400 hover:text-white transition-colors"
                            >
                              <X className="w-4 h-4" />
                            </button>
                          </div>
                          <p className="text-sm text-white whitespace-pre-wrap">
                            {notif.message}
                          </p>
                          <div className="mt-3 pt-3 border-t border-dark-700 flex items-center gap-4 text-xs text-dark-400">
                            <span>类型: {style.label}</span>
                            <span>时间: {notif.created_at}</span>
                            <span>状态: {notif.read ? '已读' : '未读'}</span>
                          </div>
                        </div>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>
    </Layout>
  );
}

/** 统计卡片（此前 3 张卡片的 JSX 结构重复了三遍）。 */
function StatCard({
  label,
  value,
  icon: Icon,
  iconClass,
}: {
  label: string;
  value: number;
  icon: typeof Bell;
  iconClass: string;
}) {
  return (
    <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
      <div className="flex items-center justify-between">
        <div>
          <p className="text-dark-400 text-sm">{label}</p>
          <p className="text-2xl font-bold text-white mt-1">{value}</p>
        </div>
        <div className={`w-12 h-12 rounded-lg flex items-center justify-center ${iconClass}`}>
          <Icon className="w-6 h-6" />
        </div>
      </div>
    </div>
  );
}
