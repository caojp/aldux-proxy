import type { ReactNode } from 'react';

import { cn } from '@/lib/utils';

export type PillTone = 'success' | 'danger' | 'warning' | 'info' | 'neutral';

/**
 * 状态胶囊标签。
 *
 * 此前同一段 `inline-flex px-2.5 py-1 text-xs font-medium rounded-full` + 配色
 * 在 Users / AuditLogs / Nodes / Sessions 等页面被粘贴了 6 次。
 */
const tones: Record<PillTone, string> = {
  success: 'bg-emerald-500/10 text-emerald-400',
  danger: 'bg-red-500/10 text-red-400',
  warning: 'bg-amber-500/10 text-amber-400',
  info: 'bg-primary-500/10 text-primary-400',
  neutral: 'bg-dark-700 text-dark-300',
};

interface StatusPillProps {
  tone: PillTone;
  children: ReactNode;
  className?: string;
}

export function StatusPill({ tone, children, className }: StatusPillProps) {
  return (
    <span
      className={cn(
        'inline-flex px-2.5 py-1 text-xs font-medium rounded-full',
        tones[tone],
        className,
      )}
    >
      {children}
    </span>
  );
}

/** 启用 / 禁用 状态胶囊（Users 等页面的高频用法）。 */
export function EnabledPill({ enabled }: { enabled: boolean }) {
  return <StatusPill tone={enabled ? 'success' : 'danger'}>{enabled ? '启用' : '禁用'}</StatusPill>;
}

/** 成功 / 失败 状态胶囊（审计日志等）。 */
export function ResultPill({ ok }: { ok: boolean }) {
  return <StatusPill tone={ok ? 'success' : 'danger'}>{ok ? '成功' : '失败'}</StatusPill>;
}

/** 在线 / 离线 状态胶囊（节点列表）。 */
export function OnlinePill({ online }: { online: boolean }) {
  return <StatusPill tone={online ? 'success' : 'neutral'}>{online ? '在线' : '离线'}</StatusPill>;
}
