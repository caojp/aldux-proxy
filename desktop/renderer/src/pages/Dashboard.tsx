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
} from 'lucide-react';
import { useAppStore } from '../store';
import { connectProxy, disconnectProxy, getConnectionStatus, getLogs, clearLogsAPI, fetchDashboardData, getRefreshedToken, checkTokenValid } from '../utils/api';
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

  useEffect(() => {
    console.log('Dashboard user changed:', user);
    if (!user) {
      navigate('/login');
    }
  }, [user, navigate]);

  useEffect(() => {
    if (connection.connected && connection.currentServer) {
      try {
        if (window.electronAPI?.updateConnectionStatus) {
          window.electronAPI.updateConnectionStatus(true, connection.currentServer.name);
        }
      } catch (err) {
        console.error('Update connection status error:', err);
      }
    } else if (!connection.connected) {
      try {
        if (window.electronAPI?.updateConnectionStatus) {
          window.electronAPI.updateConnectionStatus(false, '');
        }
      } catch (err) {
        console.error('Update connection status error:', err);
      }
    }
  }, [connection.connected, connection.currentServer]);

  useEffect(() => {
    const interval = setInterval(async () => {
      try {
        const status = await getConnectionStatus();
        const logData = await getLogs();
        
        setLocalLogs(logData.logs);
        
        if (status.connected && !connection.connected) {
          connectionSuccess();
        } else if (!status.connected && connection.connected) {
          disconnectionSuccess();
        }
      } catch (err) {
        console.error('Polling error:', err);
      }
    }, 2000);

    return () => clearInterval(interval);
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

  const handleConnect = async () => {
    if (!selectedServer || !user) {
      addLog('error', '请先选择服务器节点');
      return;
    }

    console.log('handleConnect started:', { 
      server: selectedServer.name, 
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
          addLog('error', `登录凭证已过期，请重新登录 (${tokenCheck.message || 'Token invalid'})`);
          connectionFailed();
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

    startConnecting(selectedServer);
    addLog('info', `正在连接到服务器: ${selectedServer.name}...`);

    // 设置超时（30秒）
    const timeoutId = setTimeout(() => {
      addLog('error', '连接超时，请检查本地服务是否启动');
      connectionFailed();
    }, 30000);

    try {
      const result = await connectProxy({
        serverId: selectedServer.id,
        serverName: selectedServer.name,
        serverAddress: selectedServer.address,
        serverPort: selectedServer.port,
        serverWsPath: selectedServer.wsPath,
        nodeApiUrl: config.nodeApiUrl,
        managerApiUrl: config.managerApiUrl,
        socksPort: config.socksPort,
        httpPort: config.httpPort,
        proxyType: config.proxyType,
      });
      
      clearTimeout(timeoutId);
      console.log('connectProxy result:', result);

      if (result.success) {
        addLog('info', `成功连接到: ${selectedServer.name}`);
        updateConfig({ selectedServer: selectedServer.id });
        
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
        const msg = String(result.message || '').toLowerCase();
        const isAuthError = msg.includes('token') && (
          msg.includes('expired') || msg.includes('invalid') || msg.includes('unauthorized')
        ) || msg.includes('401') || msg.includes('unauthorized') || msg.includes('认证失败');
        
        addLog('error', `连接失败: ${result.message}`);
        connectionFailed();
        
        if (isAuthError) {
          addLog('error', '登录凭证已失效，请重新登录');
          logout();
          setTimeout(() => navigate('/login', { replace: true }), 500);
        }
      }
    } catch (err: any) {
      clearTimeout(timeoutId);
      console.error('handleConnect error:', err);
      const errMsg = String(err.message || '');
      addLog('error', `连接异常: ${errMsg || '未知错误'}`);
      connectionFailed();
      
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
                <div>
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

            <button
              onClick={connection.connected ? handleDisconnect : handleConnect}
              disabled={connection.connecting || connection.disconnecting || !selectedServer}
              className={`w-full py-4 rounded-xl font-semibold transition-all duration-300 flex items-center justify-center gap-2 ${
                connection.connected
                  ? 'bg-gradient-to-r from-red-500 to-pink-600 hover:from-red-600 hover:to-pink-700'
                  : 'bg-gradient-to-r from-blue-500 to-purple-600 hover:from-blue-600 hover:to-purple-700'
              } text-white disabled:opacity-50 disabled:cursor-not-allowed transform hover:scale-[1.02] active:scale-[0.98]`}
            >
              {connection.connecting ? (
                <RefreshCw size={20} className="animate-spin" />
              ) : connection.disconnecting ? (
                <RefreshCw size={20} className="animate-spin" />
              ) : connection.connected ? (
                <Power size={20} />
              ) : (
                <Power size={20} />
              )}
              {connection.connecting ? '连接中...' :
               connection.disconnecting ? '断开中...' :
               connection.connected ? '断开连接' :
               '连接代理'}
            </button>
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
