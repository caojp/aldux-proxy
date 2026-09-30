import type { ReactNode } from 'react';

import { cn } from '@/lib/utils';

/** 表单控件的统一外壳：label + 控件 + 错误提示。 */
function FieldShell({
  id,
  label,
  error,
  children,
}: {
  id?: string;
  label?: string;
  error?: string;
  children: ReactNode;
}) {
  return (
    <div className="space-y-2">
      {label && (
        <label htmlFor={id} className="block text-sm font-medium text-dark-300">
          {label}
        </label>
      )}
      {children}
      {error && <p className="text-sm text-red-400">{error}</p>}
    </div>
  );
}

/** 由 label 派生的 input id，让 label 的 htmlFor 与控件关联。 */
function fieldId(id: string | undefined, label: string | undefined): string | undefined {
  return id || label?.toLowerCase().replace(/\s+/g, '-');
}

/** 表单控件的基础样式（Input / Textarea / Select 共用，仅个别属性不同）。 */
function fieldClass(error: string | undefined, className: string | undefined, extra?: string) {
  return cn(
    'w-full px-4 py-2.5 bg-dark-900 border border-dark-700 rounded-lg text-white placeholder-dark-500 focus:outline-none focus:border-primary-500 focus:ring-1 focus:ring-primary-500 transition-all',
    error && 'border-red-500 focus:border-red-500 focus:ring-red-500',
    extra,
    className,
  );
}

interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
  label?: string;
  error?: string;
}

export function Input({ label, error, className, id, ...props }: InputProps) {
  const inputId = fieldId(id, label);

  return (
    <FieldShell id={inputId} label={label} error={error}>
      <input id={inputId} className={fieldClass(error, className)} {...props} />
    </FieldShell>
  );
}

interface TextareaProps extends React.TextareaHTMLAttributes<HTMLTextAreaElement> {
  label?: string;
  error?: string;
}

export function Textarea({ label, error, className, id, ...props }: TextareaProps) {
  const inputId = fieldId(id, label);

  return (
    <FieldShell id={inputId} label={label} error={error}>
      <textarea id={inputId} className={fieldClass(error, className, 'resize-none')} {...props} />
    </FieldShell>
  );
}

interface SelectProps extends React.SelectHTMLAttributes<HTMLSelectElement> {
  label?: string;
  error?: string;
  options: { value: string; label: string }[];
}

export function Select({ label, error, options, className, id, ...props }: SelectProps) {
  const inputId = fieldId(id, label);

  return (
    <FieldShell id={inputId} label={label} error={error}>
      <select id={inputId} className={fieldClass(error, className)} {...props}>
        {options.map((option) => (
          <option key={option.value} value={option.value}>
            {option.label}
          </option>
        ))}
      </select>
    </FieldShell>
  );
}
