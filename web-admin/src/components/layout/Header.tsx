import { useState, useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { Bell, User, LogOut, Menu, CheckCircle, AlertCircle, Info, AlertTriangle, X, Sun, Moon } from 'lucide-react';
import { useAuthStore } from '@/stores/useAuthStore';
import { useTheme } from '@/hooks/useTheme';
import { notificationAPI } from '@/api/client';
import type { Notification } from '@/types';

interface HeaderProps {
  onToggleSidebar: () => void;
}

// 通知类型样式映射
const notificationStyles: Record<string, { icon: typeof Info; color: string; bg: string }> = {
  info: { icon: Info, color: 'text-blue-400', bg: 'bg-blue-500/10' },
  success: { icon: CheckCircle, color: 'text-emerald-400', bg: 'bg-emerald-500/10' },
  warning: { icon: AlertTriangle, color: 'text-amber-400', bg: 'bg-amber-500/10' },
  error: { icon: AlertCircle, color: 'text-red-400', bg: 'bg-red-500/10' },
};

export function Header({ onToggleSidebar }: HeaderProps) {
  const [showUserMenu, setShowUserMenu] = useState(false);
  const [showNotifications, setShowNotifications] = useState(false);
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [notifLoading, setNotifLoading] = useState(false);
  const [selectedNotification, setSelectedNotification] = useState<Notification | null>(null);
  const { user, logout } = useAuthStore();
  const { isDark, toggleTheme } = useTheme();
  const navigate = useNavigate();
  const notifPanelRef = useRef<HTMLDivElement>(null);

  const handleLogout = async () => {
    await logout();
    navigate('/login');
  };

  // 获取通知列表
  const fetchNotifications = async () => {
    setNotifLoading(true);
    try {
      const response = await notificationAPI.getNotifications();
      if (response.success && response.data) {
        setNotifications(response.data);
      }
    } catch (error) {
      console.error('Fetch notifications error:', error);
    } finally {
      setNotifLoading(false);
    }
  };

  // 点击铃铛时获取通知并切换面板
  const handleBellClick = () => {
    if (!showNotifications) {
      fetchNotifications();
    }
    setShowNotifications(!showNotifications);
    setShowUserMenu(false);
  };

  // 未读通知数
  const unreadCount = notifications.filter(n => !n.read).length;

  // 标记通知为已读（本地状态）
  const handleNotificationClick = (notif: Notification) => {
    setSelectedNotification(selectedNotification?.id === notif.id ? null : notif);
    if (!notif.read) {
      setNotifications(prev =>
        prev.map(n => (n.id === notif.id ? { ...n, read: true } : n))
      );
    }
  };

  // 标记全部已读
  const handleMarkAllRead = () => {
    setNotifications(prev => prev.map(n => ({ ...n, read: true })));
  };

  // 点击外部关闭通知面板
  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (notifPanelRef.current && !notifPanelRef.current.contains(event.target as Node)) {
        setShowNotifications(false);
        setSelectedNotification(null);
      }
    };
    if (showNotifications) {
      document.addEventListener('mousedown', handleClickOutside);
    }
    return () => {
      document.removeEventListener('mousedown', handleClickOutside);
    };
  }, [showNotifications]);

  return (
    <header className="h-16 bg-white dark:bg-slate-800/50 backdrop-blur-sm border-b border-dark-700 flex items-center justify-between px-6">
      <div className="flex items-center gap-4">
        <button
          onClick={onToggleSidebar}
          className="lg:hidden p-2 rounded-lg hover:bg-dark-700 transition-colors"
        >
          <Menu className="w-5 h-5 text-dark-300" />
        </button>
        <div>
          <h1 className="text-lg font-semibold text-white">管理面板</h1>
          <p className="text-xs text-dark-400">欢迎回来，{user?.username || '管理员'}</p>
        </div>
      </div>

      <div className="flex items-center gap-3">
        {/* 主题切换 */}
        <button
          onClick={toggleTheme}
          title={isDark ? '切换到浅色模式' : '切换到深色模式'}
          className="relative p-2 rounded-lg hover:bg-dark-700 transition-colors"
        >
          {isDark ? <Sun className="w-5 h-5 text-dark-300" /> : <Moon className="w-5 h-5 text-dark-300" />}
        </button>

        {/* Notifications */}
        <div className="relative" ref={notifPanelRef}>
          <button
            onClick={handleBellClick}
            className="relative p-2 rounded-lg hover:bg-dark-700 transition-colors"
          >
            <Bell className="w-5 h-5 text-dark-300" />
            {unreadCount > 0 && (
              <span className="absolute top-1 right-1 min-w-[16px] h-4 px-1 bg-red-500 rounded-full flex items-center justify-center">
                <span className="text-[10px] text-white font-bold">
                  {unreadCount > 9 ? '9+' : unreadCount}
                </span>
              </span>
            )}
          </button>

          {/* 通知下拉面板 */}
          {showNotifications && (
            <div className="absolute right-0 mt-2 w-96 bg-dark-800 border border-dark-700 rounded-lg shadow-xl z-30 overflow-hidden">
              {/* 通知头部 */}
              <div className="flex items-center justify-between p-4 border-b border-dark-700">
                <div className="flex items-center gap-2">
                  <Bell className="w-4 h-4 text-primary-400" />
                  <h3 className="text-sm font-semibold text-white">通知消息</h3>
                  {unreadCount > 0 && (
                    <span className="px-2 py-0.5 bg-red-500/20 text-red-400 text-xs rounded-full">
                      {unreadCount} 条未读
                    </span>
                  )}
                </div>
                <div className="flex items-center gap-2">
                  {unreadCount > 0 && (
                    <button
                      onClick={handleMarkAllRead}
                      className="text-xs text-primary-400 hover:text-primary-300 transition-colors"
                    >
                      全部已读
                    </button>
                  )}
                  <button
                    onClick={() => {
                      setShowNotifications(false);
                      setSelectedNotification(null);
                    }}
                    className="text-dark-400 hover:text-white transition-colors"
                  >
                    <X className="w-4 h-4" />
                  </button>
                </div>
              </div>

              {/* 通知列表 */}
              <div className="max-h-96 overflow-y-auto">
                {notifLoading ? (
                  <div className="flex items-center justify-center py-12">
                    <div className="w-6 h-6 border-2 border-primary-500 border-t-transparent rounded-full animate-spin" />
                  </div>
                ) : notifications.length === 0 ? (
                  <div className="flex flex-col items-center justify-center py-12 text-center">
                    <Bell className="w-10 h-10 text-dark-600 mb-2" />
                    <p className="text-dark-400 text-sm">暂无通知消息</p>
                  </div>
                ) : (
                  <div className="divide-y divide-dark-700">
                    {notifications.map((notif) => {
                      const style = notificationStyles[notif.type] || notificationStyles.info;
                      const Icon = style.icon;
                      const isSelected = selectedNotification?.id === notif.id;
                      return (
                        <div key={notif.id}>
                          <button
                            onClick={() => handleNotificationClick(notif)}
                            className={`w-full text-left p-4 hover:bg-slate-100 dark:hover:bg-slate-700/50 transition-colors ${
                              !notif.read ? 'bg-primary-500/5' : ''
                            } ${isSelected ? 'bg-dark-700' : ''}`}
                          >
                            <div className="flex items-start gap-3">
                              <div className={`p-2 rounded-lg ${style.bg} flex-shrink-0`}>
                                <Icon className={`w-4 h-4 ${style.color}`} />
                              </div>
                              <div className="flex-1 min-w-0">
                                <div className="flex items-center justify-between gap-2">
                                  <p className="text-sm font-medium text-white truncate">
                                    {notif.title}
                                  </p>
                                  {!notif.read && (
                                    <span className="w-2 h-2 bg-red-500 rounded-full flex-shrink-0" />
                                  )}
                                </div>
                                <p className="text-xs text-dark-400 mt-1 line-clamp-2">
                                  {notif.message}
                                </p>
                                <p className="text-xs text-dark-500 mt-1">
                                  {notif.created_at}
                                </p>
                              </div>
                            </div>
                          </button>
                          {/* 通知详情展开 */}
                          {isSelected && (
                            <div className="px-4 pb-4 bg-white dark:bg-slate-900/50">
                              <div className="p-3 bg-dark-800 rounded-lg border border-dark-700">
                                <p className="text-xs text-dark-300 mb-2">完整内容：</p>
                                <p className="text-sm text-white whitespace-pre-wrap">
                                  {notif.message}
                                </p>
                              </div>
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>

              {/* 通知底部 */}
              {notifications.length > 0 && (
                <div className="p-3 border-t border-dark-700">
                  <button
                    onClick={() => {
                      setShowNotifications(false);
                      setSelectedNotification(null);
                      navigate('/notifications');
                    }}
                    className="w-full text-center text-xs text-primary-400 hover:text-primary-300 transition-colors py-1"
                  >
                    查看全部通知
                  </button>
                </div>
              )}
            </div>
          )}
        </div>

        {/* User Menu */}
        <div className="relative">
          <button
            onClick={() => {
              setShowUserMenu(!showUserMenu);
              setShowNotifications(false);
            }}
            className="flex items-center gap-2 p-2 rounded-lg hover:bg-dark-700 transition-colors"
          >
            <div className="w-8 h-8 rounded-full bg-primary-500/20 flex items-center justify-center">
              <User className="w-4 h-4 text-primary-400" />
            </div>
            <span className="hidden sm:block text-sm font-medium text-dark-200">
              {user?.username || '管理员'}
            </span>
          </button>

          {showUserMenu && (
            <>
              <div
                className="fixed inset-0 z-10"
                onClick={() => setShowUserMenu(false)}
              />
              <div className="absolute right-0 mt-2 w-48 bg-dark-800 border border-dark-700 rounded-lg shadow-xl z-20 overflow-hidden">
                <button
                  onClick={() => {
                    setShowUserMenu(false);
                    navigate('/profile');
                  }}
                  className="w-full flex items-center gap-3 px-4 py-3 text-left text-sm text-dark-200 hover:bg-dark-700 transition-colors"
                >
                  <User className="w-4 h-4" />
                  个人中心
                </button>
                <button
                  onClick={() => {
                    setShowUserMenu(false);
                    handleLogout();
                  }}
                  className="w-full flex items-center gap-3 px-4 py-3 text-left text-sm text-red-400 hover:bg-dark-700 transition-colors"
                >
                  <LogOut className="w-4 h-4" />
                  退出登录
                </button>
              </div>
            </>
          )}
        </div>
      </div>
    </header>
  );
}
