import { useNavigate } from 'react-router-dom';
import { AreaChart, Area, XAxis, YAxis, CartesianGrid, Tooltip, ResponsiveContainer } from 'recharts';
import { Users, Server, Activity, Clock, RefreshCw, HardDrive, Shield, Monitor, Key, LayoutDashboard, FileText, AlertTriangle, Gauge, User, Bell, type LucideIcon } from 'lucide-react';
import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { dashboardAPI, menuAPI, type MenuGroup } from '@/api/client';
import { infoToast } from '@/components/Toast';
import { useAuthStore } from '@/stores/useAuthStore';
import { useAsyncData } from '@/hooks/useApi';
import { formatBytes } from '@/lib/utils';

// 模拟图表数据（后端暂未提供图表数据）
const mockTrafficData = [
  { date: '周一', upload: 1200, download: 3400 },
  { date: '周二', upload: 1500, download: 4200 },
  { date: '周三', upload: 1800, download: 3800 },
  { date: '周四', upload: 2100, download: 5200 },
  { date: '周五', upload: 2400, download: 6100 },
  { date: '周六', upload: 1900, download: 4800 },
  { date: '周日', upload: 1700, download: 4500 },
];

// 模拟最近登录数据（后端暂未提供）
const mockRecentLogins = [
  { username: 'admin', ip: '192.168.1.100', time: '2分钟前', success: true },
  { username: 'user1', ip: '10.0.0.50', time: '15分钟前', success: true },
  { username: 'test', ip: '172.16.0.1', time: '1小时前', success: false },
  { username: 'user2', ip: '192.168.2.200', time: '2小时前', success: true },
];

// 格式化时间戳
const formatTimestamp = (timestamp: number): string => {
  if (!timestamp || timestamp === 0) return '永不过期';
  const date = new Date(timestamp * 1000);
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  });
};

// 菜单图标映射
const menuIconMap: Record<string, LucideIcon> = {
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
};

