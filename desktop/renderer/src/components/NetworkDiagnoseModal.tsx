import { useEffect, useMemo, useState } from 'react';
import {
  X, RefreshCw, Copy, Check, AlertTriangle, CheckCircle2,
  Info, AlertOctagon, Wifi, Activity, Wrench, Sparkles,
} from 'lucide-react';

interface NetworkDiagnoseItem {
  id: string;
  name: string;
  status: 'success' | 'warning' | 'error' | 'info';
  value?: string;
  message?: string;
  durationMs?: number;
}
interface NetworkDiagnoseRequest {
  nodes?: Array<{ id?: string; name?: string; address: string; port?: number }>;
  managerApiUrl?: string;
  nodeApiUrl?: string;
  testDomains?: string[];
}
interface NetworkDiagnoseResult {
  items: NetworkDiagnoseItem[];
  checkedAt: string;
}
interface FixNetworkIssueResult {
  fixed: string[];
  notes: string[];
  result: NetworkDiagnoseResult;
}

export interface NetworkDiagnoseModalProps {
  open: boolean;
  onClose: () => void;
  request?: NetworkDiagnoseRequest;
}

const STATUS_META: Record<NetworkDiagnoseItem['status'], {
  label: string; Icon: any; dotClass: string; textClass: string; badgeClass: string;
}> = {
  success: {
    label: '正常',
    Icon: CheckCircle2,
    dotClass: 'bg-emerald-500',
    textClass: 'text-emerald-400',
    badgeClass: 'bg-emerald-500/10 border-emerald-500/30 text-emerald-400',
  },
  warning: {
    label: '警告',
    Icon: AlertTriangle,
    dotClass: 'bg-amber-500',
    textClass: 'text-amber-400',
    badgeClass: 'bg-amber-500/10 border-amber-500/30 text-amber-400',
  },
  error: {
    label: '失败',
    Icon: AlertOctagon,
    dotClass: 'bg-rose-500',
    textClass: 'text-rose-400',
    badgeClass: 'bg-rose-500/10 border-rose-500/30 text-rose-400',
  },
  info: {
    label: '提示',
    Icon: Info,
    dotClass: 'bg-sky-500',
    textClass: 'text-sky-400',
    badgeClass: 'bg-sky-500/10 border-sky-500/30 text-sky-400',
  },
};

// These item ids are backed by ipcMain "fix-network-issue" handler and can
// be reset back to a clean Windows default via registry + WinINet flush.
const FIXABLE_IDS = new Set(['registry', 'system-proxy']);

function isFixable(item: NetworkDiagnoseItem): boolean {
  if (!FIXABLE_IDS.has(item.id)) return false;
  return item.status === 'warning' || item.status === 'error';
}

