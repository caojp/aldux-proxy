import { useState, useEffect } from 'react';
import { NavLink, useLocation } from 'react-router-dom';
import {
  LayoutDashboard,
  Users,
  Server,
  FileText,
  AlertTriangle,
  Shield,
  Gauge,
  Monitor,
  Key,
  User,
  Bell,
  MessageSquare,
  ChevronLeft,
  ChevronRight,
  type LucideIcon,
} from 'lucide-react';
import { menuAPI, type MenuGroup } from '@/api/client';

// 图标名称到组件的映射
const iconMap: Record<string, LucideIcon> = {
  dashboard: LayoutDashboard,
  users: Users,
  server: Server,
  'file-text': FileText,
  'alert-triangle': AlertTriangle,
  shield: Shield,
  gauge: Gauge,
  monitor: Monitor,
  key: Key,
  user: User,
  bell: Bell,
  'message-square': MessageSquare,
};

interface SidebarProps {
  collapsed: boolean;
  onToggleCollapse: () => void;
}

export function Sidebar({ collapsed, onToggleCollapse }: SidebarProps) {
  const [menuGroups, setMenuGroups] = useState<MenuGroup[]>([]);
  const location = useLocation();

  useEffect(() => {
    menuAPI.getMenus().then((res) => {
      if (res.success && res.data) {
        setMenuGroups(res.data);
      }
    }).catch((err) => {
      console.error('Failed to fetch menus:', err);
    });
  }, []);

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
          onClick={onToggleCollapse}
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
        {menuGroups.map((group) => (
          <div key={group.group}>
            {!collapsed && (
              <p className="px-3 mb-2 text-xs font-medium text-dark-500 uppercase tracking-wider">
                {group.group}
              </p>
            )}
            <ul className="space-y-1">
              {group.items.map((item) => {
                const Icon = iconMap[item.icon] || Shield;
                return (
                  <li key={item.path}>
                    <NavLink
                      to={item.path}
                      className={`flex items-center gap-3 px-3 py-2.5 rounded-lg transition-all duration-200 ${
                        isActive(item.path)
                          ? 'bg-primary-500/10 text-primary-400'
                          : 'text-dark-400 hover:bg-dark-800 hover:text-dark-200'
                      }`}
                    >
                      <Icon className={`w-5 h-5 flex-shrink-0 ${
                        isActive(item.path) ? 'text-primary-400' : ''
                      }`} />
                      {!collapsed && (
                        <span className="text-sm font-medium">{item.label}</span>
                      )}
                    </NavLink>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>
    </aside>
  );
}
