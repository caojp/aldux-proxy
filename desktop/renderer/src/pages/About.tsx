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

const FEATURES = [
  { title: '安全加密', desc: 'TLS 1.3 + AES-256-GCM，全程保护数据传输' },
  { title: '高速传输', desc: '多路复用技术，单连接承载多流，延迟更低' },
  { title: '多节点', desc: '多地区节点自由切换，按需选择最优线路' },
  { title: '流量统计', desc: '用量与到期时间定时刷新，使用情况一目了然' },
];

export default function About() {
  const navigate = useNavigate();
  const [appVersion, setAppVersion] = useState<string>('1.0.0');
  const [status, setStatus] = useState<UpdateStatus>('idle');
  const [latestVersion, setLatestVersion] = useState<string>('');
  const [releaseNotes, setReleaseNotes] = useState<string>('');
  const [downloadPercent, setDownloadPercent] = useState<number>(0);
  const [downloadSpeed, setDownloadSpeed] = useState<number>(0);
  const [errorMessage, setErrorMessage] = useState<string>('');

  useEffect(() => {
    window.electronAPI
      ?.getAppVersion?.()
      ?.then((v) => v && setAppVersion(v))
      .catch(() => {});
  }, []);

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
    // eslint-disable-next-line react-hooks/exhaustive-deps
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

  const bannerStyle = (kind: 'ok' | 'warn' | 'danger' | 'info') => {
    const map = {
      ok: 'var(--ok)',
      warn: 'var(--warn)',
      danger: 'var(--danger)',
      info: 'var(--info)',
    } as const;
    return {
      background: `rgb(${map[kind]} / 0.1)`,
      border: `1px solid rgb(${map[kind]} / 0.3)`,
      color: `rgb(${map[kind]})`,
    };
  };

  return (
    <div className="h-screen flex flex-col app-bg">
      <header className="app-header shrink-0 border-b border-line-subtle px-6 py-3">
        <div className="flex items-center gap-3">
          <button onClick={() => navigate('/dashboard')} className="icon-btn" title="返回">
            <ArrowLeft size={19} />
          </button>
          <div
            className="w-10 h-10 rounded-xl flex items-center justify-center"
            style={{ background: 'rgb(var(--brand))', color: 'rgb(var(--brand-fg))' }}
          >
            <Info size={19} />
          </div>
          <div>
            <h1 className="text-base font-semibold text-fg-primary leading-tight">关于</h1>
            <p className="text-xs text-fg-tertiary">版本信息与更新</p>
          </div>
        </div>
      </header>

      <div className="flex-1 overflow-y-auto p-6">
        <div className="max-w-2xl mx-auto space-y-5">
          {/* 应用信息 */}
          <div className="card p-8 text-center">
            <div
              className="w-20 h-20 mx-auto mb-5 rounded-2xl flex items-center justify-center"
              style={{ background: 'rgb(var(--brand))', color: 'rgb(var(--brand-fg))' }}
            >
              <Shield size={40} />
            </div>
            <h2 className="text-xl font-semibold text-fg-primary">Aldux Proxy</h2>
            <p className="text-sm text-fg-secondary mt-1.5">安全、快速、稳定的代理服务</p>
            <div className="mt-5 inline-flex items-center gap-2 px-4 py-2 rounded-full"
              style={{ background: 'rgb(var(--bg-inset))', border: '1px solid rgb(var(--border-subtle))' }}>
              <span className="text-xs text-fg-tertiary">当前版本</span>
              <span className="text-sm font-medium text-fg-primary">v{appVersion}</span>
            </div>
          </div>

          {/* 检查更新 */}
          <div className="card p-6">
            <div className="flex items-center gap-3 mb-5">
              <div className="w-9 h-9 rounded-lg flex items-center justify-center"
                style={{ background: 'rgb(var(--brand) / 0.12)', color: 'rgb(var(--brand))' }}>
                <Download size={17} />
              </div>
              <h2 className="text-[15px] font-semibold text-fg-primary">检查更新</h2>
            </div>

            <div className="space-y-4">
              {status === 'idle' && (
                <div>
                  <p className="text-sm text-fg-secondary mb-4">点击下方按钮检查是否有新版本可用</p>
                  <button onClick={handleCheck} className="btn btn-primary">
                    <RefreshCw size={16} />
                    检查更新
                  </button>
                </div>
              )}

              {status === 'checking' && (
                <div className="flex items-center gap-3 p-4 rounded-xl" style={bannerStyle('info')}>
                  <RefreshCw size={18} className="animate-spin shrink-0" />
                  <p className="text-sm">正在检查更新...</p>
                </div>
              )}

              {status === 'not-available' && (
                <div className="flex items-start gap-3 p-4 rounded-xl" style={bannerStyle('ok')}>
                  <CheckCircle size={18} className="mt-0.5 shrink-0" />
                  <div className="flex-1">
                    <p className="text-sm font-medium">当前已是最新版本</p>
                    <p className="text-xs text-fg-secondary mt-1">版本 v{appVersion}，暂无可用更新</p>
                  </div>
                  <button onClick={handleCheck} className="text-xs text-fg-secondary hover:text-fg-primary shrink-0">
                    重新检查
                  </button>
                </div>
              )}

              {status === 'available' && (
                <div className="space-y-3">
                  <div className="flex items-start gap-3 p-4 rounded-xl" style={bannerStyle('warn')}>
                    <Download size={18} className="mt-0.5 shrink-0" />
                    <div className="flex-1">
                      <p className="text-sm font-medium">发现新版本 v{latestVersion}</p>
                      {releaseNotes && (
                        <p className="text-xs text-fg-secondary mt-1 whitespace-pre-wrap">{releaseNotes}</p>
                      )}
                    </div>
                  </div>
                  <button onClick={handleDownload} className="btn btn-primary">
                    <Download size={16} />
                    下载更新
                  </button>
                </div>
              )}

              {status === 'downloading' && (
                <div className="space-y-3">
                  <div className="flex items-center justify-between text-sm">
                    <span className="text-fg-secondary">正在下载 v{latestVersion}...</span>
                    <span className="text-fg-primary font-medium">{downloadPercent.toFixed(1)}%</span>
                  </div>
                  <div className="w-full h-2 rounded-full overflow-hidden" style={{ background: 'rgb(var(--bg-inset))' }}>
                    <div
                      className="h-full rounded-full transition-all duration-200"
                      style={{ width: `${downloadPercent}%`, background: 'rgb(var(--brand))' }}
                    />
                  </div>
                  <div className="text-xs text-fg-tertiary">{formatSpeed(downloadSpeed)}</div>
                </div>
              )}

              {status === 'downloaded' && (
                <div className="space-y-3">
                  <div className="flex items-start gap-3 p-4 rounded-xl" style={bannerStyle('ok')}>
                    <CheckCircle size={18} className="mt-0.5 shrink-0" />
                    <div>
                      <p className="text-sm font-medium">更新 v{latestVersion} 下载完成</p>
                      <p className="text-xs text-fg-secondary mt-1">点击下方按钮立即安装并重启应用</p>
                    </div>
                  </div>
                  <button onClick={handleInstall} className="btn btn-primary">
                    <RefreshCw size={16} />
                    安装并重启
                  </button>
                </div>
              )}

              {status === 'error' && (
                <div className="space-y-3">
                  <div className="flex items-start gap-3 p-4 rounded-xl" style={bannerStyle('danger')}>
                    <XCircle size={18} className="mt-0.5 shrink-0" />
                    <div>
                      <p className="text-sm font-medium">更新检查失败</p>
                      <p className="text-xs text-fg-secondary mt-1">{errorMessage}</p>
                    </div>
                  </div>
                  <button onClick={handleCheck} disabled={isBusy} className="btn btn-primary">
                    <RefreshCw size={16} />
                    重试
                  </button>
                </div>
              )}
            </div>
          </div>

          {/* 功能特性 */}
          <div className="card p-6">
            <div className="flex items-center gap-3 mb-5">
              <div className="w-9 h-9 rounded-lg flex items-center justify-center"
                style={{ background: 'rgb(var(--info) / 0.12)', color: 'rgb(var(--info))' }}>
                <Shield size={17} />
              </div>
              <h2 className="text-[15px] font-semibold text-fg-primary">功能特性</h2>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {FEATURES.map((f) => (
                <div key={f.title} className="card-inset p-4">
                  <h3 className="text-sm font-medium text-fg-primary mb-1">{f.title}</h3>
                  <p className="text-xs text-fg-secondary leading-relaxed">{f.desc}</p>
                </div>
              ))}
            </div>
          </div>

          {/* 联系我们 */}
          <div className="card p-6">
            <div className="flex items-center gap-3 mb-5">
              <div className="w-9 h-9 rounded-lg flex items-center justify-center"
                style={{ background: 'rgb(var(--ok) / 0.12)', color: 'rgb(var(--ok))' }}>
                <Mail size={17} />
              </div>
              <h2 className="text-[15px] font-semibold text-fg-primary">联系我们</h2>
            </div>

            <div className="space-y-3">
              {[
                // 下方三项为占位示例，部署到你自己的项目时请替换为真实仓库 / 官网 / 联系方式。
                { Icon: Github, title: '代码仓库', desc: 'github.com/your-org/aldux-proxy', href: 'https://github.com/your-org/aldux-proxy' },
                { Icon: Globe, title: '官方网站', desc: 'www.aldux-proxy.com', href: 'https://aldux-proxy.com' },
                { Icon: Mail, title: '技术支持', desc: 'support@aldux-proxy.com', href: 'mailto:support@aldux-proxy.com' },
              ].map(({ Icon, title, desc, href }) => (
                <a
                  key={title}
                  href={href}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="flex items-center gap-3 p-3.5 card-inset transition-colors hover:bg-hover group"
                >
                  <Icon size={18} className="text-fg-tertiary group-hover:text-fg-primary transition-colors shrink-0" />
                  <div className="min-w-0">
                    <p className="text-sm font-medium text-fg-primary">{title}</p>
                    <p className="text-xs text-fg-secondary truncate">{desc}</p>
                  </div>
                </a>
              ))}
            </div>
          </div>

          <div className="text-center text-xs text-fg-tertiary pb-2">
            <p>© 2024 Aldux Proxy. All rights reserved.</p>
            <p className="mt-1">本软件仅供学习交流使用，请遵守相关法律法规</p>
          </div>
        </div>
      </div>
    </div>
  );
}
