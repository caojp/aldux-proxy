import { useState, useEffect, useRef, useCallback } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  Server,
  Power,
  Shield,
  Clock,
  Database,
  Globe,
  Settings,
  LogOut,
  Info,
  ChevronDown,
  Wifi,
  WifiOff,
  RefreshCw,
  Trash2,
  Copy,
  Download,
  Gauge,
  Zap,
  Check,
  AlertCircle,
  Loader2,
  ArrowDown,
  ArrowUp,
  Search,
  Activity,
  X,
  CheckCircle2,
  CalendarClock,
  MessageSquare,
  Router,
} from 'lucide-react';
import { useAppStore } from '../store';
import {
  connectProxy,
  disconnectProxy,
  getLogs,
  clearLogsAPI,
  fetchDashboardData,
  disconnectBeforeLogout,
  getRefreshedToken,
  checkTokenValid,
  cancelConnectRequest,
  getEventsUrl,
  getUserPreferences,
  getConnectionStatus,
  getTunTraffic,
} from '../utils/api';
import { formatBytes, formatDuration, formatDate, calculatePercentage } from '../utils';
import { ServerInfo, LogEntry, TunRuntimeStatus } from '../types';
import NetworkDiagnoseModal from '../components/NetworkDiagnoseModal';

/** 剩余天数（返回 null 表示无到期时间或解析失败） */
function daysRemaining(expiresAt: string | number): number | null {
  if (expiresAt === '' || expiresAt === null || expiresAt === undefined) return null;
  const date = typeof expiresAt === 'number'
    ? new Date(expiresAt * 1000)
    : new Date(expiresAt);
  const t = date.getTime();
  if (!Number.isFinite(t)) return null;
  return Math.ceil((t - Date.now()) / 86400000);
}

