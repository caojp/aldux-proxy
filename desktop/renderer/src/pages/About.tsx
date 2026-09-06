import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  Info,
  Shield,
  Download,
  Github,
  Globe,
  Mail,
  RefreshCw,
  CheckCircle,
  XCircle,
} from 'lucide-react';

type UpdateStatus =
  | 'idle'
  | 'checking'
  | 'available'
  | 'not-available'
  | 'downloading'
  | 'downloaded'
  | 'error';

export default function About() {
  const navigate = useNavigate();
  const [appVersion, setAppVersion] = useState<string>('1.0.0');
  const [status, setStatus] = useState<UpdateStatus>('idle');
  const [latestVersion, setLatestVersion] = useState<string>('');
  const [releaseNotes, setReleaseNotes] = useState<string>('');
  const [downloadPercent, setDownloadPercent] = useState<number>(0);
  const [downloadSpeed, setDownloadSpeed] = useState<number>(0);
  const [errorMessage, setErrorMessage] = useState<string>('');

  // 读取真实的应用版本号
  useEffect(() => {
    window.electronAPI
      ?.getAppVersion?.()
      ?.then((v) => v && setAppVersion(v))
      .catch(() => {});
  }, []);

  // 监听主进程推送的更新事件
  useEffect(() => {
    if (!window.electronAPI?.onUpdaterEvent) return;
    const off = window.electronAPI.onUpdaterEvent((payload) => {
      switch (payload.event) {
        case 'checking':
          setStatus('checking');
          break;
        case 'update-available':
          setStatus('available');
          setLatestVersion(payload.version || '');
          setReleaseNotes(payload.releaseNotes || '');
          break;
        case 'update-not-available':
          setStatus('not-available');
          break;
        case 'downloading':
          setStatus('downloading');
          setDownloadPercent(0);
          break;
        case 'download-progress':
          setDownloadPercent(payload.percent || 0);
          setDownloadSpeed(payload.bytesPerSecond || 0);
          break;
        case 'downloaded':
          setStatus('downloaded');
          setLatestVersion(payload.version || latestVersion);
          break;
        case 'error':
          setStatus('error');
          setErrorMessage(payload.message || '未知错误');
          break;
      }
    });
    return off;
  }, [latestVersion]);

  const handleCheck = () => {
    setErrorMessage('');
    window.electronAPI?.checkForUpdate?.()?.catch(() => {});
  };

  const handleDownload = () => {
    setErrorMessage('');
    window.electronAPI?.downloadUpdate?.()?.catch(() => {});
  };

  const handleInstall = () => {
    window.electronAPI?.installUpdate?.()?.catch(() => {});
  };

  const formatSpeed = (bps: number): string => {
    if (!bps) return '0 B/s';
    if (bps < 1024) return `${bps.toFixed(0)} B/s`;
    if (bps < 1024 * 1024) return `${(bps / 1024).toFixed(1)} KB/s`;
    return `${(bps / 1024 / 1024).toFixed(1)} MB/s`;
  };

  const isBusy = status === 'checking' || status === 'downloading';

  return (
    <div className="h-screen flex flex-col">
      {/* 顶部导航栏 */}
      <header className="glass border-b border-white/10 px-6 py-4">
        <div className="flex items-center gap-4">
          <button
            onClick={() => navigate('/dashboard')}
            className="p-2 rounded-lg hover:bg-white/10 text-gray-400 hover:text-white transition-all"
          >
            <ArrowLeft size={20} />
          </button>
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-blue-500 to-purple-600 flex items-center justify-center">
              <Info size={20} className="text-white" />
            </div>
            <div>
              <h1 className="text-lg font-bold text-white">关于</h1>
              <p className="text-xs text-gray-400">版本信息与更新</p>
            </div>
          </div>
        </div>
      </header>

      {/* 主内容区 */}
      <div className="flex-1 overflow-y-auto p-6">
        <div className="max-w-2xl mx-auto space-y-6">
          {/* 应用信息 */}
          <div className="glass rounded-xl p-8 text-center">
            <div className="w-24 h-24 mx-auto mb-6 rounded-2xl bg-gradient-to-br from-blue-500 to-purple-600 flex items-center justify-center animate-float">
              <Shield size={48} className="text-white" />
            </div>
            <h2 className="text-2xl font-bold text-white mb-2">Aldux Proxy</h2>
            <p className="text-gray-400 mb-4">安全、快速、稳定的代理服务</p>

            <div className="glass rounded-xl p-4 inline-block">
              <div className="flex items-center gap-6">
                <div className="text-center">
                  <p className="text-xs text-gray-500 mb-1">版本号</p>
                  <p className="text-lg font-semibold text-white">{appVersion}</p>
                </div>
              </div>
            </div>
          </div>

          {/* 检查更新 */}
          <div className="glass rounded-xl p-6">
            <div className="flex items-center gap-3 mb-6">
              <div className="w-10 h-10 rounded-lg bg-blue-500/20 flex items-center justify-center">
                <Download size={20} className="text-blue-400" />
              </div>
              <h2 className="text-lg font-semibold text-white">检查更新</h2>
            </div>

            <div className="space-y-4">
              {/* idle / 初始 */}
              {status === 'idle' && (
                <div>
                  <p className="text-gray-400 text-sm mb-4">点击下方按钮检查是否有新版本可用</p>
                  <button
                    onClick={handleCheck}
                    className="flex items-center gap-2 px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white rounded-lg transition-colors"
                  >
                    <RefreshCw size={16} />
                    检查更新
                  </button>
                </div>
              )}

              {/* checking */}
              {status === 'checking' && (
                <div className="flex items-center gap-3 p-4 bg-blue-500/10 border border-blue-500/30 rounded-xl">
                  <RefreshCw size={18} className="text-blue-400 animate-spin" />
                  <p className="text-blue-300 text-sm">正在检查更新...</p>
                </div>
              )}

              {/* not-available */}
              {status === 'not-available' && (
                <div className="flex items-start gap-3 p-4 bg-green-500/10 border border-green-500/30 rounded-xl">
                  <CheckCircle size={18} className="text-green-400 mt-0.5 flex-shrink-0" />
                  <div>
                    <p className="text-green-400 text-sm font-medium">当前已是最新版本</p>
                    <p className="text-gray-400 text-xs mt-1">版本 v{appVersion}，暂无可用更新</p>
                  </div>
                  <button
                    onClick={handleCheck}
                    className="ml-auto text-xs text-gray-400 hover:text-white"
                  >
                    重新检查
                  </button>
                </div>
              )}

              {/* available */}
              {status === 'available' && (
                <div className="space-y-3">
                  <div className="flex items-start gap-3 p-4 bg-yellow-500/10 border border-yellow-500/30 rounded-xl">
                    <Download size={18} className="text-yellow-400 mt-0.5 flex-shrink-0" />
                    <div className="flex-1">
                      <p className="text-yellow-400 text-sm font-medium">发现新版本 v{latestVersion}</p>
                      {releaseNotes && (
                        <p className="text-gray-400 text-xs mt-1 whitespace-pre-wrap">{releaseNotes}</p>
                      )}
                    </div>
                  </div>
                  <button
                    onClick={handleDownload}
                    className="flex items-center gap-2 px-4 py-2 bg-blue-600 hover:bg-blue-700 text-white rounded-lg transition-colors"
                  >
                    <Download size={16} />
                    下载更新
                  </button>
                </div>
              )}

              {/* downloading */}
              {status === 'downloading' && (
                <div className="space-y-3">
                  <div className="flex items-center justify-between text-sm text-gray-300">
                    <span>正在下载 v{latestVersion}...</span>
                    <span>{downloadPercent.toFixed(1)}%</span>
                  </div>
                  <div className="w-full h-2 bg-white/10 rounded-full overflow-hidden">
                    <div
                      className="h-full bg-gradient-to-r from-blue-500 to-purple-500 transition-all duration-200"
                      style={{ width: `${downloadPercent}%` }}
                    />
                  </div>
                  <div className="text-xs text-gray-500">{formatSpeed(downloadSpeed)}</div>
                </div>
              )}

              {/* downloaded */}
              {status === 'downloaded' && (
                <div className="space-y-3">
                  <div className="flex items-start gap-3 p-4 bg-green-500/10 border border-green-500/30 rounded-xl">
                    <CheckCircle size={18} className="text-green-400 mt-0.5 flex-shrink-0" />
                    <div>
                      <p className="text-green-400 text-sm font-medium">更新 v{latestVersion} 下载完成</p>
                      <p className="text-gray-400 text-xs mt-1">点击下方按钮立即安装并重启应用</p>
                    </div>
                  </div>
                  <button
                    onClick={handleInstall}
                    className="flex items-center gap-2 px-4 py-2 bg-green-600 hover:bg-green-700 text-white rounded-lg transition-colors"
                  >
                    <RefreshCw size={16} />
                    安装并重启
                  </button>
                </div>
              )}

              {/* error */}
              {status === 'error' && (
                <div className="space-y-3">
                  <div className="flex items-start gap-3 p-4 bg-red-500/10 border border-red-500/30 rounded-xl">
                    <XCircle size={18} className="text-red-400 mt-0.5 flex-shrink-0" />
                    <div>
                      <p className="text-red-400 text-sm font-medium">更新检查失败</p>
                      <p className="text-gray-400 text-xs mt-1">{errorMessage}</p>
                    </div>
                  </div>
                  <button
                    onClick={handleCheck}
                    disabled={isBusy}
                    className="flex items-center gap-2 px-4 py-2 bg-blue-600 hover:bg-blue-700 disabled:opacity-50 text-white rounded-lg transition-colors"
                  >
                    <RefreshCw size={16} />
                    重试
                  </button>
                </div>
              )}
            </div>
          </div>

          {/* 功能特性 */}
          <div className="glass rounded-xl p-6">
            <div className="flex items-center gap-3 mb-6">
              <div className="w-10 h-10 rounded-lg bg-purple-500/20 flex items-center justify-center">
                <Shield size={20} className="text-purple-400" />
              </div>
              <h2 className="text-lg font-semibold text-white">功能特性</h2>
            </div>

            <div className="grid grid-cols-2 gap-4">
              <div className="p-4 bg-white/5 rounded-xl">
                <h3 className="font-medium text-white mb-2">🔐 安全加密</h3>
                <p className="text-sm text-gray-400">采用 AES-256-GCM 加密算法，保护您的数据安全</p>
              </div>
              <div className="p-4 bg-white/5 rounded-xl">
                <h3 className="font-medium text-white mb-2">⚡ 高速传输</h3>
                <p className="text-sm text-gray-400">多路复用技术，提供极速的网络体验</p>
              </div>
              <div className="p-4 bg-white/5 rounded-xl">
                <h3 className="font-medium text-white mb-2">🌍 多节点</h3>
                <p className="text-sm text-gray-400">全球多地区节点，自由切换，畅享网络</p>
              </div>
              <div className="p-4 bg-white/5 rounded-xl">
                <h3 className="font-medium text-white mb-2">📊 流量统计</h3>
                <p className="text-sm text-gray-400">实时流量监控，使用情况一目了然</p>
              </div>
            </div>
          </div>

          {/* 联系我们 */}
          <div className="glass rounded-xl p-6">
            <div className="flex items-center gap-3 mb-6">
              <div className="w-10 h-10 rounded-lg bg-green-500/20 flex items-center justify-center">
                <Mail size={20} className="text-green-400" />
              </div>
              <h2 className="text-lg font-semibold text-white">联系我们</h2>
            </div>

            <div className="space-y-4">
              <a
                href="https://gitee.com/caojp/aldux-proxy"
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center gap-3 p-4 bg-white/5 rounded-xl hover:bg-white/10 transition-all group"
              >
                <Github size={20} className="text-gray-400 group-hover:text-white transition-colors" />
                <div>
                  <p className="font-medium text-white">Gitee</p>
                  <p className="text-sm text-gray-400">gitee.com/caojp/aldux-proxy</p>
                </div>
              </a>
              <a
                href="https://aldux-proxy.com"
                target="_blank"
                rel="noopener noreferrer"
                className="flex items-center gap-3 p-4 bg-white/5 rounded-xl hover:bg-white/10 transition-all group"
              >
                <Globe size={20} className="text-gray-400 group-hover:text-white transition-colors" />
                <div>
                  <p className="font-medium text-white">官方网站</p>
                  <p className="text-sm text-gray-400">www.aldux-proxy.com</p>
                </div>
              </a>
              <a
                href="mailto:support@aldux-proxy.com"
                className="flex items-center gap-3 p-4 bg-white/5 rounded-xl hover:bg-white/10 transition-all group"
              >
                <Mail size={20} className="text-gray-400 group-hover:text-white transition-colors" />
                <div>
                  <p className="font-medium text-white">技术支持</p>
                  <p className="text-sm text-gray-400">support@aldux-proxy.com</p>
                </div>
              </a>
            </div>
          </div>

          {/* 版权信息 */}
          <div className="text-center text-gray-500 text-sm">
            <p>© 2024 Aldux Proxy. All rights reserved.</p>
            <p className="mt-1">本软件仅供学习交流使用，请遵守相关法律法规</p>
          </div>
        </div>
      </div>
    </div>
  );
}
