import { useState } from 'react';
import { Plus, X } from 'lucide-react';

import { Button } from '@/components/Button';
import { Input } from '@/components/Input';

interface WhitelistEditorProps {
  /** 已加入白名单的条目 */
  values: string[];
  /**
   * 新增条目。返回 true 表示已接受（组件会清空输入框），
   * 返回 false 表示校验未通过（组件保留用户输入）。
   */
  onAdd: (value: string) => boolean;
  onRemove: (value: string) => void;
  placeholder: string;
  /** 列表为空时的文案 */
  emptyText: string;
}

/**
 * 白名单编辑器（输入框 + 添加按钮 + 条目标签）。
 *
 * RateLimit 的 IP / 用户白名单与 Security 的 IP 白名单此前各写了一份
 * 结构完全相同的 JSX 与各自的 draft state。
 */
export function WhitelistEditor({
  values,
  onAdd,
  onRemove,
  placeholder,
  emptyText,
}: WhitelistEditorProps) {
  const [draft, setDraft] = useState('');

  const submit = () => {
    if (onAdd(draft)) setDraft('');
  };

  return (
    <div className="space-y-4">
      <div className="flex gap-2">
        <Input
          placeholder={placeholder}
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          className="flex-1"
          onKeyDown={(e) => e.key === 'Enter' && submit()}
        />
        <Button onClick={submit}>
          <Plus className="w-4 h-4" />
          添加
        </Button>
      </div>
      <div className="flex flex-wrap gap-2">
        {values.length === 0 ? (
          <p className="text-dark-500 text-sm">{emptyText}</p>
        ) : (
          values.map((value, index) => (
            <span
              key={`${value}-${index}`}
              className="inline-flex items-center gap-1 px-3 py-1.5 bg-dark-700 text-white rounded-lg text-sm"
            >
              {value}
              <button
                onClick={() => onRemove(value)}
                className="ml-1 text-dark-400 hover:text-red-400 transition-colors"
                title="移除"
              >
                <X className="w-3.5 h-3.5" />
              </button>
            </span>
          ))
        )}
      </div>
    </div>
  );
}
