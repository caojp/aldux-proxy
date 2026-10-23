import type { ReactNode } from 'react';

import { cn } from '@/lib/utils';

export interface Column<T> {
  /** 表头文案 */
  header: string;
  /** 单元格渲染。未提供 render 时按 key 取原始值 */
  render: (row: T) => ReactNode;
  /** 对齐方式，默认左对齐 */
  align?: 'left' | 'right' | 'center';
  /** 列宽类名，如 'w-40' */
  className?: string;
}

interface DataTableProps<T> {
  columns: Column<T>[];
  rows: T[];
  rowKey: (row: T) => string | number;
  loading?: boolean;
  /** 加载完成的空态文案 */
  emptyText?: string;
  loadingText?: string;
  onRowClick?: (row: T) => void;
  className?: string;
}

/**
 * 通用数据表格。
 *
 * 此前每个列表页都重复一遍 `<div className="bg-dark-800 rounded-xl border ...">
 * <table><thead>...<tbody>{loading ? 加载中 : rows.length===0 ? 暂无数据 : rows.map(...)}`
 * 的骨架与 colSpan 计算。现在只需声明 columns 与 rows。
 */
export function DataTable<T>({
  columns,
  rows,
  rowKey,
  loading = false,
  emptyText = '暂无数据',
  loadingText = '加载中...',
  onRowClick,
  className,
}: DataTableProps<T>) {
  const alignClass = (align: Column<T>['align']) =>
    align === 'right' ? 'text-right' : align === 'center' ? 'text-center' : 'text-left';

  return (
    <div className={cn('bg-dark-800 rounded-xl border border-dark-700 overflow-hidden', className)}>
      <div className="overflow-x-auto">
        <table className="w-full">
          <thead>
            <tr className="border-b border-dark-700">
              {columns.map((col, i) => (
                <th
                  key={i}
                  className={cn(
                    'px-6 py-4 text-sm font-medium text-dark-400',
                    alignClass(col.align),
                    col.className,
                  )}
                >
                  {col.header}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {loading ? (
              <tr>
                <td colSpan={columns.length} className="px-6 py-12 text-center text-dark-400">
                  {loadingText}
                </td>
              </tr>
            ) : rows.length === 0 ? (
              <tr>
                <td colSpan={columns.length} className="px-6 py-12 text-center text-dark-400">
                  {emptyText}
                </td>
              </tr>
            ) : (
              rows.map((row) => (
                <tr
                  key={rowKey(row)}
                  onClick={onRowClick ? () => onRowClick(row) : undefined}
                  className={cn(
                    'border-b border-slate-200 dark:border-slate-700/50 hover:bg-slate-100 dark:hover:bg-slate-700/30 transition-colors',
                    onRowClick && 'cursor-pointer',
                  )}
                >
                  {columns.map((col, i) => (
                    <td key={i} className={cn('px-6 py-4', alignClass(col.align), col.className)}>
                      {col.render(row)}
                    </td>
                  ))}
                </tr>
              ))
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
}
