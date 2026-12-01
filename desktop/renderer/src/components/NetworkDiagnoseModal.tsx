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
  /** 由主进程返回：该项是否支持自动修复（跨平台） */
  fixable?: boolean;
}
interface NetworkDiagnoseRequest {
  nodes?: Array<{ id?: string; name?: string; address: string; port?: number }>;
  managerApiUrl?: string;
  nodeApiUrl?: string;
  testDomains?: string[];
  /** 本地代理监听端口，用于检测"系统代理指向已失效的本地端口" */
  localProxyPort?: number;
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
  label: string; Icon: any; color: string;
}> = {
  success: { label: '正常', Icon: CheckCircle2, color: 'var(--ok)' },
  warning: { label: '警告', Icon: AlertTriangle, color: 'var(--warn)' },
  error: { label: '失败', Icon: AlertOctagon, color: 'var(--danger)' },
  info: { label: '提示', Icon: Info, color: 'var(--info)' },
};

/** 兜底：主进程未返回 fixable 时，仍按 id 判断 */
const FALLBACK_FIXABLE_IDS = new Set(['registry', 'system-proxy', 'local-proxy-port', 'winhttp']);

function isFixable(item: NetworkDiagnoseItem): boolean {
  const supported = typeof item.fixable === 'boolean' ? item.fixable : FALLBACK_FIXABLE_IDS.has(item.id);
  if (!supported) return false;
  return item.status === 'warning' || item.status === 'error';
}

