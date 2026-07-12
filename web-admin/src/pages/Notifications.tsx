import { useState, useEffect } from 'react';
import { Layout } from '@/components/layout/Layout';
import { notificationAPI } from '@/api/client';
import type { Notification } from '@/types';
import { Bell, CheckCircle, AlertCircle, Info, AlertTriangle, RefreshCw, Check, X } from 'lucide-react';
import { successToast, errorToast } from '@/components/Toast';

// 通知类型样式映射
const notificationStyles: Record<string, { icon: typeof Info; color: string; bg: string; border: string; label: string }> = {
  info: { icon: Info, color: 'text-blue-400', bg: 'bg-blue-500/10', border: 'border-blue-500/30', label: '信息' },
  success: { icon: CheckCircle, color: 'text-emerald-400', bg: 'bg-emerald-500/10', border: 'border-emerald-500/30', label: '成功' },
  warning: { icon: AlertTriangle, color: 'text-amber-400', bg: 'bg-amber-500/10', border: 'border-amber-500/30', label: '警告' },
  error: { icon: AlertCircle, color: 'text-red-400', bg: 'bg-red-500/10', border: 'border-red-500/30', label: '错误' },
};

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
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [filter, setFilter] = useState('all');
  const [selectedNotification, setSelectedNotification] = useState<Notification | null>(null);

  const fetchNotifications = async (showToast = false) => {
    try {
      setRefreshing(true);
      const response = await notificationAPI.getNotifications();
      if (response.success && response.data) {
        setNotifications(response.data);
        if (showToast) {
          successToast('通知已刷新');
        }
      } else {
        errorToast(response.message || '获取通知失败');
      }
    } catch (error) {
      console.error('Fetch notifications error:', error);
      errorToast('获取通知失败');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  };

  useEffect(() => {
    fetchNotifications();
  }, []);

  // 标记单条已读
  const handleMarkRead = (notif: Notification) => {
    if (!notif.read) {
      setNotifications(prev =>
        prev.map(n => (n.id === notif.id ? { ...n, read: true } : n))
      );
    }
    setSelectedNotification(selectedNotification?.id === notif.id ? null : notif);
  };

  // 标记全部已读
  const handleMarkAllRead = () => {
    setNotifications(prev => prev.map(n => ({ ...n, read: true })));
    successToast('已全部标记为已读');
  };

  // 筛选通知
  const filteredNotifications = notifications.filter(n => {
    if (filter === 'all') return true;
    if (filter === 'unread') return !n.read;
    return n.type === filter;
  });

  // 统计
  const unreadCount = notifications.filter(n => !n.read).length;
  const stats = {
    total: notifications.length,
    unread: unreadCount,
    read: notifications.length - unreadCount,
  };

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
              onClick={() => fetchNotifications(true)}
              disabled={refreshing}
              className="flex items-center gap-2 px-4 py-2 bg-dark-800 hover:bg-dark-700 text-dark-200 rounded-lg transition-colors text-sm border border-dark-700 disabled:opacity-50"
            >
              <RefreshCw className={`w-4 h-4 ${refreshing ? 'animate-spin' : ''}`} />
              刷新
            </button>
          </div>
        </div>

        {/* 统计卡片 */}
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
          <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
            <div className="flex items-center justify-between">
              <div>
                <p className="text-dark-400 text-sm">总通知数</p>
                <p className="text-2xl font-bold text-white mt-1">{stats.total}</p>
              </div>
              <div className="w-12 h-12 rounded-lg bg-primary-500/20 flex items-center justify-center">
                <Bell className="w-6 h-6 text-primary-500" />
              </div>
            </div>
          </div>
          <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
            <div className="flex items-center justify-between">
              <div>
                <p className="text-dark-400 text-sm">未读通知</p>
                <p className="text-2xl font-bold text-white mt-1">{stats.unread}</p>
              </div>
              <div className="w-12 h-12 rounded-lg bg-red-500/20 flex items-center justify-center">
                <AlertCircle className="w-6 h-6 text-red-500" />
              </div>
            </div>
          </div>
          <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
            <div className="flex items-center justify-between">
              <div>
                <p className="text-dark-400 text-sm">已读通知</p>
                <p className="text-2xl font-bold text-white mt-1">{stats.read}</p>
              </div>
              <div className="w-12 h-12 rounded-lg bg-emerald-500/20 flex items-center justify-center">
                <CheckCircle className="w-6 h-6 text-emerald-500" />
              </div>
            </div>
          </div>
        </div>

        {/* 筛选栏 */}
        <div className="bg-dark-800 rounded-xl p-4 border border-dark-700">
          <div className="flex flex-wrap items-center gap-2">
            {filterOptions.map(opt => (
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
              {filter === 'all' ? '全部通知' : filter === 'unread' ? '未读通知' : `${notificationStyles[filter]?.label || ''}通知`}
              <span className="ml-2 text-dark-400">({filteredNotifications.length})</span>
            </h2>
          </div>

          {loading ? (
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
                const style = notificationStyles[notif.type] || notificationStyles.info;
                const Icon = style.icon;
                const isSelected = selectedNotification?.id === notif.id;
                return (
                  <div key={notif.id}>
                    <button
                      onClick={() => handleMarkRead(notif)}
                      className={`w-full text-left p-4 hover:bg-dark-700/50 transition-colors ${
                        !notif.read ? 'bg-primary-500/5' : ''
                      } ${isSelected ? 'bg-dark-700' : ''}`}
                    >
                      <div className="flex items-start gap-3">
                        <div className={`p-2.5 rounded-lg ${style.bg} flex-shrink-0`}>
                          <Icon className={`w-5 h-5 ${style.color}`} />
                        </div>
                        <div className="flex-1 min-w-0">
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <p className="text-sm font-medium text-white">{notif.title}</p>
                              <span className={`px-2 py-0.5 text-xs rounded-full ${style.bg} ${style.color}`}>
                                {style.label}
                              </span>
                              {!notif.read && (
                                <span className="w-2 h-2 bg-red-500 rounded-full flex-shrink-0" />
                              )}
                            </div>
                            <span className={`px-2 py-0.5 text-xs rounded ${
                              notif.read ? 'bg-dark-700 text-dark-400' : 'bg-primary-500/20 text-primary-400'
                            }`}>
                              {notif.read ? '已读' : '未读'}
                            </span>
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
                      <div className="px-4 pb-4 bg-dark-900/50">
                        <div className={`p-4 bg-dark-800 rounded-lg border ${style.border}`}>
                          <div className="flex items-center justify-between mb-3">
                            <p className="text-xs text-dark-300 font-medium">完整内容</p>
                            <button
                              onClick={() => setSelectedNotification(null)}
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
