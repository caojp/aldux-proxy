import { cn } from '@/lib/utils';

interface ToggleProps {
  checked: boolean;
  onChange: (checked: boolean) => void;
  /** 左侧标题 */
  label?: string;
  /** 左侧说明文案 */
  description?: string;
  disabled?: boolean;
  className?: string;
}

/**
 * 开关控件。
 *
 * 此前那段 `peer` + `after:*` 伪元素的实现被逐字复制了 7 次
 * （RateLimit 5 处、Security 2 处），这里收敛为一个组件。
 */
export function Toggle({ checked, onChange, label, description, disabled, className }: ToggleProps) {
  return (
    <div className={cn('flex items-center justify-between', className)}>
      {(label || description) && (
        <div>
          {label && <span className="text-white">{label}</span>}
          {description && <p className="text-dark-400 text-sm">{description}</p>}
        </div>
      )}
      <label className="relative inline-flex items-center cursor-pointer">
        <input
          type="checkbox"
          checked={checked}
          disabled={disabled}
          onChange={(e) => onChange(e.target.checked)}
          className="sr-only peer"
        />
        <div className="w-11 h-6 bg-dark-700 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full after:content-[''] after:absolute after:top-0.5 after:left-[2px] after:bg-white after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-primary-500" />
      </label>
    </div>
  );
}