export default function NetworkDiagnoseModal({ open, onClose, request }: NetworkDiagnoseModalProps) {
  const [result, setResult] = useState<NetworkDiagnoseResult | null>(null);
  const [running, setRunning] = useState(false);
  const [fixing, setFixing] = useState<Set<string>>(new Set());
  const [fixNotes, setFixNotes] = useState<string[]>([]);
  const [copied, setCopied] = useState(false);

  const summary = useMemo(() => {
    if (!result) return { success: 0, warning: 0, error: 0, info: 0 };
    const s = { success: 0, warning: 0, error: 0, info: 0 };
    result.items.forEach((it) => { s[it.status] += 1; });
    return s;
  }, [result]);

  const hasWarningsOrErrors = summary.warning > 0 || summary.error > 0;
  const anyBusy = running || fixing.size > 0;

  const runCheck = async () => {
    if (!window.electronAPI?.runNetworkDiagnose) return;
    setRunning(true);
    setResult(null);
    setFixNotes([]);
    try {
      const r = await window.electronAPI.runNetworkDiagnose(request || {});
      setResult(r);
    } catch (e: any) {
      setResult({
        checkedAt: new Date().toISOString(),
        items: [{
          id: 'fatal',
          name: '执行诊断失败',
          status: 'error',
          message: e?.message || String(e),
        }],
      });
    } finally {
      setRunning(false);
    }
  };

  const doFix = async (targetId: string) => {
    if (!window.electronAPI?.fixNetworkIssue) {
      // Preload didn't expose fixNetworkIssue — show a clear message
      setFixNotes([`修复功能不可用：preload 未暴露 fixNetworkIssue，请重新编译主进程 (npx tsc -p tsconfig.main.json) 后重启应用`]);
      return;
    }
    setFixing((prev) => new Set(prev).add(targetId));
    setFixNotes([]);
    try {
      // 30s timeout: resetWindowsProxyToDefault + full re-diagnose can take a while
      // but should never hang forever.
      const fixPromise = window.electronAPI.fixNetworkIssue(targetId, request || {});
      const timeoutPromise = new Promise<never>((_, reject) =>
        setTimeout(() => reject(new Error('修复超时（30 秒未完成）')), 30000),
      );
      const r: FixNetworkIssueResult = await Promise.race([fixPromise, timeoutPromise]) as FixNetworkIssueResult;
      // Merge the refreshed items returned by IPC into the current result,
      // so the UI immediately reflects post-fix statuses.
      setResult((prev) => {
        if (!prev) return r.result;
        const byId = new Map(prev.items.map((it) => [it.id, it]));
        for (const it of r.result.items) byId.set(it.id, it);
        return { checkedAt: r.result.checkedAt, items: Array.from(byId.values()) };
      });
      setFixNotes((prev) => {
        const next = [...prev];
        if (r.fixed && r.fixed.length > 0) next.push(`已修复项目: ${r.fixed.join(', ')}`);
        if (r.notes && r.notes.length > 0) next.push(...r.notes);
        return next;
      });
    } catch (e: any) {
      setFixNotes((prev) => [...prev, `修复失败: ${e?.message || String(e)}`]);
    } finally {
      setFixing((prev) => {
        const next = new Set(prev);
        next.delete(targetId);
        return next;
      });
    }
  };

  useEffect(() => {
    if (open) {
      runCheck();
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, request?.managerApiUrl, request?.nodeApiUrl, JSON.stringify(request?.nodes || [])]);

  if (!open) return null;

  const handleCopy = async () => {
    if (!result) return;
    const lines: string[] = [];
    lines.push(`网络诊断报告 - ${new Date(result.checkedAt).toLocaleString()}`);
    lines.push('='.repeat(50));
    lines.push(`汇总: 正常=${summary.success} 警告=${summary.warning} 失败=${summary.error} 提示=${summary.info}`);
    lines.push('');
    result.items.forEach((it) => {
      const meta = STATUS_META[it.status];
      lines.push(`[${meta.label}] ${it.name}`);
      if (it.value) lines.push(`  值: ${it.value}`);
      if (it.message) lines.push(`  说明: ${it.message}`);
      if (it.durationMs != null) lines.push(`  耗时: ${it.durationMs}ms`);
      lines.push('');
    });
    if (fixNotes.length > 0) {
      lines.push('修复记录:');
      fixNotes.forEach((n) => lines.push(`  - ${n}`));
    }
    try {
      await navigator.clipboard.writeText(lines.join('\n'));
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch {}
  };

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/70 backdrop-blur-sm">
      <div className="w-full max-w-3xl max-h-[85vh] flex flex-col rounded-2xl border border-white/10 bg-[#16162a] shadow-2xl">
        {/* Header */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-white/10">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-xl bg-gradient-to-br from-indigo-500/30 to-cyan-500/30 flex items-center justify-center border border-indigo-500/20">
              <Activity size={20} className="text-indigo-300" />
            </div>
            <div>
              <h2 className="text-lg font-semibold text-white">网络诊断</h2>
              <p className="text-xs text-gray-400">
                {result ? `检测于 ${new Date(result.checkedAt).toLocaleString()}` : '准备开始检测...'}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => doFix('*')}
              disabled={anyBusy || !result || !hasWarningsOrErrors}
              className="flex items-center gap-2 px-3 py-2 rounded-lg bg-amber-500/20 hover:bg-amber-500/30 border border-amber-500/30 text-amber-200 text-sm transition disabled:opacity-50 disabled:cursor-not-allowed"
              title="一键修复可自动恢复的项目（系统代理/注册表残留恢复到默认值）"
            >
              <Sparkles size={16} className={fixing.has('*') ? 'animate-spin' : ''} />
              {fixing.has('*') ? '修复中...' : '一键修复'}
            </button>
            <button
              onClick={runCheck}
              disabled={running}
              className="flex items-center gap-2 px-3 py-2 rounded-lg bg-indigo-500/20 hover:bg-indigo-500/30 border border-indigo-500/30 text-indigo-200 text-sm transition disabled:opacity-50 disabled:cursor-not-allowed"
            >
              <RefreshCw size={16} className={running ? 'animate-spin' : ''} />
              重新检查
            </button>
            <button
              onClick={handleCopy}
              disabled={!result || running}
              className="flex items-center gap-2 px-3 py-2 rounded-lg bg-white/5 hover:bg-white/10 border border-white/10 text-gray-200 text-sm transition disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {copied ? <Check size={16} className="text-emerald-400" /> : <Copy size={16} />}
              {copied ? '已复制' : '复制报告'}
            </button>
            <button
              onClick={onClose}
              className="w-9 h-9 rounded-lg bg-white/5 hover:bg-white/10 border border-white/10 text-gray-300 flex items-center justify-center transition"
            >
              <X size={18} />
            </button>
          </div>
        </div>

        {/* Fix notes banner */}
        {fixNotes.length > 0 && (
          <div className="px-6 py-3 border-b border-white/5 bg-emerald-500/5">
            <ul className="space-y-1">
              {fixNotes.map((n, i) => (
                <li key={i} className="text-xs text-emerald-300/90 flex items-start gap-2">
                  <CheckCircle2 size={14} className="mt-0.5 shrink-0 text-emerald-400" />
                  <span>{n}</span>
                </li>
              ))}
            </ul>
          </div>
        )}

        {/* Summary */}
        {result && (
          <div className="grid grid-cols-4 gap-3 px-6 py-4 border-b border-white/5">
            {(['success', 'warning', 'error', 'info'] as NetworkDiagnoseItem['status'][]).map((k) => {
              const meta = STATUS_META[k];
              const Icon = meta.Icon;
              return (
                <div key={k} className={`rounded-xl border px-3 py-2 flex items-center gap-2 ${meta.badgeClass}`}>
                  <Icon size={16} />
                  <div className="flex-1 min-w-0">
                    <div className="text-[11px] opacity-80">{meta.label}</div>
                    <div className="text-base font-semibold">{summary[k]}</div>
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {/* List */}
        <div className="flex-1 overflow-auto px-6 py-4 space-y-2">
          {running && !result && (
            <div className="flex flex-col items-center justify-center py-20 text-gray-400">
              <Wifi size={32} className="mb-3 animate-pulse text-indigo-400" />
              <p className="text-sm">正在逐项检测，可能需要 5-20 秒...</p>
            </div>
          )}

          {!running && !result && null}

          {result && result.items.map((item) => {
            const meta = STATUS_META[item.status];
            const Icon = meta.Icon;
            const fixable = isFixable(item);
            const itemFixing = fixing.has(item.id);
            return (
              <div
                key={item.id}
                className="rounded-xl border border-white/5 bg-white/[0.02] hover:bg-white/[0.04] transition px-4 py-3"
              >
                <div className="flex items-start gap-3">
                  <div className={`mt-0.5 w-5 h-5 rounded-full ${meta.dotClass} flex items-center justify-center shrink-0`}>
                    <Icon size={12} className="text-white" />
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center justify-between gap-2 flex-wrap">
                      <div className={`text-sm font-medium ${meta.textClass}`}>{item.name}</div>
                      <div className="flex items-center gap-3">
                        <div className="text-[11px] text-gray-500">
                          {item.durationMs != null ? `${item.durationMs}ms` : null}
                        </div>
                        {fixable && (
                          <button
                            onClick={(e) => { e.stopPropagation(); doFix(item.id); }}
                            disabled={itemFixing}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] bg-amber-500/10 hover:bg-amber-500/20 border border-amber-500/30 text-amber-300 transition disabled:opacity-50 disabled:cursor-not-allowed"
                            title={`修复此项目（恢复默认值）`}
                          >
                            <Wrench size={12} className={itemFixing ? 'animate-spin' : ''} />
                            {itemFixing ? '修复中' : '修复'}
                          </button>
                        )}
                      </div>
                    </div>
                    {item.value && (
                      <div className="mt-1 text-xs text-gray-400 font-mono break-all">{item.value}</div>
                    )}
                    {item.message && (
                      <div className="mt-1 text-xs text-gray-300 leading-relaxed">{item.message}</div>
                    )}
                  </div>
                </div>
              </div>
            );
          })}
        </div>

        {/* Footer */}
        <div className="px-6 py-3 border-t border-white/10 flex items-center justify-between">
          <p className="text-xs text-gray-500">
            提示：发现系统代理残留/注册表异常时，可使用「一键修复」或单项「修复」恢复到默认状态；修复后可点击「重新检查」再次验证。
          </p>
          <div className="flex gap-2">
            <button
              onClick={onClose}
              className="px-4 py-2 rounded-lg bg-white/5 hover:bg-white/10 border border-white/10 text-gray-200 text-sm transition"
            >
              关闭
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