export default function Dashboard() {
  const navigate = useNavigate();

  const user = useAppStore((state) => state.user);
  const servers = useAppStore((state) => state.servers);
  const connection = useAppStore((state) => state.connection);
  const config = useAppStore((state) => state.config);
  const token = useAppStore((state) => state.token);
  const logs = useAppStore((state) => state.logs);
  const isLoggedIn = useAppStore((state) => state.isLoggedIn);
  const loading = useAppStore((state) => state.loading);
  const dashboardFetched = useAppStore((state) => state.dashboardFetched);

  const updateConfig = useAppStore((state) => state.updateConfig);
  const startConnecting = useAppStore((state) => state.startConnecting);
  const connectionSuccess = useAppStore((state) => state.connectionSuccess);
  const connectionFailed = useAppStore((state) => state.connectionFailed);
  const cancelConnecting = useAppStore((state) => state.cancelConnecting);
  const clearConnectionError = useAppStore((state) => state.clearConnectionError);
  const startDisconnecting = useAppStore((state) => state.startDisconnecting);
  const disconnectionSuccess = useAppStore((state) => state.disconnectionSuccess);
  const addLog = useAppStore((state) => state.addLog);
  const clearLogs = useAppStore((state) => state.clearLogs);
  const logout = useAppStore((state) => state.logout);
  const setLoading = useAppStore((state) => state.setLoading);
  const updateUserData = useAppStore((state) => state.updateUserData);
  const setServers = useAppStore((state) => state.setServers);
  const updateTrafficData = useAppStore((state) => state.updateTrafficData);
  const setDashboardFetched = useAppStore((state) => state.setDashboardFetched);

  const [selectedServer, setSelectedServer] = useState<ServerInfo | null>(null);
  const [serverDropdownOpen, setServerDropdownOpen] = useState(false);
  const [localLogs, setLocalLogs] = useState<string[]>([]);
  const [copied, setCopied] = useState(false);
  const [activeTab, setActiveTab] = useState<'overview' | 'logs'>('overview');
  const [connectionDuration, setConnectionDuration] = useState(0);
  const [autoReconnecting, setAutoReconnecting] = useState(false);
  const [fetchError, setFetchError] = useState<string | null>(null);
  const [autoScroll, setAutoScroll] = useState(true);
  // 日志过滤/搜索（P0 改造）：级别过滤 + 关键词搜索
  const [logFilterLevel, setLogFilterLevel] = useState<'all' | LogEntry['level']>('all');
  const [logKeyword, setLogKeyword] = useState('');
  const [showDiagnose, setShowDiagnose] = useState(false);
  // 节点延迟测速（P2 改造）：serverId -> 延迟 ms（null 表示不可达/未测出）
  const [latencyMap, setLatencyMap] = useState<Record<string, number | null>>({});
  const [speedTestRunning, setSpeedTestRunning] = useState(false);
  const [refreshing, setRefreshing] = useState(false);
  // TUN 模式（首页快捷开关）
  const [tunStatus, setTunStatus] = useState<TunRuntimeStatus>({
    supported: false,
    platform: '',
    enabled: false,
    starting: false,
    interfaceName: '',
    error: '',
  });
  const [tunLoading, setTunLoading] = useState(false);
  const [tunNotice, setTunNotice] = useState<{ type: 'success' | 'error' | 'info'; message: string } | null>(null);
  // TUN 会话实时流量（字节）
  const [tunTraffic, setTunTraffic] = useState({
    uploadTotal: 0,
    downloadTotal: 0,
    uploadRate: 0,
    downloadRate: 0,
  });
  const [loggingOut, setLoggingOut] = useState(false);
  const [lastUpdated, setLastUpdated] = useState<number | null>(null);
  const [toast, setToast] = useState<{ kind: 'error' | 'success' | 'info'; title: string; message: string } | null>(null);
  const [toastLeaving, setToastLeaving] = useState(false);

  const toastAutoTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const lastEmittedErrorRef = useRef<string>('');
  // 本次断开已弹过的通知分类（''=未弹，network/client=已弹），避免 SSE/轮询/主进程事件重复弹断开提醒
  const disconnectNoticeRef = useRef<string>('');
  // 已提醒过的流量阈值（80 / 90），避免每次刷新都重复提醒
  const trafficWarnLevelRef = useRef(0);
  // 最近一次成功连接的节点，用于睡眠唤醒后自动重连
  const lastConnectedServerRef = useRef<ServerInfo | null>(null);
  // 自动连接是否已尝试过（每次进入 Dashboard 只自动连一次）
  const autoConnectAttemptedRef = useRef(false);
  // 始终指向最新的 handleConnect，避免事件回调拿到过期的闭包
  const handleConnectRef = useRef<(server?: ServerInfo, reconnectGeneration?: number) => Promise<void>>(async () => {});
  // 始终指向最新的 handleDisconnect（托盘"断开连接"等事件回调使用）
  const handleDisconnectRef = useRef<() => Promise<void>>(async () => {});
  const reconnectGenerationRef = useRef(0);
  const reconnectAttemptRef = useRef(0);
  const logsEndRef = useRef<HTMLDivElement>(null);
  const logsContainerRef = useRef<HTMLDivElement>(null);
  // 供 SSE / 轮询回调读取最新连接状态，避免把状态写进 effect 依赖导致反复重建订阅
  const connectionRef = useRef(connection);
  connectionRef.current = connection;
  const serversRef = useRef(servers);
  serversRef.current = servers;
  const userRef = useRef(user);
  userRef.current = user;

  const serversArray = servers || [];

  useEffect(() => {
    if (serversArray.length > 0 && !selectedServer) {
      const server = config.selectedServer
        ? serversArray.find((s) => s.id === config.selectedServer)
        : serversArray[0];
      if (server) setSelectedServer(server);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [serversArray, config.selectedServer]);

  const clearToastTimer = () => {
    if (toastAutoTimerRef.current) {
      clearTimeout(toastAutoTimerRef.current);
      toastAutoTimerRef.current = null;
    }
  };

  // 取消自动重连展示状态（重连本身由 Go 后端执行，前端只负责展示与取消）。
  // 递增 generation 使任何进行中的旧连接尝试立即失效。
  const cancelAutoReconnect = () => {
    reconnectGenerationRef.current += 1;
    setAutoReconnecting(false);
  };

  useEffect(() => () => {
    reconnectGenerationRef.current += 1;
  }, []);

  const dismissToast = () => {
    if (!toast) return;
    clearToastTimer();
    setToastLeaving(true);
    window.setTimeout(() => {
      setToast(null);
      setToastLeaving(false);
    }, 180);
  };

  const showToast = (
    kind: 'error' | 'success' | 'info',
    title: string,
    message: string,
    { autoCloseMs = 4500 }: { autoCloseMs?: number } = {}
  ) => {
    clearToastTimer();
    setToastLeaving(false);
    setToast({ kind, title, message });
    if (autoCloseMs > 0) {
      toastAutoTimerRef.current = setTimeout(() => dismissToast(), autoCloseMs);
    }
  };

  // ── TUN 模式（首页快捷开关）──
  const refreshTunStatus = useCallback(async () => {
    if (!window.electronAPI?.getTunStatus) return;
    const st = await window.electronAPI.getTunStatus();
    if (st) setTunStatus(st);
  }, []);

  useEffect(() => {
    refreshTunStatus();
  }, [refreshTunStatus]);

  // 断开后后端会清理 TUN，同步一次界面状态
  useEffect(() => {
    if (!connection.connected) {
      refreshTunStatus();
      setTunNotice(null);
    }
  }, [connection.connected, refreshTunStatus]);

  // TUN 启用时每 2 秒拉一次上下行流量
  useEffect(() => {
    if (!tunStatus.enabled) {
      setTunTraffic({ uploadTotal: 0, downloadTotal: 0, uploadRate: 0, downloadRate: 0 });
      return;
    }
    let cancelled = false;
    const tick = async () => {
      const traffic = await getTunTraffic();
      if (!cancelled && traffic) {
        setTunTraffic({
          uploadTotal: traffic.uploadTotal,
          downloadTotal: traffic.downloadTotal,
          uploadRate: traffic.uploadRate,
          downloadRate: traffic.downloadRate,
        });
      }
    };
    tick();
    const timer = setInterval(tick, 2000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [tunStatus.enabled]);

  /**
   * 首页 TUN 开关：
   *   - 未连接：只记住偏好，连接成功后自动启用
   *   - 已连接：立即启用/停用；启用会弹管理员授权，且会先关闭系统代理
   */
  const handleToggleTun = async (enabled: boolean) => {
    updateConfig({ tunMode: enabled });
    setTunNotice(null);

    if (!window.electronAPI?.setTunMode) {
      setTunNotice({ type: 'error', message: '当前环境不支持 TUN 模式' });
      return;
    }
    if (!connection.connected) {
      setTunNotice({
        type: 'info',
        message: enabled ? '已开启：连接成功后自动启用 TUN' : '已关闭 TUN 模式',
      });
      return;
    }

    const port: number = config.proxyType === 'http' ? config.httpPort : config.socksPort;
    setTunLoading(true);
    setTunNotice({ type: 'info', message: enabled ? '正在请求管理员权限…' : '正在停用 TUN…' });
    try {
      if (enabled) {
        try {
          await window.electronAPI.setSystemProxy?.(false, port, config.proxyType);
        } catch {
          /* 主进程启用 TUN 时还会再清理一次 */
        }
      }

      const st = await window.electronAPI.setTunMode(enabled);
      if (st) setTunStatus(st);

      if (enabled && st?.enabled) {
        const detail = st.interfaceName ? ` (${st.interfaceName})` : '';
        setTunNotice({ type: 'success', message: `TUN 模式已启用${detail}` });
        addLog('info', `TUN 模式已启用${detail}`);
      } else if (enabled) {
        const msg = st?.error || '启用失败（可能取消了管理员授权）';
        setTunNotice({ type: 'error', message: msg });
        addLog('error', `TUN 启用失败: ${msg}`);
        // 回退到系统代理，避免完全断网
        try {
          await window.electronAPI.setSystemProxy?.(true, port, config.proxyType);
        } catch {
          /* 忽略 */
        }
      } else if (st?.error) {
        setTunNotice({ type: 'error', message: st.error });
        addLog('error', `TUN 停用失败: ${st.error}`);
      } else {
        setTunNotice({ type: 'success', message: 'TUN 模式已停用' });
        addLog('info', 'TUN 模式已停用');
        // 停用后仍保持连接 → 恢复系统代理
        try {
          await window.electronAPI.setSystemProxy?.(true, port, config.proxyType);
        } catch {
          /* 忽略 */
        }
      }
    } catch (e: any) {
      setTunNotice({ type: 'error', message: String(e?.message || e) });
    } finally {
      setTunLoading(false);
    }
  };

  // ── 数据刷新（问题 6）：把首次加载与定时刷新收敛到同一个函数 ──
  const refreshDashboardData = useCallback(
    async (opts: { silent?: boolean } = {}) => {
      const nodeApiUrl = config.nodeApiUrl || config.managerApiUrl;
      if (!nodeApiUrl) return;

      if (!opts.silent) setRefreshing(true);
      try {
        const data = await fetchDashboardData(nodeApiUrl, userRef.current, serversRef.current);
        if (data.user) {
          updateUserData(data.user);
          updateTrafficData(data.traffic.trafficTotal, data.traffic.trafficUsed, data.traffic.expiresAt);

          // 流量预警：跨过 80% / 90% 阈值时提醒一次
          if (useAppStore.getState().config.notifyOnTraffic) {
            const total = data.traffic.trafficTotal;
            const used = data.traffic.trafficUsed;
            if (total > 0) {
              const pct = Math.min(100, (used / total) * 100);
              const level = pct >= 90 ? 90 : pct >= 80 ? 80 : 0;
              if (level > trafficWarnLevelRef.current) {
                trafficWarnLevelRef.current = level;
                const text = `已使用 ${pct.toFixed(1)}% 流量（${formatBytes(used)} / ${formatBytes(total)}）`;
                showToast('info', '流量预警', text, { autoCloseMs: 8000 });
                window.electronAPI?.showNotification?.('Aldux Proxy - 流量预警', text);
              }
            }
          }
        }
        if (data.servers && data.servers.length > 0) setServers(data.servers);
        setLastUpdated(Date.now());
        setFetchError(null);
      } catch (err: any) {
        const msg = err?.message || '数据加载失败';
        setFetchError(msg);
        if (!opts.silent) addLog('warn', '数据刷新失败: ' + msg);
      } finally {
        if (!opts.silent) setRefreshing(false);
      }
    },
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [config.nodeApiUrl, config.managerApiUrl]
  );

  // 进入 Dashboard 时首次加载（只请求一次）
  useEffect(() => {
    if (!isLoggedIn) return;
    if (dashboardFetched) return;

    const loadDashboardData = async () => {
      const nodeApiUrl = config.nodeApiUrl || config.managerApiUrl;
      if (!nodeApiUrl) {
        setDashboardFetched(true);
        return;
      }
      setLoading(true, '正在加载数据...');
      try {
        await refreshDashboardData({ silent: true });
        addLog('info', '数据加载完成');
      } finally {
        setDashboardFetched(true);
        setLoading(false);
      }
    };

    loadDashboardData();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoggedIn]);

  // 定时刷新（问题 6）：窗口隐藏时暂停，恢复可见时立刻刷新一次
  useEffect(() => {
    if (!isLoggedIn) return;
    const seconds = Number(config.refreshInterval);
    if (!Number.isFinite(seconds) || seconds <= 0) return;

    const tick = () => {
      if (typeof document !== 'undefined' && document.hidden) return;
      refreshDashboardData({ silent: true });
    };

    const timer = window.setInterval(tick, seconds * 1000);
    const onVisibility = () => {
      if (!document.hidden) refreshDashboardData({ silent: true });
    };
    document.addEventListener('visibilitychange', onVisibility);

    return () => {
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [isLoggedIn, config.refreshInterval, refreshDashboardData]);

  // 加载用户偏好设置（首选节点、自动连接等）
  useEffect(() => {
    if (!isLoggedIn || !dashboardFetched) return;

    const loadPreferences = async () => {
      const nodeApiUrl = config.nodeApiUrl || config.managerApiUrl;
      if (!nodeApiUrl) return;
      try {
        const result = await getUserPreferences(nodeApiUrl);
        if (result.success && result.data) {
          const updates: Record<string, unknown> = {
            rememberPassword: result.data.remember_password,
            autoLogin: result.data.auto_login,
            autoConnect: result.data.auto_connect,
          };
          if (result.data.preferred_node) updates.selectedServer = result.data.preferred_node;
          updateConfig(updates);
        }
      } catch (err) {
        console.warn('Load preferences failed:', err);
      }
    };

    loadPreferences();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoggedIn, dashboardFetched]);

  // 自动连接（每次进入 Dashboard 只尝试一次，避免定时刷新触发重复连接）
  useEffect(() => {
    if (!config.autoConnect) return;
    if (autoConnectAttemptedRef.current) return;
    if (!isLoggedIn || !dashboardFetched) return;
    if (serversArray.length === 0) return;
    if (connection.connected || connection.connecting) return;

    const target = config.selectedServer
      ? serversArray.find((s) => s.id === config.selectedServer)
      : serversArray[0];
    if (!target) return;

    autoConnectAttemptedRef.current = true;
    setSelectedServer(target);

    const timer = setTimeout(() => {
      const state = useAppStore.getState();
      if (state.connection.connected || state.connection.connecting) return;
      addLog('info', `自动连接到节点: ${target.name}`);
      handleConnect(target);
    }, 800);

    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [config.autoConnect, config.selectedServer, serversArray, dashboardFetched, isLoggedIn]);

  useEffect(() => {
    if (!user) navigate('/login');
  }, [user, navigate]);

  // 连接错误 → toast + 原生通知 + 托盘提示
  useEffect(() => {
    const err = connection.errorMessage;
    if (!err) {
      lastEmittedErrorRef.current = '';
      return;
    }
    if (err === lastEmittedErrorRef.current) return;
    lastEmittedErrorRef.current = err;

    showToast('error', '连接失败', err, { autoCloseMs: 5500 });

    (async () => {
      try {
        if (window.electronAPI?.updateConnectionStatus) {
          await window.electronAPI.updateConnectionStatus(false, '', err, true as any);
        } else if (window.electronAPI?.showNotification) {
          await window.electronAPI.showNotification('Aldux Proxy - 连接失败', err);
        }
      } catch (e) {
        console.warn('[toast] failed to sync error to tray/native notification:', e);
      }
    })();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [connection.errorMessage]);

  useEffect(() => () => clearToastTimer(), []);

  // 连接状态 → 托盘 / 原生通知（受「通知设置」开关控制）
  useEffect(() => {
    try {
      if (connection.connected && connection.currentServer) {
        lastConnectedServerRef.current = connection.currentServer;
        window.electronAPI?.updateConnectionStatus?.(
          true,
          connection.currentServer.name,
          '',
          false as any,
          !config.notifyOnConnect as any
        );
      } else if (!connection.connected) {
        const err = connection.errorMessage;
        const silent = err ? false : !config.notifyOnDisconnect;
        window.electronAPI?.updateConnectionStatus?.(false, '', err || '', !err as any, silent as any);
      }
    } catch (err) {
      console.error('Update connection status error:', err);
    }
  }, [
    connection.connected,
    connection.currentServer,
    connection.errorMessage,
    config.notifyOnConnect,
    config.notifyOnDisconnect,
  ]);

  // ── SSE 实时推送（问题 5）：订阅只建立一次，用 ref 读取最新状态 ──
  useEffect(() => {
    if (!isLoggedIn) return;
    let eventSource: EventSource | null = null;
    let cancelled = false;

    const connectSSE = async () => {
      try {
        const url = await getEventsUrl();
        if (cancelled) return;

        try {
          const logData = await getLogs();
          if (!cancelled) setLocalLogs(logData.logs);
        } catch (e) {
          console.warn('[SSE] initial log fetch failed:', e);
        }

        eventSource = new EventSource(url);

        // SSE 断线重连期间后端推送的日志不会自动补发。
        // 后端每次（重）连上都会先发一份日志快照，这里整体替换本地日志，
        // 避免"掉线那一刻的断开原因因为没有 SSE 连接而永久丢失"。
        eventSource.addEventListener('logs', (e: MessageEvent) => {
          try {
            const data = JSON.parse(e.data);
            if (Array.isArray(data)) {
              setLocalLogs(data.map((item) => String(item)).slice(-500));
            }
          } catch (err) {
            console.warn('[SSE] log snapshot parse failed:', err);
          }
        });

        eventSource.addEventListener('status', (e: MessageEvent) => {
          try {
            const data = JSON.parse(e.data);
            const cur = connectionRef.current;
            if (data.connected && !cur.connected) {
              cancelAutoReconnect();
              connectionSuccess();
              // 自动重连/后端恢复连接后补齐"服务器信息"显示（connectionSuccess 不清不设 currentServer）
              if (!useAppStore.getState().connection.currentServer && lastConnectedServerRef.current) {
                useAppStore.getState().restoreServer(lastConnectedServerRef.current);
              }
              disconnectNoticeRef.current = '';
              refreshDashboardData({ silent: true });
            } else if (!data.connected && cur.connected) {
              disconnectionSuccess();
              // 掉线瞬间的日志可能因 SSE 抖动或推送缓冲丢弃而缺失，主动补拉一次完整日志。
              void getLogs()
                .then((logData) => {
                  if (!cancelled) setLocalLogs(logData.logs);
                })
                .catch(() => {});
              const kind = typeof data.kind === 'string' ? data.kind : '';
              const reconnecting = data.reconnecting === true;
              const reason = typeof data.reason === 'string' && data.reason ? data.reason : '';
              const cfg = useAppStore.getState().config;

              // 后端网络诊断中（kind 尚未判定）：先不弹具体断开文案，等后续状态确认后补弹
              if (!kind) {
                setAutoReconnecting(reconnecting);
                refreshDashboardData({ silent: true });
                return;
              }

              // 自动重连由 Go 后端执行，前端只做状态展示与弹窗。
              if (reconnecting) {
                setAutoReconnecting(true);
                if (cfg.notifyOnDisconnect) {
                  showToast('info', '正在自动重连', '连接已中断，正在自动重连到最近节点…', { autoCloseMs: 6000 });
                }
              } else if (kind === 'network') {
                setAutoReconnecting(false);
                if (cfg.notifyOnDisconnect) {
                  showToast('error', '网络连接异常', '网络连接异常，请检查本地网络后重试', { autoCloseMs: 8000 });
                  window.electronAPI?.showNotification?.(
                    'Aldux Proxy - 网络连接异常',
                    '网络连接异常，请检查本地网络后重试'
                  );
                }
                disconnectNoticeRef.current = 'network';
              } else {
                setAutoReconnecting(false);
                if (cfg.notifyOnDisconnect) {
                  showToast(
                    'error',
                    '代理连接已断开',
                    reason || '本地代理与节点之间的连接已中断，请重新连接'
                  );
                  window.electronAPI?.showNotification?.(
                    'Aldux Proxy - 连接已断开',
                    reason || '本地代理与节点之间的连接已中断'
                  );
                }
                disconnectNoticeRef.current = 'client';
              }
              refreshDashboardData({ silent: true });
            } else if (!data.connected && !cur.connected) {
              // 两侧都断开：同步后端"自动重连中"状态（SSE 中途恢复时补上）；
              // 若首次断开时 kind 尚在诊断（未弹窗），这里按最终 kind 补弹一次
              setAutoReconnecting(data.reconnecting === true);
              if (
                !data.reconnecting &&
                (data.kind === 'network' || data.kind === 'client') &&
                !disconnectNoticeRef.current
              ) {
                const cfg = useAppStore.getState().config;
                if (cfg.notifyOnDisconnect) {
                  if (data.kind === 'network') {
                    showToast('error', '网络连接异常', '网络连接异常，请检查本地网络后重试', { autoCloseMs: 8000 });
                    window.electronAPI?.showNotification?.('Aldux Proxy - 网络连接异常', '网络连接异常，请检查本地网络后重试');
                  } else {
                    const r = typeof data.reason === 'string' && data.reason ? data.reason : '';
                    showToast('error', '代理连接已断开', r || '本地代理与节点之间的连接已中断，请重新连接', { autoCloseMs: 8000 });
                    window.electronAPI?.showNotification?.('Aldux Proxy - 连接已断开', r || '本地代理与节点之间的连接已中断');
                  }
                  disconnectNoticeRef.current = data.kind;
                }
              }
            }
          } catch (err) {
            console.error('[SSE] status parse error:', err);
          }
        });

        eventSource.addEventListener('log', (e: MessageEvent) => {
          try {
            const data = JSON.parse(e.data);
            const entry = `[${data.timestamp}] [${data.level}] ${data.message}`;
            setLocalLogs((prev) => [...prev, entry].slice(-500));
          } catch (err) {
            console.error('[SSE] log parse error:', err);
          }
        });

        // 流量实时推送：后端连接期间每 10s 拉取 profile，变化时推送 traffic 事件
        eventSource.addEventListener('traffic', (e: MessageEvent) => {
          try {
            const data = JSON.parse(e.data);
            if (typeof data.trafficTotal === 'number' && typeof data.trafficUsed === 'number') {
              const curUser = useAppStore.getState().user;
              updateTrafficData(
                data.trafficTotal,
                data.trafficUsed,
                curUser?.expiresAt ?? data.expiresAt ?? 0
              );
            }
          } catch (err) {
            console.error('[SSE] traffic parse error:', err);
          }
        });

        eventSource.onerror = () => {
          console.warn('[SSE] connection error, browser will retry automatically');
        };
      } catch (err) {
        console.error('[SSE] failed to connect:', err);
      }
    };

    connectSSE();

    return () => {
      cancelled = true;
      if (eventSource) {
        eventSource.close();
        eventSource = null;
      }
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoggedIn]);

  // ── 状态轮询兜底（问题 5）：SSE 掉线时仍能发现"其实已经断开" ──
  useEffect(() => {
    if (!isLoggedIn) return;
    let cancelled = false;

    const check = async () => {
      if (cancelled || document.hidden) return;
      const cur = useAppStore.getState().connection;
      if (cur.connecting || cur.disconnecting) return;
      try {
        const st = await getConnectionStatus();
        // 本地后端不可达时不做任何判断，避免把"后端没响应"误报成"已断开"
        if (!st.ok) return;
        const latest = useAppStore.getState().connection;
        if (st.connected && !latest.connected && !latest.connecting) {
          cancelAutoReconnect();
          connectionSuccess();
          // 自动重连/后端恢复连接后补齐"服务器信息"显示
          if (!useAppStore.getState().connection.currentServer && lastConnectedServerRef.current) {
            useAppStore.getState().restoreServer(lastConnectedServerRef.current);
          }
          disconnectNoticeRef.current = '';
        } else if (!st.connected && latest.connected) {
          disconnectionSuccess();
          const cfg = useAppStore.getState().config;
          // 后端网络诊断中（kind 尚未判定）：先不弹具体断开文案，等后续状态确认后补弹
          if (!st.kind) {
            setAutoReconnecting(st.reconnecting);
            return;
          }
          if (st.reconnecting) {
            setAutoReconnecting(true);
            if (cfg.notifyOnDisconnect) {
              showToast('info', '正在自动重连', '连接已中断，正在自动重连到最近节点…', { autoCloseMs: 6000 });
            }
          } else if (st.kind === 'network') {
            setAutoReconnecting(false);
            if (cfg.notifyOnDisconnect) {
              showToast('error', '网络连接异常', '网络连接异常，请检查本地网络后重试', { autoCloseMs: 8000 });
              window.electronAPI?.showNotification?.(
                'Aldux Proxy - 网络连接异常',
                '网络连接异常，请检查本地网络后重试'
              );
            }
            disconnectNoticeRef.current = 'network';
          } else {
            setAutoReconnecting(false);
            if (cfg.notifyOnDisconnect) {
              showToast(
                'error',
                '代理连接已断开',
                st.reason || '本地代理与节点之间的连接已中断，请重新连接'
              );
              window.electronAPI?.showNotification?.(
                'Aldux Proxy - 连接已断开',
                st.reason || '本地代理与节点之间的连接已中断'
              );
            }
            disconnectNoticeRef.current = 'client';
          }
        } else if (!st.connected && !latest.connected) {
          // 两侧都断开：同步后端"自动重连中"状态（SSE 丢失时的兜底）；
          // 首次断开时 kind 尚在诊断未弹窗 → 这里按最终 kind 补弹一次
          setAutoReconnecting(st.reconnecting);
          if (!st.reconnecting && (st.kind === 'network' || st.kind === 'client')) {
            const cfg = useAppStore.getState().config;
            if (cfg.notifyOnDisconnect && !disconnectNoticeRef.current) {
              if (st.kind === 'network') {
                showToast('error', '网络连接异常', '网络连接异常，请检查本地网络后重试', { autoCloseMs: 8000 });
                window.electronAPI?.showNotification?.('Aldux Proxy - 网络连接异常', '网络连接异常，请检查本地网络后重试');
              } else {
                showToast('error', '代理连接已断开', st.reason || '本地代理与节点之间的连接已中断，请重新连接', { autoCloseMs: 8000 });
                window.electronAPI?.showNotification?.('Aldux Proxy - 连接已断开', st.reason || '本地代理与节点之间的连接已中断');
              }
              disconnectNoticeRef.current = st.kind;
            }
          }
        }
      } catch {
        // 本地后端不可达时忽略，避免误报
      }
    };

    const timer = window.setInterval(check, 5000);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoggedIn]);

  // ── 主进程事件：睡眠 / 唤醒 / 隧道断开 / 代理清理（问题 4、5）──
  useEffect(() => {
    if (!isLoggedIn) return;
    if (!window.electronAPI?.onAppEvent) return;

    const off = window.electronAPI.onAppEvent((payload) => {
      switch (payload.type) {
        case 'power-suspend': {
          cancelAutoReconnect();
          addLog('warn', '系统即将睡眠，已关闭代理连接');
          if (payload.wasConnected) {
            // 立刻把 UI 切到未连接，避免唤醒后界面仍显示"已连接"
            disconnectionSuccess();
          }
          break;
        }

        case 'power-resume': {
          addLog('info', payload.message || '系统已唤醒');
          const state = useAppStore.getState();
          if (!payload.wasConnected || !state.config.autoReconnectOnWake) break;
          if (state.connection.connected || state.connection.connecting) break;

          const target =
            lastConnectedServerRef.current ||
            (state.config.selectedServer
              ? state.servers.find((s) => s.id === state.config.selectedServer)
              : state.servers[0]);

          if (!target) {
            addLog('warn', '唤醒后未找到可用节点，请手动连接');
            break;
          }

          showToast('info', '系统已唤醒', `正在自动重连到 ${target.name}…`, { autoCloseMs: 6000 });
          // 稍等网络栈恢复后再发起连接
          window.setTimeout(() => {
            const s = useAppStore.getState();
            if (s.connection.connected || s.connection.connecting) return;
            handleConnectRef.current(target).catch((e) =>
              console.warn('[power-resume] auto reconnect failed:', e)
            );
          }, 2500);
          break;
        }

        case 'tunnel-lost': {
          addLog('error', payload.message || '本地代理与节点之间的连接已中断');
          disconnectionSuccess();
          // SSE/轮询已弹过断开提醒则不重复弹
          if (disconnectNoticeRef.current) break;
          if (useAppStore.getState().config.notifyOnDisconnect) {
            const isNetwork = payload.kind === 'network';
            showToast(
              'error',
              isNetwork ? '网络连接异常' : '代理连接已断开',
              payload.message || '本地代理与节点之间的连接已中断，请重新连接'
            );
            disconnectNoticeRef.current = isNetwork ? 'network' : 'client';
          }
          break;
        }

        case 'backend-down': {
          addLog('error', payload.message || '本地代理服务无响应');
          disconnectionSuccess();
          break;
        }

        case 'proxy-cleaned': {
          addLog('warn', payload.message || '检测到残留的系统代理，已自动关闭以恢复上网');
          showToast('info', '已恢复网络', payload.message || '检测到残留的系统代理，已自动关闭', { autoCloseMs: 6000 });
          break;
        }

        // 托盘快捷操作：连接 / 断开（P1 改造）
        case 'tray-connect': {
          const state = useAppStore.getState();
          if (state.connection.connected || state.connection.connecting) break;
          const target =
            lastConnectedServerRef.current ||
            (state.config.selectedServer
              ? state.servers.find((s) => s.id === state.config.selectedServer)
              : state.servers[0]);
          if (!target) {
            addLog('warn', '未找到可用节点，请打开窗口手动选择');
            showToast('error', '无法连接', '未找到可用节点，请在窗口中选择服务器', { autoCloseMs: 6000 });
            break;
          }
          addLog('info', `托盘触发连接：${target.name}`);
          handleConnectRef.current(target).catch((e) =>
            console.warn('[tray-connect] connect failed:', e)
          );
          break;
        }

        case 'tray-disconnect': {
          const state = useAppStore.getState();
          if (!state.connection.connected && !state.connection.connecting) break;
          addLog('info', '托盘触发断开连接');
          handleDisconnectRef.current().catch((e) =>
            console.warn('[tray-disconnect] disconnect failed:', e)
          );
          break;
        }
      }
    });

    return off;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoggedIn]);

  // 连接时长计时
  useEffect(() => {
    let durationInterval: ReturnType<typeof setInterval> | undefined;
    if (connection.connected && connection.startTime) {
      durationInterval = setInterval(() => {
        setConnectionDuration(Date.now() - connection.startTime!);
      }, 1000);
    } else {
      setConnectionDuration(0);
    }
    return () => {
      if (durationInterval) clearInterval(durationInterval);
    };
  }, [connection.connected, connection.startTime]);

  useEffect(() => {
    if (autoScroll && logsEndRef.current) {
      logsEndRef.current.scrollIntoView({ behavior: 'smooth' });
    }
  }, [localLogs, logs, autoScroll]);

  const handleLogsScroll = () => {
    if (!logsContainerRef.current) return;
    const { scrollTop, scrollHeight, clientHeight } = logsContainerRef.current;
    setAutoScroll(scrollHeight - scrollTop - clientHeight < 50);
  };

  // 统一的回滚：先同步恢复 UI 状态，再后台清理进程与系统代理
  const rollbackConnecting = async (reason: string, { userCancel = false }: { userCancel?: boolean } = {}) => {
    try { cancelConnectRequest(); } catch { /* noop */ }

    if (userCancel) {
      addLog('warn', `已取消连接 (${reason})`);
      cancelConnecting('');
    } else {
      addLog('error', `连接失败，已执行回滚: ${reason}`);
      connectionFailed(reason);
    }

    (async () => {
      try {
        await Promise.race([
          disconnectProxy(),
          new Promise((_, reject) => setTimeout(() => reject(new Error('disconnect timeout')), 5000)),
        ]);
      } catch (e) {
        console.warn('[rollback] disconnectProxy failed/timed out, continuing cleanup:', e);
      }
      try {
        if (window.electronAPI?.setSystemProxy) {
          const proxyPort: number = config.proxyType === 'http' ? config.httpPort : config.socksPort;
          const proxyType: 'http' | 'socks5' = config.proxyType;
          await window.electronAPI.setSystemProxy(false, proxyPort, proxyType).catch(() => {});
        }
      } catch (e) {
        console.warn('[rollback] setSystemProxy(false) failed:', e);
      }
    })().catch((e) => console.warn('[rollback] background cleanup error:', e));
  };

  const handleCancelConnect = async () => {
    if (!connection.connecting) return;
    cancelAutoReconnect();
    addLog('warn', '用户手动取消连接，正在回滚...');
    await rollbackConnecting('用户手动取消', { userCancel: true });
  };

  const handleConnect = async (serverOverride?: ServerInfo, reconnectGeneration?: number) => {
    const target = serverOverride || selectedServer;
    if (!target || !user) {
      addLog('error', '请先选择服务器节点');
      return;
    }
    if (reconnectGeneration !== undefined && reconnectGeneration !== reconnectGenerationRef.current) return;
    clearConnectionError();

    const nodeApiUrl = config.nodeApiUrl || config.managerApiUrl;
    if (nodeApiUrl) {
      addLog('info', '正在验证登录凭证...');
      try {
        const tokenCheck = await checkTokenValid(nodeApiUrl);
        if (!tokenCheck.valid) {
          const msg = `登录凭证已过期，请重新登录 (${tokenCheck.message || 'Token invalid'})`;
          addLog('error', msg);
          connectionFailed(msg);
          // 回到登录页前必须先断开，避免代理残留在后台
          await disconnectBeforeLogout().catch(() => {});
          logout();
          setTimeout(() => navigate('/login', { replace: true }), 500);
          return;
        }
      } catch (checkErr) {
        console.warn('Token check failed, proceeding to connect:', checkErr);
        addLog('warn', '凭证验证网络异常，尝试继续连接...');
      }
    }

    if (reconnectGeneration !== undefined && reconnectGeneration !== reconnectGenerationRef.current) return;
    startConnecting(target);
    addLog('info', `正在连接到服务器: ${target.name}...`);

    let timedOut = false;
    const timeoutId = setTimeout(() => {
      timedOut = true;
      const msg = '连接超时（30 秒未完成），已自动取消并回滚';
      addLog('error', msg);
      rollbackConnecting(msg).catch((e) => console.warn('timeout rollback error:', e));
    }, 30000);

    try {
      const result = await connectProxy({
        serverId: target.id,
        serverName: target.name,
        serverAddress: target.address,
        serverPort: target.port,
        serverWsPath: target.wsPath,
        nodeApiUrl: config.nodeApiUrl,
        managerApiUrl: config.managerApiUrl,
        socksPort: config.socksPort,
        httpPort: config.httpPort,
        proxyType: config.proxyType,
      });

      if (timedOut) {
        clearTimeout(timeoutId);
        return;
      }
      clearTimeout(timeoutId);

      if (result.success) {
        addLog('info', `成功连接到: ${target.name}`);
        cancelAutoReconnect();
        lastConnectedServerRef.current = target;
        reconnectAttemptRef.current = 0;
        connectionSuccess();
        updateConfig({ selectedServer: target.id });

        try {
          const tokenResult = await getRefreshedToken();
          if (tokenResult.success && tokenResult.token && tokenResult.token !== token) {
            addLog('info', 'Token 已更新');
            localStorage.setItem('aldux-proxy-token', tokenResult.token);
          }
        } catch (err) {
          console.warn('Failed to check refreshed token:', err);
        }

        // 连接成功后按用户选择接管流量：TUN 模式与系统代理互斥
        const proxyPort: number = config.proxyType === 'http' ? config.httpPort : config.socksPort;
        const proxyType: 'http' | 'socks5' = config.proxyType;
        if (config.tunMode && window.electronAPI?.setTunMode) {
          addLog('info', '正在启用 TUN 模式（需要管理员授权）…');
          try {
            const tunResult = await window.electronAPI.setTunMode(true);
            if (tunResult) setTunStatus(tunResult);
            if (tunResult?.enabled) {
              const detail = tunResult.interfaceName ? ` (${tunResult.interfaceName})` : '';
              addLog('info', `TUN 模式已启用${detail}`);
            } else {
              const msg = tunResult?.error || '未知错误';
              addLog('warn', `TUN 启用失败: ${msg}，回退到系统代理`);
              const fallback = await window.electronAPI.setSystemProxy?.(true, proxyPort, proxyType);
              if (fallback) {
                addLog('info', `系统代理已启用 (${config.proxyType.toUpperCase()} 127.0.0.1:${proxyPort})`);
              }
            }
          } catch (err) {
            addLog('warn', 'TUN 启用异常: ' + (err as Error).message);
          }
        } else {
          try {
            if (window.electronAPI?.setSystemProxy) {
              const proxyResult = await window.electronAPI.setSystemProxy(true, proxyPort, proxyType);
              if (proxyResult) {
                addLog('info', `系统代理已启用 (${config.proxyType.toUpperCase()} 127.0.0.1:${proxyPort})`);
              } else {
                addLog('warn', '系统代理配置失败，请手动配置代理');
              }
            } else {
              addLog('warn', '系统代理配置不可用');
            }
          } catch (err) {
            addLog('warn', '系统代理配置失败: ' + (err as Error).message);
          }
        }

        // 连接成功后立即刷新一次数据
        refreshDashboardData({ silent: true });
      } else {
        const msg = String(result.message || '未知错误');
        const lowMsg = msg.toLowerCase();
        const isAuthError =
          (lowMsg.includes('token') &&
            (lowMsg.includes('expired') || lowMsg.includes('invalid') || lowMsg.includes('unauthorized'))) ||
          lowMsg.includes('401') ||
          lowMsg.includes('unauthorized') ||
          lowMsg.includes('认证失败');

        addLog('error', `连接失败: ${msg}`);
        await rollbackConnecting(msg);

        if (isAuthError) {
          addLog('error', '登录凭证已失效，请重新登录');
          logout();
          setTimeout(() => navigate('/login', { replace: true }), 500);
        }
      }
    } catch (err: any) {
      clearTimeout(timeoutId);
      if (timedOut) return;
      const errMsg = String(err?.message || '未知异常');
      addLog('error', `连接异常: ${errMsg}`);
      await rollbackConnecting(errMsg);

      const lowMsg = errMsg.toLowerCase();
      if (
        (lowMsg.includes('token') && (lowMsg.includes('expired') || lowMsg.includes('invalid'))) ||
        lowMsg.includes('401') ||
        lowMsg.includes('unauthorized')
      ) {
        addLog('error', '登录凭证已失效，请重新登录');
        logout();
        setTimeout(() => navigate('/login', { replace: true }), 500);
      }
    }
  };

  // 让事件回调始终能拿到最新的 handleConnect
  handleConnectRef.current = handleConnect;

  const handleDisconnect = async () => {
    cancelAutoReconnect();
    startDisconnecting();
    addLog('info', '正在断开连接...');

    try {
      // 先停用 TUN（若有），再关闭系统代理，最后断开隧道
      try {
        if (window.electronAPI?.setTunMode) {
          const tunResult = await window.electronAPI.setTunMode(false);
          if (tunResult) setTunStatus(tunResult);
          if (tunResult?.error) {
            addLog('warn', `TUN 停用失败: ${tunResult.error}`);
          } else if (tunResult && !tunResult.enabled) {
            addLog('info', 'TUN 模式已停用');
          }
        }
      } catch (err) {
        addLog('warn', 'TUN 停用异常: ' + (err as Error).message);
      }

      try {
        if (window.electronAPI?.setSystemProxy) {
          const proxyPort: number = config.proxyType === 'http' ? config.httpPort : config.socksPort;
          const proxyType: 'http' | 'socks5' = config.proxyType;
          await window.electronAPI.setSystemProxy(false, proxyPort, proxyType);
          addLog('info', '系统代理已关闭');
        }
      } catch (err) {
        addLog('warn', '系统代理关闭失败: ' + (err as Error).message);
      }

      const result = await disconnectProxy();
      if (result.success) {
        addLog('info', '已断开连接');
        disconnectionSuccess();
        refreshDashboardData({ silent: true });
      } else {
        addLog('error', `断开失败: ${result.message}`);
      }
    } catch (err: any) {
      addLog('error', `断开异常: ${err.message}`);
    }
  };

  // 让事件回调（托盘断开等）始终能拿到最新的 handleDisconnect
  handleDisconnectRef.current = handleDisconnect;

  const handleCancelAutoReconnect = async () => {
    if (!autoReconnecting) return;
    cancelAutoReconnect();
    addLog('info', '已取消自动重连');
    if (useAppStore.getState().connection.connecting) {
      await handleCancelConnect();
      return;
    }
    await handleDisconnect();
    if (useAppStore.getState().connection.disconnecting) {
      disconnectionSuccess();
    }
  };

  /**
   * 退出登录：必须先断开代理并关闭系统代理，否则回到登录页后代理仍在后台跑，
   * 系统代理还会指向一个没人管的本地端口。
   *
   * 断开动作交给主进程统一执行（prepareLogout），比渲染层自己拼
   * setSystemProxy + axios disconnect 可靠 —— 后者在 logout() 清空 store/token
   * 之后会失去上下文，失败也无从感知。
   */
  const handleLogout = async () => {
    if (loggingOut) return;
    cancelAutoReconnect();
    setLoggingOut(true);

    const needsDisconnect =
      connection.connected || connection.connecting || connection.disconnecting;
    if (needsDisconnect) {
      addLog('info', '正在断开代理连接...');
      startDisconnecting();
    }

    try {
      if (window.electronAPI?.prepareLogout) {
        const r = await disconnectBeforeLogout(6000);
        if (needsDisconnect) {
          addLog(r.ok ? 'info' : 'warn', r.ok ? `已断开：${r.detail}` : `断开未完全成功：${r.detail}`);
        }
      } else if (needsDisconnect) {
        // 兜底：拿不到主进程能力时退回渲染层断开流程
        await handleDisconnect();
      }
    } catch (err: any) {
      addLog('error', `断开异常: ${err?.message || err}`);
    } finally {
      // 无论断开是否完全成功都放行 —— 绝不把用户困在"退不出去"的状态里
      updateConfig({ autoLogin: false });
      setLoggingOut(false);
      logout();
      navigate('/login', { replace: true });
    }
  };

  const buildLogsText = () => [
    ...localLogs,
    ...logs.map((l) => `[${l.timestamp}] [${l.level.toUpperCase()}] ${l.message}`),
  ].join('\n');

  const handleCopyLogs = async () => {
    const allLogs = buildLogsText();
    await navigator.clipboard.writeText(allLogs);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  // P2 改造：导出日志到文件（主进程 save dialog + 写盘）
  const handleExportLogs = async () => {
    if (!window.electronAPI?.exportLogs) {
      showToast('error', '导出失败', '当前环境不支持日志导出');
      return;
    }
    const r = await window.electronAPI.exportLogs(buildLogsText());
    if (r?.success) {
      addLog('info', `日志已导出：${r.path}`);
      showToast('success', '日志已导出', `已保存到 ${r.path}`, { autoCloseMs: 6000 });
    } else if (r?.canceled) {
      // 用户取消，不提示
    } else {
      showToast('error', '导出失败', r?.message || '未知错误');
    }
  };

  // P2 改造：节点延迟测速（主进程 TCP 3 次计时取均值，并行测全部节点）
  const handleSpeedTest = async () => {
    if (!window.electronAPI?.measureNodeLatency) {
      showToast('error', '测速失败', '当前环境不支持延迟测速');
      return;
    }
    if (serversArray.length === 0) return;
    setSpeedTestRunning(true);
    addLog('info', `开始测速：${serversArray.length} 个节点`);
    const results: Record<string, number | null> = {};
    await Promise.all(
      serversArray.map(async (s) => {
        try {
          const r = await window.electronAPI!.measureNodeLatency!(s.address, s.port);
          results[s.id] = r?.success ? r.latency : null;
        } catch {
          results[s.id] = null;
        }
      })
    );
    setLatencyMap(results);
    setSpeedTestRunning(false);
    const ok = Object.values(results).filter((v) => v !== null).length;
    addLog('info', `测速完成：${ok}/${serversArray.length} 个节点可达`);
    showToast('info', '测速完成', `${ok}/${serversArray.length} 个节点可达，已按延迟排序，可一键连接最快节点`, {
      autoCloseMs: 6000,
    });
  };

  // 连接延迟最低的可达节点
  const handleConnectFastest = async () => {
    const reachable = serversArray
      .map((s) => ({ server: s, latency: latencyMap[s.id] ?? null }))
      .filter((x) => x.latency !== null)
      .sort((a, b) => (a.latency as number) - (b.latency as number));
    if (reachable.length === 0) {
      showToast('info', '没有可达节点', '请先点击「测速」，或手动选择节点后连接');
      return;
    }
    const fastest = reachable[0];
    setSelectedServer(fastest.server);
    addLog('info', `自动选择最快节点：${fastest.server.name}（${fastest.latency}ms）`);
    if (!connection.connected && !connection.connecting) {
      await handleConnect(fastest.server);
    } else {
      showToast('info', '已选择最快节点', `当前已连接，下次重连将使用 ${fastest.server.name}`);
    }
  };

  const getLogLevel = (log: string): string => {
    if (log.includes('[ERROR]') || log.includes('error')) return 'error';
    if (log.includes('[WARN]') || log.includes('warn')) return 'warn';
    if (log.includes('[DEBUG]') || log.includes('debug')) return 'debug';
    return 'info';
  };

  const formatServerAddress = (address: string, port: number): string => {
    if (!address || address.trim() === '' || address.trim() === ':') return '地址格式异常';
    return `${address}:${port}`;
  };

  const isUnlimitedTraffic = !!user && user.trafficTotal === 0;
  const trafficPercentage = isUnlimitedTraffic ? 0 : user ? calculatePercentage(user.trafficUsed, user.trafficTotal) : 0;
  const remainingDays = user ? daysRemaining(user.expiresAt) : null;
  const proxyPort = config.proxyType === 'http' ? config.httpPort : config.socksPort;
  const connectionLabel = connection.connected
    ? '已连接'
    : connection.disconnecting
    ? '断开中...'
    : autoReconnecting
    ? '自动重连'
    : connection.connecting
    ? '连接中'
    : '断开';

  const lastUpdatedText = lastUpdated
    ? `更新于 ${new Date(lastUpdated).toLocaleTimeString('zh-CN', { hour12: false })}`
    : '尚未更新';

  return (
    <div className="h-screen flex flex-col app-bg">
      {/* 退出登录中：全屏遮罩，避免用户在断开完成前继续操作 */}
      {loggingOut && (
        <div className="overlay-in fixed inset-0 z-50 flex items-center justify-center" style={{ background: 'rgb(var(--bg-app) / 0.72)', backdropFilter: 'blur(2px)' }}>
          <div className="card-raised px-6 py-5 flex items-center gap-3">
            <RefreshCw size={20} className="animate-spin" style={{ color: 'rgb(var(--brand))' }} />
            <div>
              <div className="text-sm font-medium text-fg-primary">正在断开代理连接…</div>
              <div className="text-xs text-fg-secondary mt-0.5">正在关闭本地代理进程并还原系统代理设置</div>
            </div>
          </div>
        </div>
      )}

      {/* 顶部提示 */}
      {toast && (
        <div className={`toast-top-center toast-${toast.kind} ${toastLeaving ? 'toast-leaving' : ''} rounded-xl px-4 py-3 shadow-2xl`}>
          <div className="flex items-start gap-3">
            <div className="mt-0.5 shrink-0" style={{
              color: toast.kind === 'error' ? 'rgb(var(--danger))' : toast.kind === 'success' ? 'rgb(var(--ok))' : 'rgb(var(--info))',
            }}>
              {toast.kind === 'error' ? <AlertCircle size={18} /> : toast.kind === 'success' ? <CheckCircle2 size={18} /> : <Info size={18} />}
            </div>
            <div className="min-w-0 flex-1">
              <div className="text-sm font-medium leading-5 text-fg-primary">{toast.title}</div>
              {toast.message && (
                <div className="text-[12.5px] leading-5 text-fg-secondary break-words whitespace-pre-wrap mt-0.5">
                  {toast.message}
                </div>
              )}
            </div>
            <button onClick={dismissToast} className="mt-0.5 shrink-0 text-fg-tertiary hover:text-fg-primary transition" title="关闭">
              <X size={16} />
            </button>
          </div>
        </div>
      )}

      {/* ── 顶栏 ── */}
      <header className="app-header shrink-0 border-b border-line-subtle px-6 py-3">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-3">
            <div
              className="w-10 h-10 rounded-xl flex items-center justify-center"
              style={{ background: 'rgb(var(--brand))', color: 'rgb(var(--brand-fg))' }}
            >
              <Shield size={20} />
            </div>
            <div>
              <h1 className="text-base font-semibold text-fg-primary leading-tight">Aldux Proxy</h1>
              <p className="text-xs text-fg-tertiary">安全代理客户端</p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            {loading && (
              <div className="chip chip-info">
                <Loader2 size={13} className="animate-spin" />
                加载中
              </div>
            )}
            <button
              onClick={() => refreshDashboardData()}
              disabled={refreshing}
              className="btn btn-ghost !px-3 !py-2 text-xs"
              title={`手动刷新数据（${lastUpdatedText}）`}
            >
              <RefreshCw size={15} className={refreshing ? 'animate-spin' : ''} />
              刷新
            </button>
            <span className="hidden lg:inline text-xs text-fg-tertiary mr-1">{lastUpdatedText}</span>
            <button onClick={() => setShowDiagnose(true)} className="icon-btn" title="网络诊断">
              <Activity size={19} />
            </button>
            <button onClick={() => navigate('/feedback')} className="icon-btn" title="意见反馈">
              <MessageSquare size={19} />
            </button>
            <button onClick={() => navigate('/settings')} className="icon-btn" title="设置">
              <Settings size={19} />
            </button>
            <button onClick={() => navigate('/about')} className="icon-btn" title="关于">
              <Info size={19} />
            </button>
            <button
              onClick={handleLogout}
              disabled={loggingOut}
              className="icon-btn icon-btn-danger"
              title={loggingOut ? '正在断开代理连接…' : '退出登录'}
            >
              {loggingOut ? <RefreshCw size={19} className="animate-spin" /> : <LogOut size={19} />}
            </button>
          </div>
        </div>

        {fetchError && (
          <div className="mt-3 p-2.5 rounded-lg text-xs flex items-center gap-2"
            style={{ background: 'rgb(var(--warn) / 0.1)', border: '1px solid rgb(var(--warn) / 0.3)', color: 'rgb(var(--warn))' }}>
            <AlertCircle size={14} />
            <span>部分数据加载失败: {fetchError}（已展示最近一次成功获取的数据）</span>
          </div>
        )}
      </header>

      <div className="flex-1 flex overflow-hidden">
        {/* ── 左侧栏 ── */}
        <aside className="app-sidebar w-[340px] shrink-0 border-r border-line-subtle overflow-y-auto">
          <div className="p-5 space-y-5">
            {/* 账户 */}
            <div className="card p-4">
              <div className="flex items-center gap-3">
                <div
                  className="w-11 h-11 rounded-full flex items-center justify-center font-semibold text-base shrink-0"
                  style={{ background: 'rgb(var(--brand-soft))', color: 'rgb(var(--brand))' }}
                >
                  {user?.username?.charAt(0).toUpperCase() || '?'}
                </div>
                <div className="min-w-0 flex-1">
                  <p className="font-medium text-fg-primary truncate">{user?.username || '未知用户'}</p>
                  <p className="text-xs text-fg-tertiary truncate">{user?.email || '—'}</p>
                </div>
              </div>
              <div className="divider my-3" />
              <div className="flex items-center justify-between text-xs">
                <span className="flex items-center gap-1.5 text-fg-secondary">
                  <CalendarClock size={13} />
                  到期时间
                </span>
                <span className="text-fg-primary font-medium">{user ? formatDate(user.expiresAt) : '—'}</span>
              </div>
              {remainingDays !== null && (
                <div className="mt-2">
                  <span className={`chip ${remainingDays < 0 ? 'chip-danger' : remainingDays <= 7 ? 'chip-warn' : 'chip-ok'}`}>
                    {remainingDays < 0 ? '已过期' : `剩余 ${remainingDays} 天`}
                  </span>
                </div>
              )}
            </div>

            {/* 流量 */}
            <div className="card p-4">
              <div className="flex items-center justify-between mb-3">
                <h3 className="text-sm font-medium text-fg-primary flex items-center gap-1.5">
                  <Database size={15} className="text-brand" />
                  流量统计
                </h3>
                <span className="text-xs text-fg-tertiary">
                  {isUnlimitedTraffic ? '无限' : `${trafficPercentage.toFixed(1)}%`}
                </span>
              </div>

              <div className="flex items-baseline gap-1.5 mb-2">
                <span className="text-lg font-semibold text-fg-primary">
                  {user ? formatBytes(user.trafficUsed) : '—'}
                </span>
                <span className="text-xs text-fg-tertiary">
                  / {isUnlimitedTraffic ? '无限流量' : user ? formatBytes(user.trafficTotal) : '—'}
                </span>
              </div>

              <div className="w-full h-2 rounded-full overflow-hidden" style={{ background: 'rgb(var(--bg-inset))' }}>
                <div
                  className="h-full rounded-full transition-all duration-500"
                  style={{
                    width: isUnlimitedTraffic ? '100%' : `${trafficPercentage}%`,
                    background: isUnlimitedTraffic
                      ? 'rgb(var(--ok))'
                      : trafficPercentage > 80
                      ? 'rgb(var(--danger))'
                      : 'rgb(var(--brand))',
                  }}
                />
              </div>
              <p className="mt-2 text-xs text-fg-tertiary">
                剩余：{isUnlimitedTraffic ? '无限流量' : user ? formatBytes(Math.max(0, user.trafficTotal - user.trafficUsed)) : '—'}
              </p>
            </div>

            {/* 节点 */}
            <div className="card p-4">
              <h3 className="text-sm font-medium text-fg-primary mb-3 flex items-center gap-1.5">
                <Globe size={15} className="text-brand" />
                选择节点
              </h3>
              <div className="relative">
                <button
                  onClick={() => setServerDropdownOpen(!serverDropdownOpen)}
                  disabled={connection.connected || connection.connecting || autoReconnecting}
                  className="w-full card-inset p-3 flex items-center justify-between transition-colors hover:bg-hover disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <span
                      className="w-2 h-2 rounded-full shrink-0"
                      style={{ background: selectedServer?.status === 'online' ? 'rgb(var(--ok))' : 'rgb(var(--danger))' }}
                    />
                    <div className="text-left min-w-0">
                      <p className="text-sm font-medium text-fg-primary truncate">{selectedServer?.name || '选择服务器'}</p>
                      <p className="text-xs text-fg-tertiary truncate">{selectedServer?.location || '—'}</p>
                    </div>
                  </div>
                  <ChevronDown size={16} className={`text-fg-tertiary transition-transform shrink-0 ${serverDropdownOpen ? 'rotate-180' : ''}`} />
                </button>

                {serverDropdownOpen && (
                  <div className="absolute top-full left-0 right-0 mt-2 card-raised overflow-hidden z-50">
                    <div className="max-h-56 overflow-y-auto">
                    {serversArray.length === 0 && (
                      <div className="p-4 text-xs text-fg-tertiary text-center">暂无可用节点</div>
                    )}
                    {serversArray.map((server) => {
                      const latency = latencyMap[server.id];
                      return (
                      <button
                        key={server.id}
                        onClick={() => {
                          setSelectedServer(server);
                          setServerDropdownOpen(false);
                        }}
                        className="w-full p-3 flex items-center justify-between transition-colors hover:bg-hover"
                        style={selectedServer?.id === server.id ? { background: 'rgb(var(--brand-soft))' } : undefined}
                      >
                        <div className="flex items-center gap-2.5 min-w-0">
                          <span
                            className="w-2 h-2 rounded-full shrink-0"
                            style={{ background: server.status === 'online' ? 'rgb(var(--ok))' : 'rgb(var(--danger))' }}
                          />
                          <div className="text-left min-w-0">
                            <p className="text-sm font-medium text-fg-primary truncate">{server.name}</p>
                            <p className="text-xs text-fg-tertiary truncate">{server.location}</p>
                          </div>
                        </div>
                        <span className="text-[11px] text-fg-tertiary font-mono shrink-0 ml-2 flex items-center gap-1.5">
                          {latency !== undefined &&
                            (latency === null ? (
                              <span className="text-[10px] text-fg-tertiary">✕ 不可达</span>
                            ) : (
                              <span style={{ color: latency < 150 ? 'rgb(var(--ok))' : latency < 300 ? 'rgb(var(--warn))' : 'rgb(var(--danger))' }}>
                                {latency}ms
                              </span>
                            ))}
                          {formatServerAddress(server.address, server.port)}
                        </span>
                      </button>
                      );
                    })}
                    </div>
                    {/* 测速操作栏（P2 改造：节点延迟测速自动选择） */}
                    <div className="border-t flex gap-1 p-2" style={{ borderColor: 'rgb(var(--border-subtle))' }}>
                      <button
                        onClick={handleSpeedTest}
                        disabled={speedTestRunning}
                        className="btn btn-ghost !px-3 !py-1.5 text-xs flex-1"
                      >
                        <Gauge size={14} />
                        {speedTestRunning ? '测速中…' : '测速'}
                      </button>
                      <button
                        onClick={handleConnectFastest}
                        className="btn btn-soft !px-3 !py-1.5 text-xs flex-1"
                        title="连接延迟最低的可达节点"
                      >
                        <Zap size={14} />
                        连接最快
                      </button>
                    </div>
                  </div>
                )}
              </div>
            </div>

            {/* 连接状态 + 主操作 */}
            <div className="space-y-3">
              <div
                className="rounded-xl p-4 flex items-center gap-3"
                style={{
                  background: connection.connected
                    ? 'rgb(var(--ok) / 0.1)'
                    : connection.connecting || autoReconnecting
                    ? 'rgb(var(--warn) / 0.1)'
                    : 'rgb(var(--bg-inset))',
                  border: `1px solid ${
                    connection.connected
                      ? 'rgb(var(--ok) / 0.3)'
                      : connection.connecting || autoReconnecting
                      ? 'rgb(var(--warn) / 0.3)'
                      : 'rgb(var(--border-subtle))'
                  }`,
                }}
              >
                {connection.connected ? (
                  <Wifi className="animate-pulse shrink-0" size={20} style={{ color: 'rgb(var(--ok))' }} />
                ) : connection.connecting || autoReconnecting ? (
                  <RefreshCw className="animate-spin shrink-0" size={20} style={{ color: 'rgb(var(--warn))' }} />
                ) : (
                  <WifiOff className="shrink-0" size={20} style={{ color: 'rgb(var(--fg-tertiary))' }} />
                )}
                <div className="flex-1 min-w-0">
                  <p
                    className="text-sm font-medium"
                    style={{
                      color: connection.connected
                        ? 'rgb(var(--ok))'
                        : connection.connecting || autoReconnecting
                        ? 'rgb(var(--warn))'
                        : 'rgb(var(--fg-secondary))',
                    }}
                  >
                    {connectionLabel}
                  </p>
                  {connection.connected && connection.startTime ? (
                    <p className="text-xs text-fg-tertiary">时长 {formatDuration(connectionDuration)}</p>
                  ) : (
                    <p className="text-xs text-fg-tertiary">
                      {connection.connected ? '' : `本地端口 ${proxyPort}`}
                    </p>
                  )}
                </div>
              </div>

              {/* TUN 模式快捷开关：与系统代理互斥 */}
              <div
                className="rounded-xl px-4 py-3 flex items-center justify-between gap-3"
                style={{ background: 'rgb(var(--bg-inset))', border: '1px solid rgb(var(--border-subtle))' }}
              >
                <div className="min-w-0">
                  <p className="text-sm font-medium text-fg-primary flex items-center gap-2">
                    <Router size={15} style={{ color: 'rgb(var(--brand))' }} />
                    TUN 模式
                    {(connection.connected ? tunStatus.enabled : config.tunMode) && (
                      <span
                        className="text-[10px] px-1.5 py-0.5 rounded"
                        style={
                          connection.connected && tunStatus.enabled
                            ? { background: 'rgb(var(--ok) / 0.15)', color: 'rgb(var(--ok))' }
                            : { background: 'rgb(var(--brand) / 0.15)', color: 'rgb(var(--brand))' }
                        }
                      >
                        {connection.connected && tunStatus.enabled ? '已启用' : '连接后启用'}
                      </span>
                    )}
                  </p>
                  <p className="text-xs text-fg-tertiary mt-0.5">
                    {connection.connected
                      ? tunStatus.enabled
                        ? `全局接管流量${tunStatus.interfaceName ? ` · ${tunStatus.interfaceName}` : ''}`
                        : '当前使用系统代理'
                      : config.tunMode
                      ? '连接后自动启用，需要管理员授权'
                      : '关闭时使用系统代理'}
                  </p>
                </div>
                <input
                  type="checkbox"
                  checked={connection.connected ? tunStatus.enabled : config.tunMode}
                  disabled={tunLoading || connection.connecting || connection.disconnecting}
                  onChange={(e) => handleToggleTun(e.target.checked)}
                  className="w-[18px] h-[18px] shrink-0 rounded"
                  style={{ accentColor: 'rgb(var(--brand))' }}
                  title="TUN 模式（全局流量接管，与系统代理互斥）"
                />
              </div>
              {tunLoading && (
                <p className="text-xs text-fg-tertiary">正在配置 TUN，请在弹出的授权框中确认…</p>
              )}
              {tunNotice && !tunLoading && (
                <p
                  className="text-xs"
                  style={
                    tunNotice.type === 'success'
                      ? { color: 'rgb(var(--ok))' }
                      : tunNotice.type === 'error'
                      ? { color: 'rgb(var(--error))' }
                      : { color: 'rgb(var(--fg-tertiary))' }
                  }
                >
                  {tunNotice.message}
                </p>
              )}

              {connection.errorMessage && (
                <div
                  className="rounded-xl px-4 py-3 flex items-start gap-3"
                  style={{
                    background: 'rgb(var(--danger) / 0.1)',
                    border: '1px solid rgb(var(--danger) / 0.3)',
                  }}
                >
                  <AlertCircle size={17} className="mt-0.5 shrink-0" style={{ color: 'rgb(var(--danger))' }} />
                  <div className="flex-1 min-w-0">
                    <div className="text-sm font-medium mb-0.5" style={{ color: 'rgb(var(--danger))' }}>连接错误</div>
                    <div className="text-xs leading-relaxed text-fg-secondary break-words">{connection.errorMessage}</div>
                  </div>
                  <button onClick={clearConnectionError} className="text-fg-tertiary hover:text-fg-primary transition" title="关闭">
                    <X size={15} />
                  </button>
                </div>
              )}

              {autoReconnecting ? (
                <button
                  onClick={handleCancelAutoReconnect}
                  className="btn btn-ghost w-full !py-3.5"
                  title="手动断开并停止后续自动重连"
                >
                  <X size={18} />
                  断开并停止重连
                </button>
              ) : connection.connecting ? (
                <div className="flex gap-2">
                  <button disabled className="btn btn-primary flex-1 !py-3.5">
                    <RefreshCw size={18} className="animate-spin" />
                    连接中...
                  </button>
                  <button onClick={handleCancelConnect} className="btn btn-ghost !py-3.5" title="立即取消当前连接并清理系统代理">
                    <X size={18} />
                    取消
                  </button>
                </div>
              ) : (
                <button
                  onClick={connection.connected ? handleDisconnect : () => handleConnect()}
                  disabled={connection.disconnecting || !selectedServer}
                  className={`btn w-full !py-3.5 text-[15px] ${connection.connected ? 'btn-danger' : 'btn-primary'}`}
                >
                  {connection.disconnecting ? (
                    <RefreshCw size={18} className="animate-spin" />
                  ) : (
                    <Power size={18} />
                  )}
                  {connection.disconnecting ? '断开中...' : connection.connected ? '断开连接' : '连接代理'}
                </button>
              )}
            </div>
          </div>
        </aside>

        {/* ── 主区域 ── */}
        <main className="flex-1 flex flex-col overflow-hidden">
          <div className="shrink-0 px-6 pt-4 border-b border-line-subtle">
            <div className="flex gap-1">
              {(['overview', 'logs'] as const).map((tab) => (
                <button
                  key={tab}
                  onClick={() => setActiveTab(tab)}
                  className="px-4 py-2.5 text-sm font-medium rounded-t-lg transition-colors -mb-px border-b-2"
                  style={{
                    color: activeTab === tab ? 'rgb(var(--brand))' : 'rgb(var(--fg-secondary))',
                    borderBottomColor: activeTab === tab ? 'rgb(var(--brand))' : 'transparent',
                  }}
                >
                  {tab === 'overview' ? '概览' : '日志'}
                </button>
              ))}
            </div>
          </div>

          <div className="flex-1 overflow-hidden p-6">
            {activeTab === 'overview' ? (
              <div className="h-full overflow-y-auto space-y-5">
                <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
                  <div className="card p-5">
                    <div className="flex items-center gap-2.5 mb-4">
                      <div className="w-9 h-9 rounded-lg flex items-center justify-center"
                        style={{ background: 'rgb(var(--brand) / 0.14)', color: 'rgb(var(--brand))' }}>
                        <Server size={18} />
                      </div>
                      <h3 className="text-sm font-medium text-fg-primary">服务器信息</h3>
                    </div>
                    {connection.connected && connection.currentServer ? (
                      <dl className="space-y-2.5">
                        {[
                          ['节点名称', connection.currentServer.name],
                          ['服务器地址', formatServerAddress(connection.currentServer.address, connection.currentServer.port)],
                          ['端口', String(connection.currentServer.port)],
                          ['位置', connection.currentServer.location || '—'],
                        ].map(([k, v]) => (
                          <div key={k} className="flex justify-between gap-4 text-sm">
                            <dt className="text-fg-secondary shrink-0">{k}</dt>
                            <dd className="text-fg-primary text-right break-all">{v}</dd>
                          </div>
                        ))}
                      </dl>
                    ) : (
                      <div className="flex items-center gap-2 text-fg-tertiary py-2">
                        <AlertCircle size={16} />
                        <span className="text-sm">未连接到服务器</span>
                      </div>
                    )}
                  </div>

                  <div className="card p-5">
                    <div className="flex items-center gap-2.5 mb-4">
                      <div className="w-9 h-9 rounded-lg flex items-center justify-center"
                        style={{ background: 'rgb(var(--info) / 0.14)', color: 'rgb(var(--info))' }}>
                        <Database size={18} />
                      </div>
                      <h3 className="text-sm font-medium text-fg-primary">代理配置</h3>
                    </div>
                    <div className="space-y-2.5 text-sm">
                      <div className="flex justify-between items-center gap-4">
                        <span className="text-fg-secondary">代理类型</span>
                        <select
                          value={config.proxyType}
                          onChange={(e) => updateConfig({ proxyType: e.target.value as 'http' | 'socks5' })}
                          disabled={connection.connected}
                          className="input !w-auto !py-1.5 !px-3 !pr-8 text-sm"
                        >
                          <option value="http">HTTP</option>
                          <option value="socks5">SOCKS5</option>
                        </select>
                      </div>
                      <div className="flex justify-between gap-4">
                        <span className="text-fg-secondary">本地端口</span>
                        <span className="text-fg-primary font-mono">{proxyPort}</span>
                      </div>
                      <div className="flex justify-between gap-4">
                        <span className="text-fg-secondary">加密协议</span>
                        <span className="text-fg-primary">TLS 1.3 · AES-256-GCM</span>
                      </div>
                      <div className="flex justify-between gap-4">
                        <span className="text-fg-secondary">自动刷新</span>
                        <span className="text-fg-primary">
                          {config.refreshInterval > 0 ? `每 ${config.refreshInterval} 秒` : '已关闭'}
                        </span>
                      </div>
                    </div>
                  </div>
                </div>

                {/* 实时上传/下载流量（TUN 会话统计） */}
                <div className="card p-5">
                  <div className="flex items-center gap-2.5 mb-4">
                    <div className="w-9 h-9 rounded-lg flex items-center justify-center"
                      style={{ background: 'rgb(var(--ok) / 0.14)', color: 'rgb(var(--ok))' }}>
                      <Activity size={18} />
                    </div>
                    <h3 className="text-sm font-medium text-fg-primary">实时流量</h3>
                    <span className="ml-auto text-xs text-fg-tertiary">
                      {tunStatus.enabled ? 'TUN 会话' : '启用 TUN 后统计'}
                    </span>
                  </div>
                  <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                    {[
                      { Icon: ArrowUp, label: '上传', total: tunTraffic.uploadTotal, rate: tunTraffic.uploadRate, color: 'var(--brand)' },
                      { Icon: ArrowDown, label: '下载', total: tunTraffic.downloadTotal, rate: tunTraffic.downloadRate, color: 'var(--ok)' },
                    ].map(({ Icon, label, total, rate, color }) => (
                      <div key={label} className="rounded-lg p-3.5"
                        style={{ background: 'rgb(var(--bg-inset))', border: '1px solid rgb(var(--border-subtle))' }}>
                        <p className="text-xs text-fg-secondary flex items-center gap-1.5 mb-1.5">
                          <Icon size={13} style={{ color: `rgb(${color})` }} />
                          {label}
                        </p>
                        <p className="text-lg font-semibold text-fg-primary">{formatBytes(total)}</p>
                        <p className="text-xs text-fg-tertiary mt-0.5">{formatBytes(rate)}/s</p>
                      </div>
                    ))}
                  </div>
                </div>

                <div className="grid grid-cols-1 sm:grid-cols-3 gap-5">
                  {[
                    { Icon: Clock, label: '连接时长', value: connection.connected ? formatDuration(connectionDuration) : '--:--:--', color: 'var(--brand)' },
                    { Icon: Database, label: '已用流量', value: user ? formatBytes(user.trafficUsed) : '—', color: 'var(--ok)' },
                    {
                      Icon: Globe,
                      label: '剩余流量',
                      value: isUnlimitedTraffic ? '无限' : user ? formatBytes(Math.max(0, user.trafficTotal - user.trafficUsed)) : '—',
                      color: 'var(--info)',
                    },
                  ].map(({ Icon, label, value, color }) => (
                    <div key={label} className="card p-5 text-center">
                      <Icon size={26} className="mx-auto mb-2.5" style={{ color: `rgb(${color})` }} />
                      <p className="text-xl font-semibold text-fg-primary break-all">{value}</p>
                      <p className="text-xs text-fg-secondary mt-1">{label}</p>
                    </div>
                  ))}
                </div>

                <div className="card p-5">
                  <h3 className="text-sm font-medium text-fg-primary mb-4">使用说明</h3>
                  <ol className="space-y-3 text-sm text-fg-secondary">
                    {[
                      '在左侧选择服务器节点，点击「连接代理」建立连接',
                      '连接成功后系统代理会自动启用，无需手动配置浏览器',
                      '可在「代理配置」中切换 HTTP / SOCKS5 代理类型',
                      '所有通过代理的流量都会加密传输，保护隐私安全',
                      '流量与节点数据会按设定间隔自动刷新，也可点击顶栏「刷新」',
                    ].map((text, i) => (
                      <li key={i} className="flex items-start gap-3">
                        <span
                          className="w-5 h-5 rounded-full flex items-center justify-center shrink-0 mt-0.5 text-[11px] font-medium"
                          style={{ background: 'rgb(var(--brand-soft))', color: 'rgb(var(--brand))' }}
                        >
                          {i + 1}
                        </span>
                        <span className="leading-relaxed">{text}</span>
                      </li>
                    ))}
                  </ol>
                </div>
              </div>
            ) : (
              <div className="h-full flex flex-col">
                <div className="flex items-center justify-between mb-2">
                  <h3 className="text-sm font-medium text-fg-primary">连接日志</h3>
                  <div className="flex gap-2">
                    <button onClick={handleCopyLogs} className="btn btn-ghost !px-3 !py-1.5 text-xs">
                      {copied ? <Check size={14} style={{ color: 'rgb(var(--ok))' }} /> : <Copy size={14} />}
                      {copied ? '已复制' : '复制'}
                    </button>
                    <button onClick={handleExportLogs} className="btn btn-ghost !px-3 !py-1.5 text-xs" title="导出日志为文本文件">
                      <Download size={14} />
                      导出
                    </button>
                    <button
                      onClick={async () => {
                        await clearLogsAPI();
                        clearLogs();
                        setLocalLogs([]);
                      }}
                      className="btn btn-ghost !px-3 !py-1.5 text-xs"
                    >
                      <Trash2 size={14} />
                      清空
                    </button>
                    <button
                      onClick={() => setAutoScroll(!autoScroll)}
                      className={`btn !px-3 !py-1.5 text-xs ${autoScroll ? 'btn-soft' : 'btn-ghost'}`}
                      title={autoScroll ? '点击停止自动滚动' : '点击恢复自动滚动'}
                    >
                      {autoScroll ? <ArrowDown size={14} /> : <ArrowUp size={14} />}
                      {autoScroll ? '自动滚动' : '已暂停'}
                    </button>
                  </div>
                </div>

                {/* 日志过滤条：级别筛选 + 关键词搜索 */}
                <div className="flex items-center gap-2 mb-3 flex-wrap">
                  <select
                    value={logFilterLevel}
                    onChange={(e) => setLogFilterLevel(e.target.value as 'all' | LogEntry['level'])}
                    className="input !w-auto !px-2 !py-1.5 text-xs"
                    title="按日志级别筛选"
                  >
                    <option value="all">全部级别</option>
                    <option value="info">INFO</option>
                    <option value="warn">WARN</option>
                    <option value="error">ERROR</option>
                    <option value="debug">DEBUG</option>
                  </select>
                  <div className="relative flex-1 min-w-[140px]">
                    <input
                      type="text"
                      value={logKeyword}
                      onChange={(e) => setLogKeyword(e.target.value)}
                      placeholder="搜索日志内容…"
                      className="input !py-1.5 text-xs w-full !pl-7"
                    />
                    <Search
                      size={13}
                      className="absolute left-2.5 top-1/2 -translate-y-1/2 text-fg-tertiary pointer-events-none"
                    />
                  </div>
                  {(logFilterLevel !== 'all' || logKeyword) && (
                    <button
                      onClick={() => {
                        setLogFilterLevel('all');
                        setLogKeyword('');
                      }}
                      className="btn btn-ghost !px-2.5 !py-1.5 text-xs shrink-0"
                      title="清除过滤条件"
                    >
                      <X size={13} />
                      清除
                    </button>
                  )}
                </div>

                {(() => {
                  const kw = logKeyword.trim().toLowerCase();
                  const filteredLocal = kw ? localLogs.filter((l) => l.toLowerCase().includes(kw)) : localLogs;
                  const filteredStore = logs.filter(
                    (l) =>
                      (logFilterLevel === 'all' || l.level === logFilterLevel) &&
                      (!kw || l.message.toLowerCase().includes(kw))
                  );
                  const totalEmpty = localLogs.length === 0 && logs.length === 0;
                  const noMatch = !totalEmpty && filteredLocal.length === 0 && filteredStore.length === 0;
                  return (
                    <div
                      ref={logsContainerRef}
                      onScroll={handleLogsScroll}
                      className="flex-1 card p-4 overflow-y-auto font-mono text-[12.5px] leading-relaxed"
                    >
                      {totalEmpty ? (
                        <div className="h-full flex items-center justify-center text-fg-tertiary">
                          <p>暂无日志</p>
                        </div>
                      ) : noMatch ? (
                        <div className="h-full flex items-center justify-center text-fg-tertiary">
                          <p>没有匹配当前过滤条件的日志</p>
                        </div>
                      ) : (
                        <div className="space-y-1">
                          {filteredLocal.map((log, index) => (
                            <div key={`local-${index}`} className={`log-${getLogLevel(log)} break-all`}>
                              {log}
                            </div>
                          ))}
                          {filteredStore.map((log, index) => (
                            <div key={`store-${index}`} className={`log-${log.level} break-all`}>
                              [{log.timestamp}] [{log.level.toUpperCase()}] {log.message}
                            </div>
                          ))}
                          <div ref={logsEndRef} />
                        </div>
                      )}
                    </div>
                  );
                })()}
              </div>
            )}
          </div>
        </main>
      </div>

      <NetworkDiagnoseModal
        open={showDiagnose}
        onClose={() => setShowDiagnose(false)}
        request={{
          nodes: serversArray.map((s) => ({ id: s.id, name: s.name, address: s.address, port: s.port })),
          managerApiUrl: config.managerApiUrl,
          nodeApiUrl: config.nodeApiUrl,
          localProxyPort: proxyPort,
        }}
      />
    </div>
  );
}
