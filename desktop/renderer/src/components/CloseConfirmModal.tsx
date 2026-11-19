import { AlertTriangle, LogOut, Minimize2, X } from 'lucide-react';

export type CloseConfirmChoice = 'quit' | 'minimize' | 'cancel';

export interface CloseConfirmModalProps {
  open: boolean;
  /** 当前已连接的节点名（可能为空字符串） */
  serverName: string;
  /** 是否显示"保持连接并最小化"按钮（closeToTray 开启时为 true） */
  canMinimize: boolean;
  onChoice: (choice: CloseConfirmChoice) => void;
}

/**
 * 关闭窗口时的连接确认弹窗（替代原生 dialog.showMessageBox）。
 * 样式与 NetworkDiagnoseModal / 应用整体 UI 统一，支持亮/暗主题。
 *
 * 按钮视觉权重：
 *   - 取消（btn-primary，安全默认）
 *   - 保持连接并最小化（btn-soft）
 *   - 断开并退出（btn-danger，明确破坏性）
 */
export default function CloseConfirmModal({ open, serverName, canMinimize, onChoice }: CloseConfirmModalProps) {
  if (!open) return null;

  const nodeLabel = serverName ? `「${serverName}」` : '节点';

  return (
    <div
      className="fixed inset-0 z-[60] flex items-center justify-center p-4 overlay-in"
      style={{ background: 'rgb(var(--shadow) / 0.55)' }}
      onClick={() => onChoice('cancel')}
    >
      <div
        className="modal-in w-full max-w-md card-raised overflow-hidden"
        onClick={(e) => e.stopPropagation()}
        role="alertdialog"
        aria-modal="true"
        aria-labelledby="close-confirm-title"
      >
        {/* Header */}
        <div className="px-6 pt-6 pb-4 flex items-start gap-4">
          <div
            className="w-12 h-12 rounded-xl flex items-center justify-center shrink-0"
            style={{ background: 'rgb(var(--warn) / 0.14)', color: 'rgb(var(--warn))' }}
          >
            <AlertTriangle size={24} />
          </div>
          <div className="flex-1 min-w-0">
            <h2 id="close-confirm-title" className="text-lg font-semibold text-fg-primary">
              代理仍在连接中
            </h2>
            <p className="mt-1 text-sm text-fg-secondary leading-relaxed">
              当前已连接到 {nodeLabel}。请选择关闭方式：
            </p>
          </div>
          <button
            onClick={() => onChoice('cancel')}
            className="icon-btn -mr-2 -mt-1 shrink-0"
            title="取消"
            aria-label="关闭"
          >
            <X size={17} />
          </button>
        </div>

        {/* 操作说明列表 */}
        <div className="px-6 pb-4 space-y-2">
          <div
            className="flex items-start gap-3 rounded-lg px-3 py-2.5"
            style={{ background: 'rgb(var(--bg-inset))' }}
          >
            <LogOut size={15} className="mt-0.5 shrink-0" style={{ color: 'rgb(var(--danger))' }} />
            <div className="text-xs leading-relaxed text-fg-secondary">
              <span className="font-medium text-fg-primary">断开并退出</span>
              <span className="mx-1.5 text-fg-tertiary">——</span>
              先关闭代理连接与系统代理，然后退出程序
            </div>
          </div>
          {canMinimize && (
            <div
              className="flex items-start gap-3 rounded-lg px-3 py-2.5"
              style={{ background: 'rgb(var(--bg-inset))' }}
            >
              <Minimize2 size={15} className="mt-0.5 shrink-0" style={{ color: 'rgb(var(--brand))' }} />
              <div className="text-xs leading-relaxed text-fg-secondary">
                <span className="font-medium text-fg-primary">保持连接并最小化</span>
                <span className="mx-1.5 text-fg-tertiary">——</span>
                程序缩到托盘继续运行，代理保持连接
              </div>
            </div>
          )}
          <div
            className="flex items-start gap-3 rounded-lg px-3 py-2.5"
            style={{ background: 'rgb(var(--bg-inset))' }}
          >
            <X size={15} className="mt-0.5 shrink-0" style={{ color: 'rgb(var(--fg-tertiary))' }} />
            <div className="text-xs leading-relaxed text-fg-secondary">
              <span className="font-medium text-fg-primary">取消</span>
              <span className="mx-1.5 text-fg-tertiary">——</span>
              返回界面
            </div>
          </div>
        </div>

        {/* Footer buttons */}
        <div
          className="px-6 py-4 flex items-center justify-end gap-2 border-t"
          style={{ borderColor: 'rgb(var(--border-subtle))' }}
        >
          <button
            onClick={() => onChoice('quit')}
            className="btn btn-danger !px-4 !py-2 text-sm"
            autoFocus={false}
          >
            <LogOut size={15} />
            断开并退出
          </button>
          {canMinimize && (
            <button
              onClick={() => onChoice('minimize')}
              className="btn btn-soft !px-4 !py-2 text-sm"
            >
              <Minimize2 size={15} />
              保持连接并最小化
            </button>
          )}
          <button
            onClick={() => onChoice('cancel')}
            className="btn btn-primary !px-5 !py-2 text-sm"
            autoFocus
          >
            取消
          </button>
        </div>
      </div>
    </div>
  );
}