export default function NetworkDiagnoseModal({ open, onClose, request }: NetworkDiagnoseModalProps) {
  const [result, setResult] = useState<NetworkDiagnoseResult | null>(null);
  const [running, setRunning] = useState(false);
  const [fixing, setFixing] = useState<Set<string>>(new Set());
  const [fixNotes, setFixNotes] = useState<string[]>([]);
  const [fixOk, setFixOk] = useState(true);
  const [copied, setCopied] = useState(false);

  const summary = useMemo(() => {
    if (!result) return { success: 0, warning: 0, error: 0, info: 0 };
    const s = { success: 0, warning: 0, error: 0, info: 0 };
    result.items.forEach((it) => { s[it.status] += 1; });
    return s;
  }, [result]);

  const hasWarningsOrErrors = summary.warning > 0 || summary.error > 0;
  // 可自动修复的项（单项「修复」按钮只看这个）。
  const fixableCount = useMemo(
    () => (result ? result.items.filter(isFixable).length : 0),
    [result]
  );
  const hasFixableIssues = fixableCount > 0;
  const problemCount = summary.warning + summary.error;
  const anyBusy = running || fixing.size > 0;

  const runCheck = async () => {
    if (!window.electronAPI?.runNetworkDiagnose) {
      // 主进程未注册 IPC（常见于陈旧 dist / 未重新编译）时给出明确错误，
      // 而不是静默返回导致「诊断按钮无反应、一键修复永远禁用」。
      setResult({
        checkedAt: new Date().toISOString(),
        items: [{
          id: 'fatal',
          name: '执行诊断失败',
          status: 'error',
          message: '主进程未注册 run-network-diagnose，请重新编译/更新主进程后重启应用',
        }],
      });
      return;
    }
    setRunning(true);
    setResult(null);
    setFixNotes([]);
    setFixOk(true);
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
      setFixOk(false);
    } finally {
      setRunning(false);
    }
  };

  const doFix = async (targetId: string) => {
    if (!window.electronAPI?.fixNetworkIssue) {
      setFixOk(false);
      setFixNotes(['修复功能不可用：主进程未暴露 fixNetworkIssue，请重新编译主进程后重启应用']);
      return;
    }
    setFixing((prev) => new Set(prev).add(targetId));
    setFixNotes([]);
    try {
      const fixPromise = window.electronAPI.fixNetworkIssue(targetId, request || {});
      const timeoutPromise = new Promise<never>((_, reject) =>
        setTimeout(() => reject(new Error('修复超时（30 秒未完成）')), 30000),
      );
      const r: FixNetworkIssueResult = await Promise.race([fixPromise, timeoutPromise]) as FixNetworkIssueResult;
      setResult((prev) => {
        if (!prev) return r.result;
        const byId = new Map(prev.items.map((it) => [it.id, it]));
        for (const it of r.result.items) byId.set(it.id, it);
        return { checkedAt: r.result.checkedAt, items: Array.from(byId.values()) };
      });
      const fixedItems = Array.isArray(r.fixed) ? r.fixed : [];
      setFixOk(fixedItems.length > 0);
      setFixNotes((prev) => {
        const next = [...prev];
        if (fixedItems.length > 0) next.push(`已修复项目: ${fixedItems.join(', ')}`);
        if (r.notes && r.notes.length > 0) next.push(...r.notes);
        if (targetId === '*' && !hasFixableIssues && problemCount > 0) {
          next.push(`当前 ${problemCount} 个异常项不支持自动修复，请按各项说明人工排查`);
        }
        if (next.length === 0) next.push('未检测到需要修改的系统代理配置，已重新检测');
        return next;
      });
    } catch (e: any) {
      setFixOk(false);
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
    if (open) runCheck();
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
    } catch { /* noop */ }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 overlay-in"
      style={{ background: 'rgb(var(--shadow) / 0.55)' }}
    >
      <div className="modal-in w-full max-w-3xl max-h-[85vh] flex flex-col card-raised overflow-hidden">
        {/* Header */}
        <div className="flex items-center justify-between px-6 py-4 border-b border-line-subtle">
          <div className="flex items-center gap-3">
            <div
              className="w-10 h-10 rounded-xl flex items-center justify-center"
              style={{ background: 'rgb(var(--brand) / 0.12)', color: 'rgb(var(--brand))' }}
            >
              <Activity size={19} />
            </div>
            <div>
              <h2 className="text-base font-semibold text-fg-primary">网络诊断</h2>
              <p className="text-xs text-fg-tertiary">
                {result ? `检测于 ${new Date(result.checkedAt).toLocaleString()}` : '准备开始检测...'}
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <button
              onClick={() => doFix('*')}
              disabled={anyBusy || !result || !hasWarningsOrErrors}
              className="btn !px-3 !py-2 text-xs"
              style={{
                background: 'rgb(var(--warn) / 0.14)',
                border: '1px solid rgb(var(--warn) / 0.35)',
                color: 'rgb(var(--warn))',
              }}
              title={
                hasFixableIssues
                  ? `一键修复 ${fixableCount} 个可自动恢复的项目（系统代理残留等）`
                  : hasWarningsOrErrors
                  ? `检测到 ${problemCount} 个异常项；将尝试恢复系统代理并重新检测`
                  : '当前没有需要修复的项目'
              }
            >
              <Sparkles size={15} className={fixing.has('*') ? 'animate-spin' : ''} />
              {fixing.has('*') ? '修复中...' : '一键修复'}
            </button>
            <button onClick={runCheck} disabled={running} className="btn btn-soft !px-3 !py-2 text-xs">
              <RefreshCw size={15} className={running ? 'animate-spin' : ''} />
              重新检查
            </button>
            <button onClick={handleCopy} disabled={!result || running} className="btn btn-ghost !px-3 !py-2 text-xs">
              {copied ? <Check size={15} style={{ color: 'rgb(var(--ok))' }} /> : <Copy size={15} />}
              {copied ? '已复制' : '复制报告'}
            </button>
            <button onClick={onClose} className="icon-btn" title="关闭">
              <X size={17} />
            </button>
          </div>
        </div>

        {/* Fix notes */}
        {fixNotes.length > 0 && (
          <div
            className="px-6 py-3 border-b border-line-subtle"
            style={{ background: fixOk ? 'rgb(var(--ok) / 0.06)' : 'rgb(var(--warn) / 0.08)' }}
          >
            <ul className="space-y-1">
              {fixNotes.map((n, i) => (
                <li
                  key={i}
                  className="text-xs flex items-start gap-2"
                  style={{ color: fixOk ? 'rgb(var(--ok))' : 'rgb(var(--warn))' }}
                >
                  {fixOk ? <CheckCircle2 size={13} className="mt-0.5 shrink-0" /> : <AlertTriangle size={13} className="mt-0.5 shrink-0" />}
                  <span>{n}</span>
                </li>
              ))}
            </ul>
          </div>
        )}

        {/* Summary */}
        {result && (
          <div className="grid grid-cols-4 gap-3 px-6 py-4 border-b border-line-subtle">
            {(['success', 'warning', 'error', 'info'] as NetworkDiagnoseItem['status'][]).map((k) => {
              const meta = STATUS_META[k];
              const Icon = meta.Icon;
              return (
                <div
                  key={k}
                  className="rounded-xl px-3 py-2 flex items-center gap-2"
                  style={{
                    background: `rgb(${meta.color} / 0.1)`,
                    border: `1px solid rgb(${meta.color} / 0.3)`,
                    color: `rgb(${meta.color})`,
                  }}
                >
                  <Icon size={15} />
                  <div className="flex-1 min-w-0">
                    <div className="text-[11px] opacity-80">{meta.label}</div>
                    <div className="text-sm font-medium">{summary[k]}</div>
                  </div>
                </div>
              );
            })}
          </div>
        )}

        {/* List */}
        <div className="flex-1 overflow-auto px-6 py-4 space-y-2">
          {running && !result && (
            <div className="flex flex-col items-center justify-center py-20 text-fg-tertiary">
              <Wifi size={30} className="mb-3 animate-pulse" style={{ color: 'rgb(var(--brand))' }} />
              <p className="text-sm">正在逐项检测，可能需要 5-20 秒...</p>
            </div>
          )}

          {result && result.items.map((item) => {
            const meta = STATUS_META[item.status];
            const Icon = meta.Icon;
            const fixable = isFixable(item);
            const itemFixing = fixing.has(item.id);
            return (
              <div key={item.id} className="rounded-xl border border-line-subtle p-4 transition-colors">
                <div className="flex items-start gap-3">
                  <div
                    className="mt-0.5 w-5 h-5 rounded-full flex items-center justify-center shrink-0"
                    style={{ background: `rgb(${meta.color})` }}
                  >
                    <Icon size={12} color="#fff" />
                  </div>
                  <div className="flex-1 min-w-0">
                    <div className="flex items-center justify-between gap-2 flex-wrap">
                      <div className="text-sm font-medium" style={{ color: `rgb(${meta.color})` }}>{item.name}</div>
                      <div className="flex items-center gap-3">
                        <div className="text-[11px] text-fg-tertiary">
                          {item.durationMs != null ? `${item.durationMs}ms` : null}
                        </div>
                        {fixable && (
                          <button
                            onClick={(e) => { e.stopPropagation(); doFix(item.id); }}
                            disabled={itemFixing}
                            className="inline-flex items-center gap-1 px-2 py-1 rounded-md text-[11px] transition"
                            style={{
                              background: 'rgb(var(--warn) / 0.12)',
                              border: '1px solid rgb(var(--warn) / 0.3)',
                              color: 'rgb(var(--warn))',
                            }}
                            title="修复此项目（恢复默认值）"
                          >
                            <Wrench size={12} className={itemFixing ? 'animate-spin' : ''} />
                            {itemFixing ? '修复中' : '修复'}
                          </button>
                        )}
                      </div>
                    </div>
                    {item.value && (
                      <div className="mt-1 text-xs text-fg-secondary font-mono break-all">{item.value}</div>
                    )}
                    {item.message && (
                      <div className="mt-1 text-xs text-fg-secondary leading-relaxed">{item.message}</div>
                    )}
                  </div>
                </div>
              </div>
            );
          })}
        </div>

        {/* Footer */}
        <div className="px-6 py-3 border-t border-line-subtle flex items-center justify-between gap-4">
          <p className="text-xs text-fg-tertiary">
            {hasFixableIssues
              ? `提示：检测到 ${fixableCount} 个可自动修复的问题（系统代理残留等），点击「一键修复」或单项「修复」即可恢复；修复后会自动重新检测。`
              : hasWarningsOrErrors
              ? `提示：检测到 ${problemCount} 个异常项，均不支持自动修复（多为网络质量或远端服务状态）。点击「一键修复」会重新检测，具体请按各项说明排查。`
              : '提示：各项检测均正常，无需修复。'}
          </p>
          <button onClick={onClose} className="btn btn-ghost !px-4 !py-2 text-sm shrink-0">
            关闭
          </button>
        </div>
      </div>
    </div>
  );
}
