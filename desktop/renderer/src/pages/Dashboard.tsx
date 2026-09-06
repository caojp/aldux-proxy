import { useState, useEffect, useRef } from 'react';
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
  Check,
  AlertCircle,
  Loader2,
  ArrowDown,
  ArrowUp,
  Activity,
  X,
  CheckCircle2,
} from 'lucide-react';
import { useAppStore } from '../store';
import { connectProxy, disconnectProxy, getLogs, clearLogsAPI, fetchDashboardData, getRefreshedToken, checkTokenValid, cancelConnectRequest, getEventsUrl, getUserPreferences } from '../utils/api';
import { formatBytes, formatDuration, formatDate, calculatePercentage } from '../utils';
import { ServerInfo } from '../types';
import NetworkDiagnoseModal from '../components/NetworkDiagnoseModal';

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
  
  console.log('Dashboard render:', { 
    user: user ? user.username : null, 
    serversCount: servers?.length, 
    isLoggedIn,
    userFull: user 
  });

  const [selectedServer, setSelectedServer] = useState<ServerInfo | null>(null);
  const [serverDropdownOpen, setServerDropdownOpen] = useState(false);
  const [localLogs, setLocalLogs] = useState<string[]>([]);
  const [copied, setCopied] = useState(false);
  const [activeTab, setActiveTab] = useState<'overview' | 'logs'>('overview');
  const [connectionDuration, setConnectionDuration] = useState(0);
  const [fetchError, setFetchError] = useState<string | null>(null);
  const [autoScroll, setAutoScroll] = useState(true);
  const [showDiagnose, setShowDiagnose] = useState(false);
  // Top-center toast for connection-level events (error / info / success).
  // Tied to store connection.errorMessage as the single source of truth, but
  // also manually pushed for one-off confirmations (e.g. cancel connect).
  const [toast, setToast] = useState<{ kind: 'error' | 'success' | 'info'; title: string; message: string } | null>(null);
  const [toastLeaving, setToastLeaving] = useState(false);
  const toastAutoTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const lastEmittedErrorRef = useRef<string>('');
  const logsEndRef = useRef<HTMLDivElement>(null);
  const logsContainerRef = useRef<HTMLDivElement>(null);

  const serversArray = servers || [];

  useEffect(() => {
    if (serversArray.length > 0 && !selectedServer) {
      const server = config.selectedServer
        ? serversArray.find((s) => s.id === config.selectedServer)
        : serversArray[0];
      if (server) {
        setSelectedServer(server);
      }
    }
  }, [serversArray, config.selectedServer]);

  // 进入 Dashboard 时请求用户信息、服务器节点、流量数据（只请求一次）
  useEffect(() => {
    if (!isLoggedIn) return;
    
    if (dashboardFetched) {
      console.log('Dashboard data already fetched, skipping');
      return;
    }

    const loadDashboardData = async () => {
      const nodeApiUrl = config.nodeApiUrl || config.managerApiUrl;
      if (!nodeApiUrl) {
        console.log('No node API URL configured, skip fetching dashboard data');
        setDashboardFetched(true);
        return;
      }

      setLoading(true, '正在加载数据...');
      setFetchError(null);
      
      try {
        console.log('Fetching dashboard data...', { nodeApiUrl, hasToken: !!token });
        const data = await fetchDashboardData(nodeApiUrl, user, serversArray);
        console.log('Dashboard data fetched:', data);
        
        if (data.user) {
          updateUserData(data.user);
        }
        
        if (data.servers && data.servers.length > 0) {
          setServers(data.servers);
        }
        
        if (data.user && (data.traffic.trafficTotal || data.traffic.trafficUsed)) {
          updateTrafficData(data.traffic.trafficTotal, data.traffic.trafficUsed, data.traffic.expiresAt);
        }
        
        addLog('info', 'Dashboard 数据加载完成');
      } catch (err: any) {
        console.error('Failed to load dashboard data:', err);
        setFetchError(err.message || '数据加载失败');
        addLog('warn', 'Dashboard 数据加载失败: ' + (err.message || '未知错误'));
      } finally {
        setDashboardFetched(true);
        setLoading(false);
      }
    };

    loadDashboardData();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoggedIn]);

  // 加载用户偏好设置（首选节点、自动连接等），并应用到本地配置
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
          if (result.data.preferred_node) {
            updates.selectedServer = result.data.preferred_node;
          }
          updateConfig(updates);
        }
      } catch (err) {
        console.warn('Load preferences failed:', err);
      }
    };

    loadPreferences();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [isLoggedIn, dashboardFetched]);

  // 自动连接：当偏好设置已加载、节点列表就绪、且启用了自动连接时，
  // 自动连接到首选节点（或第一个可用节点）
  useEffect(() => {
    if (!config.autoConnect) return;
    if (!isLoggedIn || !dashboardFetched) return;
    if (serversArray.length === 0) return;
    if (connection.connected || connection.connecting) return;

    // 等待 preferred node 被应用到 selectedServer
    const target = config.selectedServer
      ? serversArray.find((s) => s.id === config.selectedServer)
      : serversArray[0];
    if (!target) return;

    setSelectedServer(target);

    const timer = setTimeout(() => {
      // 二次确认状态，避免竞态
      const state = useAppStore.getState();
      if (state.connection.connected || state.connection.connecting) return;
      addLog('info', `自动连接到节点: ${target.name}`);
      handleConnect(target);
    }, 800);

    return () => clearTimeout(timer);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [config.autoConnect, config.selectedServer, serversArray, dashboardFetched, isLoggedIn]);

  useEffect(() => {
    console.log('Dashboard user changed:', user);
    if (!user) {
      navigate('/login');
    }
  }, [user, navigate]);

  const clearToastTimer = () => {
    if (toastAutoTimerRef.current) {
      clearTimeout(toastAutoTimerRef.current);
      toastAutoTimerRef.current = null;
    }
  };

  const dismissToast = () => {
    if (!toast) return;
    clearToastTimer();
    setToastLeaving(true);
    window.setTimeout(() => {
      setToast(null);
      setToastLeaving(false);
    }, 200);
  };

  const showToast = (kind: 'error' | 'success' | 'info', title: string, message: string, { autoCloseMs = 4500 }: { autoCloseMs?: number } = {}) => {
    clearToastTimer();
    setToastLeaving(false);
    setToast({ kind, title, message });
    if (autoCloseMs > 0) {
      toastAutoTimerRef.current = setTimeout(() => dismissToast(), autoCloseMs);
    }
  };

  // Single source of truth: whenever the store sets a connection error, we
  // mirror it into (a) top-center toast, (b) Electron system notification,
  // (c) tray tooltip via the extended updateConnectionStatus IPC.
  // Uses lastEmittedErrorRef to avoid firing duplicate toasts on unrelated
  // re-renders (e.g. logs/polling updates) while still allowing the same
  // error message to re-show after the user clears the banner / the error
  // cycles through empty again.
  useEffect(() => {
    const err = connection.errorMessage;
    if (!err) {
      // Error cleared (new connection attempt / user dismissed / success)
      lastEmittedErrorRef.current = '';
      return;
    }
    if (err === lastEmittedErrorRef.current) return;
    lastEmittedErrorRef.current = err;

    // (a) Renderer top-center toast
    showToast('error', '连接失败', err, { autoCloseMs: 5500 });

    // (b)(c) Native system toast + tray tooltip update (via main process IPC).
    // Fire and forget; failures here should not break UI state.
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

  // Clear any pending auto-toast timer when the component unmounts
  useEffect(() => {
    return () => clearToastTimer();
  }, []);

  useEffect(() => {
    if (connection.connected && connection.currentServer) {
      try {
        if (window.electronAPI?.updateConnectionStatus) {
          window.electronAPI.updateConnectionStatus(true, connection.currentServer.name, '', false as any);
        }
      } catch (err) {
        console.error('Update connection status error:', err);
      }
    } else if (!connection.connected) {
      try {
        if (window.electronAPI?.updateConnectionStatus) {
          // Only push the plain "已断开连接" notification if there is NO
          // pending error to report (otherwise the dedicated error-message
          // effect above already pushed a tray + native toast with detail).
          const err = connection.errorMessage;
          window.electronAPI.updateConnectionStatus(false, '', err || '', !err as any);
        }
      } catch (err) {
        console.error('Update connection status error:', err);
      }
    }
  }, [connection.connected, connection.currentServer, connection.errorMessage]);

  // SSE real-time push: replaces the old 2s polling loop.
  // Connects to GET /api/events and listens for 'status' and 'log' events.
  useEffect(() => {
    let eventSource: EventSource | null = null;
    let cancelled = false;

    const connectSSE = async () => {
      try {
        const url = await getEventsUrl();
        if (cancelled) return;

        // Fetch the existing log buffer once on connect so the UI shows
        // historical logs immediately (SSE only pushes *new* entries).
        try {
          const logData = await getLogs();
          if (!cancelled) setLocalLogs(logData.logs);
        } catch (e) {
          console.warn('[SSE] initial log fetch failed:', e);
        }

        eventSource = new EventSource(url);

        eventSource.addEventListener('status', (e: MessageEvent) => {
          try {
            const data = JSON.parse(e.data);
            if (data.connected && !connection.connected) {
              connectionSuccess();
            } else if (!data.connected && connection.connected) {
              disconnectionSuccess();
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

        eventSource.onerror = () => {
          console.warn('[SSE] connection error, will retry automatically by browser');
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
  }, [connection.connected, connection.connecting, connectionSuccess, disconnectionSuccess]);

  useEffect(() => {
    let durationInterval: NodeJS.Timeout;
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
    const isAtBottom = scrollHeight - scrollTop - clientHeight < 50;
    setAutoScroll(isAtBottom);
  };

  // Unified rollback helper: when connecting fails or user cancels mid-flight,
  // always (a) kill the in-flight HTTP request, (b) ask backend to kill the
  // proxy client process, (c) restore system proxy to OFF, (d) update store
  // state back to idle so the "连接中" spinner never hangs forever.
  // CRITICAL: store state is updated FIRST (synchronously) so the UI exits
  // "连接中" immediately.  Cleanup tasks then run in the background with
  // short timeouts — if they fail/hang the UI has already recovered.
  // reason === 'user-cancel' → user clicked 取消连接; everything else is an error.
  const rollbackConnecting = async (reason: string, { userCancel = false }: { userCancel?: boolean } = {}) => {
    // (1) Abort the in-flight HTTP request first (synchronous, instant)
    try { cancelConnectRequest(); } catch {}

    // (2) Update store state IMMEDIATELY so UI exits "连接中" right away.
    //     Do NOT await any HTTP call before this point.
    if (userCancel) {
      addLog('warn', `已取消连接 (${reason})`);
      cancelConnecting('');
    } else {
      addLog('error', `连接失败，已执行回滚: ${reason}`);
      connectionFailed(reason);
    }

    // (3) Background cleanup: kill backend proxy process + restore system
    //     proxy.  These are best-effort with short timeouts — failures here
    //     must NOT keep the UI stuck.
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
    addLog('warn', '用户手动取消连接，正在回滚...');
    await rollbackConnecting('用户手动取消', { userCancel: true });
  };

  const handleConnect = async (serverOverride?: ServerInfo) => {
    const target = serverOverride || selectedServer;
    if (!target || !user) {
      addLog('error', '请先选择服务器节点');
      return;
    }
    // Clear any previous error banner before attempting a new connection
    clearConnectionError();

    console.log('handleConnect started:', { 
      server: target.name, 
      config: { 
        socksPort: config.socksPort, 
        httpPort: config.httpPort,
        nodeApiUrl: config.nodeApiUrl,
        managerApiUrl: config.managerApiUrl,
      } 
    });

    // 连接前先检查 Token 是否有效
    const nodeApiUrl = config.nodeApiUrl || config.managerApiUrl;
    if (nodeApiUrl) {
      addLog('info', '正在验证登录凭证...');
      try {
        const tokenCheck = await checkTokenValid(nodeApiUrl);
        if (!tokenCheck.valid) {
          const msg = `登录凭证已过期，请重新登录 (${tokenCheck.message || 'Token invalid'})`;
          addLog('error', msg);
          connectionFailed(msg);
          logout();
          setTimeout(() => navigate('/login', { replace: true }), 500);
          return;
        }
      } catch (checkErr: any) {
        // Token 检查异常时，不直接阻断连接，只记录警告（避免网络问题影响使用）
        console.warn('Token check failed, proceeding to connect:', checkErr);
        addLog('warn', '凭证验证网络异常，尝试继续连接...');
      }
    }

    startConnecting(target);
    addLog('info', `正在连接到服务器: ${target.name}...`);

    // 30s UI timeout: if the connect call hasn't returned in 30 seconds, force
    // a rollback. axios also has a 35s hard timeout so worst-case the user
    // waits 30s + sees a clear error instead of an indefinite spinner.
    let timedOut = false;
    const timeoutId = setTimeout(() => {
      timedOut = true;
      const msg = '连接超时（30 秒未完成），已自动取消并回滚';
      addLog('error', msg);
      // Fire and forget: rollback will abort HTTP + kill process + restore proxy.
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
        // Rollback already ran on timeout; don't try to re-enter success path.
        clearTimeout(timeoutId);
        return;
      }
      clearTimeout(timeoutId);
      console.log('connectProxy result:', result);

      if (result.success) {
        addLog('info', `成功连接到: ${target.name}`);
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
        
        try {
          console.log('[DEBUG] Setting system proxy...');
          console.log('[DEBUG] electronAPI available:', !!window.electronAPI);
          console.log('[DEBUG] setSystemProxy function:', typeof window.electronAPI?.setSystemProxy);
          console.log('[DEBUG] config.proxyType:', config.proxyType);
          console.log('[DEBUG] config.httpPort:', config.httpPort);
          console.log('[DEBUG] config.socksPort:', config.socksPort);
          
          if (window.electronAPI?.setSystemProxy) {
            const proxyPort: number = config.proxyType === 'http' ? config.httpPort : config.socksPort;
            const proxyType: 'http' | 'socks5' = config.proxyType;
            
            console.log('[DEBUG] Calling setSystemProxy with:', { enabled: true, port: proxyPort, proxyType });
            
            const proxyResult = await window.electronAPI.setSystemProxy(true, proxyPort, proxyType);
            
            console.log('[DEBUG] setSystemProxy result:', proxyResult);
            
            if (proxyResult) {
              addLog('info', `系统代理已启用 (${config.proxyType.toUpperCase()} 127.0.0.1:${proxyPort})`);
            } else {
              addLog('warn', '系统代理配置失败，请手动配置代理');
            }
          } else {
            console.log('[DEBUG] setSystemProxy is not available');
            addLog('warn', '系统代理配置不可用');
          }
        } catch (err) {
          console.error('[DEBUG] setSystemProxy error:', err);
          addLog('warn', '系统代理配置失败: ' + (err as Error).message);
        }
      } else {
        // 检查连接失败消息是否涉及 token 过期
        const msg = String(result.message || '未知错误');
        const lowMsg = msg.toLowerCase();
        const isAuthError = lowMsg.includes('token') && (
          lowMsg.includes('expired') || lowMsg.includes('invalid') || lowMsg.includes('unauthorized')
        ) || lowMsg.includes('401') || lowMsg.includes('unauthorized') || lowMsg.includes('认证失败');
        
        const userMsg = `连接失败: ${msg}`;
        addLog('error', userMsg);
        // Full rollback: kill any half-started process + restore system proxy OFF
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
      console.error('handleConnect error:', err);
      const errMsg = String(err?.message || '未知异常');
      addLog('error', `连接异常: ${errMsg}`);
      await rollbackConnecting(errMsg);

      // 捕获 token 过期类异常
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

  const handleDisconnect = async () => {
    startDisconnecting();
    addLog('info', '正在断开连接...');

    try {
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
      } else {
        addLog('error', `断开失败: ${result.message}`);
      }
    } catch (err: any) {
      addLog('error', `断开异常: ${err.message}`);
    }
  };

  const handleLogout = () => {
    if (connection.connected) {
      handleDisconnect();
    }
    updateConfig({ autoLogin: false });
    logout();
    navigate('/login');
  };

  const handleCopyLogs = async () => {
    const allLogs = [...localLogs, ...logs.map((l) => `[${l.timestamp}] [${l.level.toUpperCase()}] ${l.message}`)].join('\n');
    await navigator.clipboard.writeText(allLogs);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const getLogLevel = (log: string): string => {
    if (log.includes('[ERROR]') || log.includes('error')) return 'error';
    if (log.includes('[WARN]') || log.includes('warn')) return 'warn';
    if (log.includes('[DEBUG]') || log.includes('debug')) return 'debug';
    return 'info';
  };

  const formatServerAddress = (address: string, port: number): string => {
    if (!address || address.trim() === '' || address.trim() === ':') {
      return '地址格式异常';
    }
    if (address.startsWith(':')) {
      return `${address}:${port}`;
    }
    return `${address}:${port}`;
  };

  const isUnlimitedTraffic = user && user.trafficTotal === 0;
  const trafficPercentage = isUnlimitedTraffic ? 0 : (user ? calculatePercentage(user.trafficUsed, user.trafficTotal) : 0);

  return (
    <div className="h-screen flex flex-col">
      {/* Top-center toast: errors (tray-synced), success & info messages */}
      {toast && (
        <div className={`toast-top-center toast-${toast.kind} ${toastLeaving ? 'toast-leaving' : ''} rounded-xl px-4 py-3 text-white shadow-2xl`}>
          <div className="flex items-start gap-3">
            <div className="mt-0.5 shrink-0">
              {toast.kind === 'error' ? <AlertCircle size={18} /> : toast.kind === 'success' ? <CheckCircle2 size={18} /> : <Info size={18} />}
            </div>
            <div className="min-w-0 flex-1">
              <div className="text-sm font-semibold leading-5">{toast.title}</div>
              {toast.message && (
                <div className="text-[12.5px] leading-5 opacity-95 break-words whitespace-pre-wrap mt-0.5">{toast.message}</div>
              )}
            </div>
            <button
              onClick={dismissToast}
              className="mt-0.5 shrink-0 text-white/80 hover:text-white transition"
              title="关闭"
              aria-label="关闭通知"
            >
              <X size={16} />
            </button>
          </div>
        </div>
      )}
      <header className="glass border-b border-white/10 px-6 py-4">
        <div className="flex items-center justify-between">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-blue-500 to-purple-600 flex items-center justify-center">
              <Shield size={20} className="text-white" />
            </div>
            <div>
              <h1 className="text-lg font-bold text-white">Aldux Proxy</h1>
              <p className="text-xs text-gray-400">安全代理客户端</p>
            </div>
          </div>

          <div className="flex items-center gap-2">
            {loading && (
              <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-blue-500/10 border border-blue-500/30 text-blue-300 text-xs">
                <Loader2 size={14} className="animate-spin" />
                <span>加载中</span>
              </div>
            )}
            <button
              onClick={() => setShowDiagnose(true)}
              className="p-2 rounded-lg hover:bg-white/10 text-gray-400 hover:text-white transition-all"
              title="网络诊断"
            >
              <Activity size={20} />
            </button>
            <button
              onClick={() => navigate('/settings')}
              className="p-2 rounded-lg hover:bg-white/10 text-gray-400 hover:text-white transition-all"
              title="设置"
            >
              <Settings size={20} />
            </button>
            <button
              onClick={() => navigate('/about')}
              className="p-2 rounded-lg hover:bg-white/10 text-gray-400 hover:text-white transition-all"
              title="关于"
            >
              <Info size={20} />
            </button>
            <button
              onClick={handleLogout}
              className="p-2 rounded-lg hover:bg-red-500/20 text-gray-400 hover:text-red-400 transition-all"
              title="退出登录"
            >
              <LogOut size={20} />
            </button>
          </div>
        </div>
        {fetchError && (
          <div className="mt-3 p-2 bg-yellow-500/10 border border-yellow-500/30 rounded-lg text-yellow-300 text-xs flex items-center gap-2">
            <AlertCircle size={14} />
            <span>部分数据加载失败: {fetchError}（已使用本地缓存数据）</span>
          </div>
        )}
      </header>

      <div className="flex-1 flex overflow-hidden">
        <aside className="w-80 glass border-r border-white/10 p-6 flex flex-col">
          <div className="mb-6">
            <h3 className="text-sm font-medium text-gray-400 mb-3">账户信息</h3>
            <div className="glass rounded-xl p-4 space-y-3">
              <div className="flex items-center gap-3">
                <div className="w-12 h-12 rounded-full bg-gradient-to-br from-blue-500 to-purple-600 flex items-center justify-center text-white font-bold text-lg">
                  {user?.username?.charAt(0).toUpperCase() || '?'}
                </div>
                <div>
                  <p className="font-semibold text-white">{user?.username || '未知用户'}</p>
                  <p className="text-xs text-gray-400">
                    到期: {user ? formatDate(user.expiresAt) : '-'}
                  </p>
                </div>
              </div>
            </div>
          </div>

          <div className="mb-6">
            <h3 className="text-sm font-medium text-gray-400 mb-3">流量统计</h3>
            <div className="glass rounded-xl p-4">
              <div className="flex items-center justify-between mb-2">
                <span className="text-sm text-gray-400">已用流量</span>
                <span className="text-sm font-medium text-white">
                  {user ? formatBytes(user.trafficUsed) : '-'} / {isUnlimitedTraffic ? '无限流量' : (user ? formatBytes(user.trafficTotal) : '-')}
                </span>
              </div>
              {isUnlimitedTraffic ? (
                <div className="w-full h-2 bg-white/10 rounded-full overflow-hidden">
                  <div
                    className="h-full rounded-full bg-gradient-to-r from-green-500 to-emerald-500"
                    style={{ width: '100%' }}
                  />
                </div>
              ) : (
                <div className="w-full h-2 bg-white/10 rounded-full overflow-hidden">
                  <div
                    className={`h-full rounded-full transition-all duration-500 ${
                      trafficPercentage > 80 ? 'bg-gradient-to-r from-red-500 to-orange-500' : 'bg-gradient-to-r from-blue-500 to-purple-600'
                    }`}
                    style={{ width: `${trafficPercentage}%` }}
                  />
                </div>
              )}
              <div className="flex justify-between mt-2 text-xs">
                <span className="text-gray-500">剩余: {isUnlimitedTraffic ? '无限流量' : (user ? formatBytes(user.trafficTotal - user.trafficUsed) : '-')}</span>
                <span className="text-gray-500">{isUnlimitedTraffic ? '无限' : `${trafficPercentage.toFixed(1)}%`}</span>
              </div>
            </div>
          </div>

          <div className="mb-6">
            <h3 className="text-sm font-medium text-gray-400 mb-3">选择节点</h3>
            <div className="relative">
              <button
                onClick={() => setServerDropdownOpen(!serverDropdownOpen)}
                disabled={connection.connected || connection.connecting}
                className="w-full glass rounded-xl p-4 flex items-center justify-between hover:bg-white/5 transition-all disabled:opacity-50 disabled:cursor-not-allowed"
              >
                <div className="flex items-center gap-3">
                  <Globe size={20} className="text-blue-400" />
                  <div className="text-left">
                    <p className="font-medium text-white">{selectedServer?.name || '选择服务器'}</p>
                    <p className="text-xs text-gray-400">{selectedServer?.location || '-'}</p>
                  </div>
                </div>
                <ChevronDown size={18} className={`text-gray-400 transition-transform ${serverDropdownOpen ? 'rotate-180' : ''}`} />
              </button>

              {serverDropdownOpen && (
                <div className="absolute top-full left-0 right-0 mt-2 glass rounded-xl overflow-hidden z-50 max-h-60 overflow-y-auto">
                  {serversArray.map((server) => (
                    <button
                      key={server.id}
                      onClick={() => {
                        setSelectedServer(server);
                        setServerDropdownOpen(false);
                      }}
                      className={`w-full p-3 flex items-center justify-between hover:bg-white/10 transition-all ${
                        selectedServer?.id === server.id ? 'bg-white/10' : ''
                      }`}
                    >
                      <div className="flex items-center gap-3">
                        <div
                          className={`w-2 h-2 rounded-full ${
                            server.status === 'online' ? 'bg-green-400' : 'bg-red-400'
                          }`}
                        />
                        <div className="text-left">
                          <p className="font-medium text-white text-sm">{server.name}</p>
                          <p className="text-xs text-gray-400">{server.location}</p>
                        </div>
                      </div>
                      <span className="text-xs text-gray-500">
                        {formatServerAddress(server.address, server.port)}
                      </span>
                    </button>
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="mt-auto">
            <div className={`rounded-xl p-4 mb-4 ${
              connection.connected ? 'bg-green-500/10 border border-green-500/30' :
              connection.connecting ? 'bg-yellow-500/10 border border-yellow-500/30' :
              'bg-gray-500/10 border border-gray-500/30'
            }`}>
              <div className="flex items-center gap-3">
                {connection.connected ? (
                  <Wifi className="text-green-400 animate-pulse" size={20} />
                ) : connection.connecting ? (
                  <RefreshCw className="text-yellow-400 animate-spin" size={20} />
                ) : (
                  <WifiOff className="text-gray-400" size={20} />
                )}
                <div className="flex-1 min-w-0">
                  <p className={`font-medium text-sm ${
                    connection.connected ? 'text-green-400' :
                    connection.connecting ? 'text-yellow-400' :
                    'text-gray-400'
                  }`}>
                    {connection.connected ? '已连接' :
                     connection.connecting ? '连接中...' :
                     connection.disconnecting ? '断开中...' :
                     '未连接'}
                  </p>
                  {connection.connected && connection.startTime && (
                    <p className="text-xs text-gray-400">
                      时长: {formatDuration(connectionDuration)}
                    </p>
                  )}
                </div>
              </div>
            </div>

            {/* Error banner: always visible when connection.errorMessage is set */}
            {connection.errorMessage && (
              <div className="mb-4 rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3 flex items-start gap-3">
                <AlertCircle size={18} className="text-rose-400 mt-0.5 shrink-0" />
                <div className="flex-1 min-w-0 text-sm text-rose-200 break-words">
                  <div className="font-semibold text-rose-300 mb-0.5">连接错误</div>
                  <div className="text-xs leading-relaxed">{connection.errorMessage}</div>
                </div>
                <button
                  onClick={clearConnectionError}
                  className="text-rose-300/70 hover:text-rose-200 transition"
                  title="关闭错误提示"
                >
                  <X size={16} />
                </button>
              </div>
            )}

            {connection.connecting ? (
              // Connecting → show two buttons: 取消连接 (primary-ish warning) +
              // a disabled indicator with spinner so user can clearly abort.
              <div className="flex gap-2">
                <button
                  disabled
                  className="flex-1 py-4 rounded-xl font-semibold opacity-60 cursor-not-allowed flex items-center justify-center gap-2 bg-gradient-to-r from-blue-500 to-purple-600 text-white"
                >
                  <RefreshCw size={20} className="animate-spin" />
                  连接中...
                </button>
                <button
                  onClick={handleCancelConnect}
                  className="px-5 py-4 rounded-xl font-semibold bg-amber-500/20 hover:bg-amber-500/30 border border-amber-500/40 text-amber-200 transition-all duration-300 flex items-center justify-center gap-2 transform hover:scale-[1.02] active:scale-[0.98]"
                  title="立即取消当前连接并清理系统代理状态"
                >
                  <X size={20} />
                  取消连接
                </button>
              </div>
            ) : (
              <button
                onClick={connection.connected ? handleDisconnect : () => handleConnect()}
                disabled={connection.disconnecting || !selectedServer}
                className={`w-full py-4 rounded-xl font-semibold transition-all duration-300 flex items-center justify-center gap-2 ${
                  connection.connected
                    ? 'bg-gradient-to-r from-red-500 to-pink-600 hover:from-red-600 hover:to-pink-700'
                    : 'bg-gradient-to-r from-blue-500 to-purple-600 hover:from-blue-600 hover:to-purple-700'
                } text-white disabled:opacity-50 disabled:cursor-not-allowed transform hover:scale-[1.02] active:scale-[0.98]`}
              >
                {connection.disconnecting ? (
                  <RefreshCw size={20} className="animate-spin" />
                ) : connection.connected ? (
                  <Power size={20} />
                ) : (
                  <Power size={20} />
                )}
                {connection.disconnecting ? '断开中...' :
                 connection.connected ? '断开连接' :
                 '连接代理'}
              </button>
            )}
          </div>
        </aside>

        <main className="flex-1 flex flex-col overflow-hidden">
          <div className="px-6 py-4 border-b border-white/10">
            <div className="flex gap-4">
              <button
                onClick={() => setActiveTab('overview')}
                className={`px-4 py-2 rounded-lg font-medium transition-all ${
                  activeTab === 'overview'
                    ? 'bg-white/10 text-white'
                    : 'text-gray-400 hover:text-white hover:bg-white/5'
                }`}
              >
                概览
              </button>
              <button
                onClick={() => setActiveTab('logs')}
                className={`px-4 py-2 rounded-lg font-medium transition-all ${
                  activeTab === 'logs'
                    ? 'bg-white/10 text-white'
                    : 'text-gray-400 hover:text-white hover:bg-white/5'
                }`}
              >
                日志
              </button>
            </div>
          </div>

          <div className="flex-1 overflow-hidden p-6">
            {activeTab === 'overview' ? (
              <div className="h-full overflow-y-auto">
                <div className="grid grid-cols-2 gap-6 mb-6">
                  <div className="glass rounded-xl p-6">
                    <div className="flex items-center gap-3 mb-4">
                      <div className="w-10 h-10 rounded-lg bg-blue-500/20 flex items-center justify-center">
                        <Server size={20} className="text-blue-400" />
                      </div>
                      <h3 className="font-semibold text-white">服务器信息</h3>
                    </div>
                    {connection.connected && connection.currentServer ? (
                      <div className="space-y-2">
                        <div className="flex justify-between">
                          <span className="text-gray-400 text-sm">节点名称</span>
                          <span className="text-white text-sm">{connection.currentServer.name}</span>
                        </div>
                        <div className="flex justify-between">
                          <span className="text-gray-400 text-sm">服务器地址</span>
                          <span className="text-white text-sm">{formatServerAddress(connection.currentServer.address, connection.currentServer.port)}</span>
                        </div>
                        <div className="flex justify-between">
                          <span className="text-gray-400 text-sm">端口</span>
                          <span className="text-white text-sm">{connection.currentServer.port}</span>
                        </div>
                        <div className="flex justify-between">
                          <span className="text-gray-400 text-sm">位置</span>
                          <span className="text-white text-sm">{connection.currentServer.location}</span>
                        </div>
                      </div>
                    ) : (
                      <div className="flex items-center gap-2 text-gray-500">
                        <AlertCircle size={16} />
                        <span className="text-sm">未连接到服务器</span>
                      </div>
                    )}
                  </div>

                  <div className="glass rounded-xl p-6">
                    <div className="flex items-center gap-3 mb-4">
                      <div className="w-10 h-10 rounded-lg bg-purple-500/20 flex items-center justify-center">
                        <Database size={20} className="text-purple-400" />
                      </div>
                      <h3 className="font-semibold text-white">代理配置</h3>
                    </div>
                    <div className="space-y-2">
                      <div className="flex justify-between">
                        <span className="text-gray-400 text-sm">代理类型</span>
                        <select
                          value={config.proxyType}
                          onChange={(e) => updateConfig({ proxyType: e.target.value as 'http' | 'socks5' })}
                          disabled={connection.connected}
                          className="bg-white/10 text-white text-sm px-2 py-1 rounded border border-white/20 disabled:opacity-50"
                        >
                          <option value="http" className="bg-gray-800 text-white">HTTP</option>
                          <option value="socks5" className="bg-gray-800 text-white">SOCKS5</option>
                        </select>
                      </div>
                      <div className="flex justify-between">
                        <span className="text-gray-400 text-sm">本地端口</span>
                        <span className="text-white text-sm">
                          {config.proxyType === 'http' ? config.httpPort : config.socksPort}
                        </span>
                      </div>
                      <div className="flex justify-between">
                        <span className="text-gray-400 text-sm">加密协议</span>
                        <span className="text-white text-sm">AES-256-GCM</span>
                      </div>
                    </div>
                  </div>
                </div>

                <div className="grid grid-cols-3 gap-6 mb-6">
                  <div className="glass rounded-xl p-6 text-center">
                    <Clock size={32} className="mx-auto mb-3 text-blue-400" />
                    <p className="text-2xl font-bold text-white">
                      {connection.connected ? formatDuration(connectionDuration) : '--:--:--'}
                    </p>
                    <p className="text-sm text-gray-400 mt-1">连接时长</p>
                  </div>
                  <div className="glass rounded-xl p-6 text-center">
                    <Database size={32} className="mx-auto mb-3 text-green-400" />
                    <p className="text-2xl font-bold text-white">
                      {user ? formatBytes(user.trafficUsed) : '-'}
                    </p>
                    <p className="text-sm text-gray-400 mt-1">已用流量</p>
                  </div>
                  <div className="glass rounded-xl p-6 text-center">
                    <Globe size={32} className="mx-auto mb-3 text-purple-400" />
                    <p className="text-2xl font-bold text-white">
                      {user ? formatBytes(user.trafficTotal - user.trafficUsed) : '-'}
                    </p>
                    <p className="text-sm text-gray-400 mt-1">剩余流量</p>
                  </div>
                </div>

                <div className="glass rounded-xl p-6">
                  <h3 className="font-semibold text-white mb-4">使用说明</h3>
                  <div className="space-y-3 text-sm text-gray-400">
                    <div className="flex items-start gap-3">
                      <div className="w-6 h-6 rounded-full bg-blue-500/20 flex items-center justify-center flex-shrink-0 mt-0.5">
                        <span className="text-blue-400 text-xs font-bold">1</span>
                      </div>
                      <p>选择左侧的服务器节点，点击"连接代理"按钮建立连接</p>
                    </div>
                    <div className="flex items-start gap-3">
                      <div className="w-6 h-6 rounded-full bg-blue-500/20 flex items-center justify-center flex-shrink-0 mt-0.5">
                        <span className="text-blue-400 text-xs font-bold">2</span>
                      </div>
                      <p>系统代理会在连接成功后自动启用，无需手动配置浏览器代理</p>
                    </div>
                    <div className="flex items-start gap-3">
                      <div className="w-6 h-6 rounded-full bg-blue-500/20 flex items-center justify-center flex-shrink-0 mt-0.5">
                        <span className="text-blue-400 text-xs font-bold">3</span>
                      </div>
                      <p>可以在"代理配置"中选择HTTP或SOCKS5代理类型</p>
                    </div>
                    <div className="flex items-start gap-3">
                      <div className="w-6 h-6 rounded-full bg-blue-500/20 flex items-center justify-center flex-shrink-0 mt-0.5">
                        <span className="text-blue-400 text-xs font-bold">4</span>
                      </div>
                      <p>连接成功后，所有通过代理的流量都会加密传输，保护您的隐私安全</p>
                    </div>
                  </div>
                </div>
              </div>
            ) : (
              <div className="h-full flex flex-col">
                <div className="flex items-center justify-between mb-4">
                  <h3 className="font-semibold text-white">连接日志</h3>
                  <div className="flex gap-2">
                    <button
                      onClick={handleCopyLogs}
                      className="px-3 py-1.5 rounded-lg bg-white/10 hover:bg-white/20 text-gray-300 text-sm flex items-center gap-2 transition-all"
                    >
                      {copied ? <Check size={14} className="text-green-400" /> : <Copy size={14} />}
                      {copied ? '已复制' : '复制'}
                    </button>
                    <button
                      onClick={async () => {
                        await clearLogsAPI();
                        clearLogs();
                        setLocalLogs([]);
                      }}
                      className="px-3 py-1.5 rounded-lg bg-white/10 hover:bg-white/20 text-gray-300 text-sm flex items-center gap-2 transition-all"
                    >
                      <Trash2 size={14} />
                      清空
                    </button>
                    <button
                      onClick={() => setAutoScroll(!autoScroll)}
                      className={`px-3 py-1.5 rounded-lg text-sm flex items-center gap-2 transition-all ${autoScroll ? 'bg-blue-500/30 hover:bg-blue-500/40 text-blue-300' : 'bg-white/10 hover:bg-white/20 text-gray-300'}`}
                      title={autoScroll ? '点击停止自动滚动' : '点击恢复自动滚动'}
                    >
                      {autoScroll ? <ArrowDown size={14} /> : <ArrowUp size={14} />}
                      {autoScroll ? '自动滚动' : '已暂停'}
                    </button>
                  </div>
                </div>

                <div
                  ref={logsContainerRef}
                  onScroll={handleLogsScroll}
                  className="flex-1 glass rounded-xl p-4 overflow-y-auto font-mono text-sm"
                >
                  {localLogs.length === 0 && logs.length === 0 ? (
                    <div className="h-full flex items-center justify-center text-gray-500">
                      <p>暂无日志</p>
                    </div>
                  ) : (
                    <div className="space-y-1">
                      {localLogs.map((log, index) => (
                        <div key={`local-${index}`} className={`log-${getLogLevel(log)}`}>
                          {log}
                        </div>
                      ))}
                      {logs.map((log, index) => (
                        <div key={`store-${index}`} className={`log-${log.level}`}>
                          [{log.timestamp}] [{log.level.toUpperCase()}] {log.message}
                        </div>
                      ))}
                      <div ref={logsEndRef} />
                    </div>
                  )}
                </div>
              </div>
            )}
          </div>
        </main>

        {/* 网络诊断弹窗 */}
        <NetworkDiagnoseModal
          open={showDiagnose}
          onClose={() => setShowDiagnose(false)}
          request={{
            nodes: serversArray.map((s) => ({
              id: s.id,
              name: s.name,
              address: s.address,
              port: s.port,
            })),
            managerApiUrl: config.managerApiUrl,
            nodeApiUrl: config.nodeApiUrl,
          }}
        />
      </div>
    </div>
  );
}
