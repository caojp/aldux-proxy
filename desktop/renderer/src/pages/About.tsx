import { useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  Info,
  Shield,
  Download,
  RefreshCw,
  Check,
  AlertCircle,
  Github,
  Globe,
  Mail,
} from 'lucide-react';

const APP_VERSION = '1.0.0';
const APP_BUILD_DATE = '2024-06-01';

export default function About() {
  const navigate = useNavigate();
  const [checkingUpdate, setCheckingUpdate] = useState(false);
  const [updateStatus, setUpdateStatus] = useState<'idle' | 'checking' | 'latest' | 'available' | 'error'>('idle');
  const [updateProgress, setUpdateProgress] = useState(0);

  const handleCheckUpdate = async () => {
    setUpdateStatus('checking');
    setCheckingUpdate(true);

    try {
      // 模拟检查更新
      await new Promise((resolve) => setTimeout(resolve, 2000));
      
      // 模拟当前已是最新版本
      setUpdateStatus('latest');
    } catch (err) {
      setUpdateStatus('error');
    } finally {
      setCheckingUpdate(false);
    }
  };

  const handleDownloadUpdate = () => {
    // 模拟下载更新
    setUpdateStatus('available');
    setUpdateProgress(0);
    
    const interval = setInterval(() => {
      setUpdateProgress((prev) => {
        if (prev >= 100) {
          clearInterval(interval);
          return 100;
        }
        return prev + 10;
      });
    }, 300);
  };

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
                  <p className="text-lg font-semibold text-white">{APP_VERSION}</p>
                </div>
                <div className="w-px h-10 bg-white/10" />
                <div className="text-center">
                  <p className="text-xs text-gray-500 mb-1">构建日期</p>
                  <p className="text-lg font-semibold text-white">{APP_BUILD_DATE}</p>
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
              {updateStatus === 'idle' && (
                <p className="text-gray-400 text-sm">点击下方按钮检查是否有新版本可用</p>
              )}

              {updateStatus === 'checking' && (
                <div className="flex items-center gap-3 text-yellow-400">
                  <RefreshCw size={18} className="animate-spin" />
                  <span className="text-sm">正在检查更新...</span>
                </div>
              )}

              {updateStatus === 'latest' && (
                <div className="flex items-center gap-3 text-green-400">
                  <Check size={18} />
                  <span className="text-sm">当前已是最新版本</span>
                </div>
              )}

              {updateStatus === 'available' && (
                <div className="space-y-3">
                  <div className="flex items-center gap-3 text-blue-400">
                    <Download size={18} />
                    <span className="text-sm">发现新版本，正在下载...</span>
                  </div>
                  <div className="w-full h-2 bg-white/10 rounded-full overflow-hidden">
                    <div
                      className="h-full bg-gradient-to-r from-blue-500 to-purple-600 rounded-full transition-all duration-300"
                      style={{ width: `${updateProgress}%` }}
                    />
                  </div>
                  <p className="text-xs text-gray-400 text-right">{updateProgress}%</p>
                </div>
              )}

              {updateStatus === 'error' && (
                <div className="flex items-center gap-3 text-red-400">
                  <AlertCircle size={18} />
                  <span className="text-sm">检查更新失败，请稍后重试</span>
                </div>
              )}

              <div className="flex gap-3">
                <button
                  onClick={handleCheckUpdate}
                  disabled={checkingUpdate || updateStatus === 'available'}
                  className="flex-1 py-3 px-4 bg-gradient-to-r from-blue-500 to-purple-600 hover:from-blue-600 hover:to-purple-700 text-white font-semibold rounded-xl transition-all duration-300 disabled:opacity-50 disabled:cursor-not-allowed transform hover:scale-[1.02] active:scale-[0.98] flex items-center justify-center gap-2"
                >
                  {checkingUpdate ? (
                    <RefreshCw size={18} className="animate-spin" />
                  ) : (
                    <RefreshCw size={18} />
                  )}
                  {checkingUpdate ? '检查中...' : '检查更新'}
                </button>
                {updateStatus === 'available' && (
                  <button
                    onClick={handleDownloadUpdate}
                    className="py-3 px-4 bg-gradient-to-r from-green-500 to-emerald-600 hover:from-green-600 hover:to-emerald-700 text-white font-semibold rounded-xl transition-all duration-300 transform hover:scale-[1.02] active:scale-[0.98] flex items-center gap-2"
                  >
                    <Download size={18} />
                    下载更新
                  </button>
                )}
              </div>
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
