import type { ReactNode } from 'react';

import { cn } from '@/lib/utils';

/**
 * 分页控件。此前 3 个列表页各自手写了"上一页 / 第 N 页 / 下一页"的按钮与边界判断。
 */
interface PaginationProps {
  page: number;
  totalPages: number;
  total: number;
  /** 单位名，用于"共 N 个 xxx"文案，如 '用户'、'节点' */
  unit?: string;
  onPageChange: (page: number) => void;
  className?: string;
}

export function Pagination({
  page,
  totalPages,
  total,
  unit,
  onPageChange,
  className,
}: PaginationProps) {
  if (total <= 0) return null;

  return (
    <div className={cn('flex items-center justify-between', className)}>
      <p className="text-dark-400 text-sm">
        共 {total}
        {unit ? ` 个${unit}` : ' 条'}
      </p>
      <div className="flex items-center gap-2">
        <PageButton disabled={page <= 1} onClick={() => onPageChange(page - 1)}>
          上一页
        </PageButton>
        <span className="text-dark-400 text-sm">
          第 {page} / {totalPages} 页
        </span>
        <PageButton disabled={page >= totalPages} onClick={() => onPageChange(page + 1)}>
          下一页
        </PageButton>
      </div>
    </div>
  );
}

function PageButton({
  children,
  disabled,
  onClick,
}: {
  children: ReactNode;
  disabled: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      disabled={disabled}
      onClick={onClick}
      className="px-3 py-1.5 text-sm rounded-lg bg-dark-700 hover:bg-dark-600 text-white transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
    >
      {children}
    </button>
  );
}
