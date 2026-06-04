import { useState } from 'react';
import { NavLink, useLocation } from 'react-router-dom';
import {
  LayoutDashboard,
  Users,
  Server,
  FileText,
  AlertTriangle,
  Settings,
  User,
  ChevronLeft,
  ChevronRight,
  Shield,
  Gauge,
  Monitor,
  Key,
} from 'lucide-react';

const menuItems = [
  {
    group: '主菜单',
    items: [
      { path: '/dashboard', icon: LayoutDashboard, label: '仪表盘' },
      { path: '/users', icon: Users, label: '用户管理' },
      { path: '/nodes', icon: Server, label: '节点管理' },
    ],
  },
  {
    group: '日志',
    items: [
      { path: '/logs/audit', icon: FileText, label: '审计日志' },
      { path: '/logs/errors', icon: AlertTriangle, label: '错误日志' },
    ],
  },
  {
    group: '设置',
    items: [
      { path: '/settings/rate-limit', icon: Gauge, label: '限流配置' },
      { path: '/settings/security', icon: Shield, label: '安全设置' },
      { path: '/sessions', icon: Monitor, label: '会话管理' },
      { path: '/totp', icon: Key, label: '双因素认证' },
      { path: '/profile', icon: User, label: '个人中心' },
    ],
  },
];

export function Sidebar() {
  const [collapsed, setCollapsed] = useState(false);
  const location = useLocation();

  const isActive = (path: string) => {
    if (path === '/dashboard') {
      return location.pathname === '/dashboard';
    }
    return location.pathname.startsWith(path);
  };

  return (
    <aside
      className={`fixed left-0 top-0 h-full bg-dark-900 border-r border-dark-700 transition-all duration-300 z-40 ${
        collapsed ? 'w-16' : 'w-64'
      }`}
    >
      {/* Logo */}
      <div className="h-16 flex items-center justify-between px-4 border-b border-dark-700">
        {!collapsed && (
          <div className="flex items-center gap-2">
            <div className="w-8 h-8 rounded-lg bg-primary-500 flex items-center justify-center">
              <Shield className="w-5 h-5 text-white" />
            </div>
            <span className="font-bold text-white">Aldux Proxy</span>
          </div>
        )}
        <button
          onClick={() => setCollapsed(!collapsed)}
          className="p-2 rounded-lg hover:bg-dark-800 transition-colors"
        >
          {collapsed ? (
            <ChevronRight className="w-5 h-5 text-dark-400" />
          ) : (
            <ChevronLeft className="w-5 h-5 text-dark-400" />
          )}
        </button>
      </div>

      {/* Menu */}
      <nav className="p-3 space-y-6 overflow-y-auto h-[calc(100%-4rem)]">
        {menuItems.map((group) => (
          <div key={group.group}>
            {!collapsed && (
              <p className="px-3 mb-2 text-xs font-medium text-dark-500 uppercase tracking-wider">
                {group.group}
              </p>
            )}
            <ul className="space-y-1">
              {group.items.map((item) => (
                <li key={item.path}>
                  <NavLink
                    to={item.path}
                    className={`flex items-center gap-3 px-3 py-2.5 rounded-lg transition-all duration-200 ${
                      isActive(item.path)
                        ? 'bg-primary-500/10 text-primary-400'
                        : 'text-dark-400 hover:bg-dark-800 hover:text-dark-200'
                    }`}
                  >
                    <item.icon className={`w-5 h-5 flex-shrink-0 ${
                      isActive(item.path) ? 'text-primary-400' : ''
                    }`} />
                    {!collapsed && (
                      <span className="text-sm font-medium">{item.label}</span>
                    )}
                  </NavLink>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </nav>
    </aside>
  );
}