export function Dashboard() {
  const navigate = useNavigate();
  const { user } = useAuthStore();

  const statsQuery = useAsyncData(() => dashboardAPI.getStats(), {
    errorMessage: '获取统计数据失败',
  });
  // 菜单属于次要数据，加载失败不打扰用户
  const menuQuery = useAsyncData(() => menuAPI.getMenus(), {
    errorMessage: '加载菜单失败',
    silent: true,
  });

  const stats = statsQuery.data;
  const menuGroups: MenuGroup[] = menuQuery.data ?? [];
  const loading = statsQuery.loading;

  // 判断是否为管理员（有用户管理或节点管理权限）
  const isAdmin = user?.role === 'admin' || user?.role === 'viewer';

  // 真实流量趋势（后端按天聚合），无数据时回退 mock 示例
  const trafficData = stats?.traffic_trend?.length
    ? stats.traffic_trend.map((t) => ({
        date: String(t.date).slice(5), // YYYY-MM-DD → MM-DD
        upload: Number(t.upload),
        download: Number(t.download),
      }))
    : mockTrafficData;

  // 最近登录（后端 login_logs 最近 8 条），无数据时回退 mock
  const fmtTime = (ts: number | string): string => {
    if (typeof ts === 'number' && ts > 0) return formatTimestamp(ts);
    if (typeof ts === 'string') {
      const d = new Date(ts);
      return d.toLocaleString('zh-CN', {
        month: '2-digit',
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
      });
    }
    return '-';
  };
  const recentLogins = stats?.recent_logins?.length
    ? stats.recent_logins.map((l) => ({
        username: l.username,
        ip: l.ip_address,
        time: fmtTime(l.timestamp),
        success: l.success,
      }))
    : mockRecentLogins;

  const handleRefresh = async () => {
    const result = await statsQuery.reload();
    if (result.status === 'ok') infoToast('数据已刷新');
  };

  // 从菜单数据生成快捷操作（排除仪表盘本身，最多显示8个）
  const quickActions = menuGroups
    .flatMap(group => group.items)
    .filter(item => item.path !== '/dashboard')
    .slice(0, 8);

  // 管理员统计卡片
  const adminStatsCards = [
    {
      title: '在线用户',
      value: stats?.online_users || 0,
      icon: Users,
      color: 'from-emerald-500 to-emerald-600',
    },
    {
      title: '在线节点',
      value: stats?.online_nodes || 0,
      icon: Server,
      color: 'from-primary-500 to-primary-600',
    },
    {
      title: '总用户数',
      value: stats?.total_users || 0,
      icon: Users,
      color: 'from-amber-500 to-amber-600',
    },
    {
      title: '总节点数',
      value: stats?.total_nodes || 0,
      icon: Server,
      color: 'from-purple-500 to-purple-600',
    },
  ];

  // 普通用户统计卡片
  const userStatsCards = [
    {
      title: '已用流量',
      value: formatBytes(stats?.traffic_used || 0),
      icon: HardDrive,
      color: 'from-emerald-500 to-emerald-600',
    },
    {
      title: '流量总额',
      value: formatBytes(stats?.traffic_total || 0),
      icon: HardDrive,
      color: 'from-primary-500 to-primary-600',
    },
    {
      title: '剩余流量',
      value: formatBytes(stats?.traffic_remaining || 0),
      icon: Activity,
      color: 'from-amber-500 to-amber-600',
    },
    {
      title: '活跃会话',
      value: stats?.active_sessions || 0,
      icon: Monitor,
      color: 'from-purple-500 to-purple-600',
    },
  ];

  const statsCards = isAdmin ? adminStatsCards : userStatsCards;

  return (
    <Layout>
      <div className="space-y-6">
        {/* Page Header */}
        <div className="flex items-center justify-between">
          <div>
            <h1 className="text-2xl font-bold text-white">仪表盘</h1>
            <p className="text-dark-400 mt-1">
              {isAdmin ? '系统概览和实时监控' : '我的账户概览'}
            </p>
          </div>
          <Button
            variant="secondary"
            size="sm"
            loading={loading}
            onClick={handleRefresh}
          >
            <RefreshCw className="w-4 h-4" />
            刷新
          </Button>
        </div>

        {/* Stats Cards */}
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          {statsCards.map((card, index) => (
            <div
              key={index}
              className="bg-dark-800 rounded-xl p-5 border border-dark-700 hover:border-dark-600 transition-all duration-200"
            >
              <div className="flex items-start justify-between">
                <div>
                  <p className="text-dark-400 text-sm">{card.title}</p>
                  <p className="text-3xl font-bold text-white mt-2">
                    {loading ? '...' : card.value}
                  </p>
                </div>
                <div className={`p-3 rounded-xl bg-gradient-to-br ${card.color}`}>
                  <card.icon className="w-6 h-6 text-white" />
                </div>
              </div>
            </div>
          ))}
        </div>

        {/* 普通用户：流量使用进度条 + 账户信息 */}
        {!isAdmin && stats && (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
            {/* 流量使用情况 */}
            <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
              <div className="flex items-center justify-between mb-6">
                <div>
                  <h3 className="text-lg font-semibold text-white">流量使用情况</h3>
                  <p className="text-dark-400 text-sm">您的流量配额使用进度</p>
                </div>
                <HardDrive className="w-5 h-5 text-primary-400" />
              </div>
              <div className="space-y-4">
                <div className="flex items-center justify-between">
                  <span className="text-dark-400 text-sm">使用进度</span>
                  <span className="text-white font-medium">
                    {stats.traffic_percent || 0}%
                  </span>
                </div>
                <div className="w-full bg-dark-700 rounded-full h-3 overflow-hidden">
                  <div
                    className="h-full bg-gradient-to-r from-emerald-500 to-primary-500 transition-all duration-500"
                    style={{ width: `${Math.min(stats.traffic_percent || 0, 100)}%` }}
                  />
                </div>
                <div className="flex items-center justify-between text-sm">
                  <span className="text-dark-400">
                    已用: {formatBytes(stats.traffic_used || 0)}
                  </span>
                  <span className="text-dark-400">
                    总额: {formatBytes(stats.traffic_total || 0)}
                  </span>
                </div>
              </div>
            </div>

            {/* 账户安全信息 */}
            <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
              <div className="flex items-center justify-between mb-6">
                <div>
                  <h3 className="text-lg font-semibold text-white">账户状态</h3>
                  <p className="text-dark-400 text-sm">您的账户安全与状态信息</p>
                </div>
                <Shield className="w-5 h-5 text-primary-400" />
              </div>
              <div className="space-y-3">
                <div className="flex items-center justify-between p-3 bg-white dark:bg-slate-900/50 rounded-lg">
                  <div className="flex items-center gap-3">
                    <div className={`w-2 h-2 rounded-full ${stats.enabled ? 'bg-emerald-500' : 'bg-red-500'}`} />
                    <span className="text-white text-sm">账户状态</span>
                  </div>
                  <span className={`text-sm font-medium ${stats.enabled ? 'text-emerald-400' : 'text-red-400'}`}>
                    {stats.enabled ? '正常' : '已禁用'}
                  </span>
                </div>
                <div className="flex items-center justify-between p-3 bg-white dark:bg-slate-900/50 rounded-lg">
                  <div className="flex items-center gap-3">
                    <Key className="w-4 h-4 text-dark-400" />
                    <span className="text-white text-sm">双因素认证</span>
                  </div>
                  <span className={`text-sm font-medium ${stats.totp_enabled ? 'text-emerald-400' : 'text-amber-400'}`}>
                    {stats.totp_enabled ? '已启用' : '未启用'}
                  </span>
                </div>
                <div className="flex items-center justify-between p-3 bg-white dark:bg-slate-900/50 rounded-lg">
                  <div className="flex items-center gap-3">
                    <Clock className="w-4 h-4 text-dark-400" />
                    <span className="text-white text-sm">到期时间</span>
                  </div>
                  <span className="text-dark-300 text-sm">
                    {formatTimestamp(stats.expires_at || 0)}
                  </span>
                </div>
              </div>
            </div>
          </div>
        )}

        {/* Charts Section - 仅管理员显示 */}
        {isAdmin && (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
            {/* Traffic Chart */}
            <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
              <div className="flex items-center justify-between mb-6">
                <div>
                  <h3 className="text-lg font-semibold text-white">流量趋势</h3>
                  <p className="text-dark-400 text-sm">最近7天上传/下载流量</p>
                </div>
              </div>
              <div className="h-72">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={trafficData}>
                    <defs>
                      <linearGradient id="uploadGradient" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="5%" stopColor="#10b981" stopOpacity={0.3} />
                        <stop offset="95%" stopColor="#10b981" stopOpacity={0} />
                      </linearGradient>
                      <linearGradient id="downloadGradient" x1="0" y1="0" x2="0" y2="1">
                        <stop offset="5%" stopColor="#06b6d4" stopOpacity={0.3} />
                        <stop offset="95%" stopColor="#06b6d4" stopOpacity={0} />
                      </linearGradient>
                    </defs>
                    <CartesianGrid strokeDasharray="3 3" stroke="#334155" />
                    <XAxis dataKey="date" stroke="#64748b" fontSize={12} />
                    <YAxis stroke="#64748b" fontSize={12} tickFormatter={(v: number) => formatBytes(v)} />
                    <Tooltip
                      contentStyle={{
                        backgroundColor: '#1e293b',
                        border: '1px solid #334155',
                        borderRadius: '8px',
                      }}
                      labelStyle={{ color: '#f1f5f9' }}
                      formatter={(value: number | string, name: string) => [formatBytes(Number(value)), name]}
                    />
                    <Area
                      type="monotone"
                      dataKey="upload"
                      stroke="#10b981"
                      fill="url(#uploadGradient)"
                      name="上传"
                    />
                    <Area
                      type="monotone"
                      dataKey="download"
                      stroke="#06b6d4"
                      fill="url(#downloadGradient)"
                      name="下载"
                    />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </div>

            {/* Recent Logins */}
            <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
              <div className="flex items-center justify-between mb-6">
                <div>
                  <h3 className="text-lg font-semibold text-white">最近登录</h3>
                  <p className="text-dark-400 text-sm">最近的登录活动</p>
                </div>
              </div>
              <div className="space-y-3">
                {recentLogins.map((login, index) => (
                  <div
                    key={index}
                    className="flex items-center justify-between p-3 bg-white dark:bg-slate-900/50 rounded-lg hover:bg-dark-900 transition-colors"
                  >
                    <div className="flex items-center gap-3">
                      <div className={`w-2 h-2 rounded-full ${
                        login.success ? 'bg-emerald-500' : 'bg-red-500'
                      }`} />
                      <div>
                        <p className="text-white font-medium">{login.username}</p>
                        <p className="text-dark-400 text-sm">{login.ip}</p>
                      </div>
                    </div>
                    <p className="text-dark-400 text-sm">{login.time}</p>
                  </div>
                ))}
              </div>
            </div>
          </div>
        )}

        {/* Quick Actions - 根据用户权限菜单动态生成 */}
        <div className="bg-dark-800 rounded-xl p-5 border border-dark-700">
          <h3 className="text-lg font-semibold text-white mb-4">快捷操作</h3>
          <div className="grid grid-cols-2 sm:grid-cols-4 gap-4">
            {quickActions.length > 0 ? (
              quickActions.map((item) => {
                const Icon = menuIconMap[item.icon] || Shield;
                return (
                  <button
                    key={item.path}
                    onClick={() => navigate(item.path)}
                    className="flex flex-col items-center gap-2 p-4 bg-white dark:bg-slate-900/50 rounded-lg hover:bg-dark-900 transition-colors"
                  >
                    <Icon className="w-6 h-6 text-primary-400" />
                    <span className="text-white text-sm">{item.label}</span>
                  </button>
                );
              })
            ) : (
              <p className="text-dark-400 text-sm col-span-4 text-center py-4">暂无可用操作</p>
            )}
          </div>
        </div>
      </div>
    </Layout>
  );
}
