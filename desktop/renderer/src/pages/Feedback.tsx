import { useCallback, useEffect, useRef, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  MessageSquare,
  Plus,
  Send,
  Paperclip,
  RefreshCw,
  X,
  Download,
  File as FileIcon,
  Image as ImageIcon,
  Video,
  AlertCircle,
} from 'lucide-react';
import { useAppStore } from '../store';
import {
  listMyFeedbacks,
  getFeedback,
  createFeedback,
  replyFeedback,
  downloadFeedbackAttachment,
} from '../utils/api';
import type {
  FeedbackSummary,
  FeedbackDetail,
  FeedbackMessage,
  FeedbackAttachment,
  FeedbackStatus,
} from '../types';

const MAX_FILES = 6;
const MAX_FILE_SIZE = 20 * 1024 * 1024;

function statusMeta(status: FeedbackStatus): { label: string; color: string } {
  switch (status) {
    case 'replied':
      return { label: '已回复', color: 'var(--ok)' };
    case 'closed':
      return { label: '已关闭', color: 'var(--info)' };
    default:
      return { label: '待处理', color: 'var(--warn)' };
  }
}

function formatTime(value?: string): string {
  if (!value) return '—';
  const d = new Date(value);
  // Go 零值时间（0001-01-01）按未设置处理
  if (isNaN(d.getTime()) || d.getFullYear() <= 1) return '—';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function formatBytes(n: number): string {
  if (!n) return '0 B';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / 1024 / 1024).toFixed(1)} MB`;
}

function attachmentIcon(contentType: string) {
  if (contentType.startsWith('image/')) return ImageIcon;
  if (contentType.startsWith('video/')) return Video;
  return FileIcon;
}

/** 附件 chip：点击经鉴权下载 */
function AttachmentChip({ nodeApiUrl, att }: { nodeApiUrl: string; att: FeedbackAttachment }) {
  const [downloading, setDownloading] = useState(false);
  const [error, setError] = useState('');
  const Icon = attachmentIcon(att.content_type || '');

  const handleDownload = async () => {
    setDownloading(true);
    setError('');
    const res = await downloadFeedbackAttachment(nodeApiUrl, att);
    setDownloading(false);
    if (!res.success) setError(res.message || '下载失败');
  };

  return (
    <div className="inline-flex flex-col">
      <button
        onClick={handleDownload}
        disabled={downloading}
        className="inline-flex items-center gap-2 px-3 py-1.5 rounded-lg card-inset text-xs hover:bg-hover transition-colors max-w-full"
        title={att.file_name}
      >
        {downloading ? (
          <RefreshCw size={13} className="animate-spin shrink-0" />
        ) : (
          <Icon size={13} className="shrink-0 text-fg-tertiary" />
        )}
        <span className="truncate max-w-[180px] text-fg-primary">{att.file_name}</span>
        <span className="text-fg-tertiary shrink-0">{formatBytes(att.file_size)}</span>
        <Download size={12} className="shrink-0 text-fg-tertiary" />
      </button>
      {error && <span className="text-[11px] mt-1" style={{ color: 'rgb(var(--danger))' }}>{error}</span>}
    </div>
  );
}

/** 附件选择器（多选，可移除） */
function FilePicker({ files, onChange }: { files: File[]; onChange: (files: File[]) => void }) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [error, setError] = useState('');

  const handleSelect = (e: React.ChangeEvent<HTMLInputElement>) => {
    const picked = Array.from(e.target.files || []);
    e.target.value = '';
    if (!picked.length) return;
    const merged = [...files, ...picked];
    if (merged.length > MAX_FILES) {
      setError(`最多 ${MAX_FILES} 个附件`);
      return;
    }
    for (const f of picked) {
      if (f.size > MAX_FILE_SIZE) {
        setError(`「${f.name}」超过 20MB 限制`);
        return;
      }
    }
    setError('');
    onChange(merged);
  };

  return (
    <div>
      <input ref={inputRef} type="file" multiple className="hidden" onChange={handleSelect} />
      <button type="button" onClick={() => inputRef.current?.click()} className="btn btn-ghost !px-3 !py-1.5 text-xs">
        <Paperclip size={14} />
        添加附件（图片/视频/文件，≤6 个，单个 ≤20MB）
      </button>
      {files.length > 0 && (
        <div className="flex flex-wrap gap-2 mt-2">
          {files.map((f, i) => (
            <span key={`${f.name}-${i}`} className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg card-inset text-xs">
              <span className="truncate max-w-[160px] text-fg-primary">{f.name}</span>
              <span className="text-fg-tertiary">{formatBytes(f.size)}</span>
              <button
                type="button"
                onClick={() => onChange(files.filter((_, idx) => idx !== i))}
                className="text-fg-tertiary hover:text-fg-primary"
              >
                <X size={12} />
              </button>
            </span>
          ))}
        </div>
      )}
      {error && <p className="text-[11px] mt-1.5" style={{ color: 'rgb(var(--danger))' }}>{error}</p>}
    </div>
  );
}

function MessageBubble({ nodeApiUrl, msg }: { nodeApiUrl: string; msg: FeedbackMessage }) {
  const isAdmin = msg.sender_role === 'admin';
  return (
    <div className={`flex ${isAdmin ? 'justify-start' : 'justify-end'}`}>
      <div className={`max-w-[85%] rounded-xl p-3.5 ${isAdmin ? 'card-inset' : ''}`}
        style={isAdmin ? undefined : { background: 'rgb(var(--brand) / 0.12)', border: '1px solid rgb(var(--brand) / 0.25)' }}>
        <div className="flex items-center gap-2 mb-1.5">
          <span className="text-xs font-medium text-fg-primary">
            {isAdmin ? '管理员回复' : '我'}
          </span>
          <span className="text-[11px] text-fg-tertiary">{formatTime(msg.created_at)}</span>
        </div>
        {msg.content && (
          <p className="text-sm text-fg-secondary whitespace-pre-wrap leading-relaxed">{msg.content}</p>
        )}
        {msg.attachments && msg.attachments.length > 0 && (
          <div className="flex flex-wrap gap-2 mt-2">
            {msg.attachments.map((att) => (
              <AttachmentChip key={att.id} nodeApiUrl={nodeApiUrl} att={att} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

export default function Feedback() {
  const navigate = useNavigate();
  const nodeApiUrl = useAppStore((s) => s.config.nodeApiUrl);

  const [view, setView] = useState<'list' | 'create' | 'detail'>('list');

  // 列表
  const [items, setItems] = useState<FeedbackSummary[]>([]);
  const [total, setTotal] = useState(0);
  const [listLoading, setListLoading] = useState(false);
  const [listError, setListError] = useState('');

  // 新建
  const [title, setTitle] = useState('');
  const [description, setDescription] = useState('');
  const [createFiles, setCreateFiles] = useState<File[]>([]);
  const [creating, setCreating] = useState(false);
  const [createError, setCreateError] = useState('');

  // 详情
  const [detail, setDetail] = useState<FeedbackDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [detailError, setDetailError] = useState('');
  const [replyContent, setReplyContent] = useState('');
  const [replyFiles, setReplyFiles] = useState<File[]>([]);
  const [replying, setReplying] = useState(false);
  const [replyError, setReplyError] = useState('');

  const loadList = useCallback(async () => {
    if (!nodeApiUrl) return;
    setListLoading(true);
    setListError('');
    const res = await listMyFeedbacks(nodeApiUrl, 1, 50);
    setListLoading(false);
    if (res.success && res.data) {
      setItems(res.data.items || []);
      setTotal(res.data.total || 0);
    } else {
      setListError(res.message || '获取反馈列表失败');
    }
  }, [nodeApiUrl]);

  const openDetail = useCallback(async (id: number) => {
    setView('detail');
    setDetailLoading(true);
    setDetailError('');
    setDetail(null);
    const res = await getFeedback(nodeApiUrl, id);
    setDetailLoading(false);
    if (res.success && res.data) {
      setDetail(res.data);
    } else {
      setDetailError(res.message || '获取反馈详情失败');
    }
  }, [nodeApiUrl]);

  useEffect(() => {
    loadList();
  }, [loadList]);

  const handleCreate = async () => {
    if (!description.trim()) {
      setCreateError('请填写反馈内容');
      return;
    }
    setCreating(true);
    setCreateError('');
    const res = await createFeedback(nodeApiUrl, {
      title: title.trim(),
      description: description.trim(),
      files: createFiles,
    });
    setCreating(false);
    if (res.success && res.data) {
      setTitle('');
      setDescription('');
      setCreateFiles([]);
      await loadList();
      await openDetail(res.data.id);
    } else {
      setCreateError(res.message || '提交反馈失败');
    }
  };

  const handleReply = async () => {
    if (!detail) return;
    if (!replyContent.trim() && replyFiles.length === 0) {
      setReplyError('请填写回复内容或添加附件');
      return;
    }
    setReplying(true);
    setReplyError('');
    const res = await replyFeedback(nodeApiUrl, detail.id, {
      content: replyContent.trim(),
      files: replyFiles,
    });
    setReplying(false);
    if (res.success) {
      setReplyContent('');
      setReplyFiles([]);
      await openDetail(detail.id);
      loadList();
    } else {
      setReplyError(res.message || '回复失败');
    }
  };

  return (
    <div className="h-screen flex flex-col app-bg">
      <header className="app-header shrink-0 border-b border-line-subtle px-6 py-3">
        <div className="flex items-center gap-3">
          {view === 'list' ? (
            <button onClick={() => navigate('/dashboard')} className="icon-btn" title="返回">
              <ArrowLeft size={19} />
            </button>
          ) : (
            <button onClick={() => setView('list')} className="icon-btn" title="返回列表">
              <ArrowLeft size={19} />
            </button>
          )}
          <div
            className="w-10 h-10 rounded-xl flex items-center justify-center"
            style={{ background: 'rgb(var(--brand))', color: 'rgb(var(--brand-fg))' }}
          >
            <MessageSquare size={19} />
          </div>
          <div className="flex-1">
            <h1 className="text-base font-semibold text-fg-primary leading-tight">意见反馈</h1>
            <p className="text-xs text-fg-tertiary">
              {view === 'list' ? '提交问题或建议，查看管理员回复' : view === 'create' ? '新建反馈' : '反馈详情'}
            </p>
          </div>
          {view === 'list' && (
            <button onClick={() => setView('create')} className="btn btn-primary !px-3 !py-1.5 text-xs">
              <Plus size={15} />
              新建反馈
            </button>
          )}
        </div>
      </header>

      <div className="flex-1 overflow-y-auto p-6">
        <div className="max-w-2xl mx-auto space-y-4">
          {/* ── 列表视图 ── */}
          {view === 'list' && (
            <>
              {listError && (
                <div className="p-3 rounded-lg text-xs flex items-center gap-2"
                  style={{ background: 'rgb(var(--danger) / 0.1)', border: '1px solid rgb(var(--danger) / 0.3)', color: 'rgb(var(--danger))' }}>
                  <AlertCircle size={14} />
                  <span>{listError}</span>
                  <button onClick={loadList} className="ml-auto underline">重试</button>
                </div>
              )}
              {listLoading ? (
                <div className="flex items-center justify-center gap-2 py-16 text-fg-tertiary text-sm">
                  <RefreshCw size={16} className="animate-spin" />
                  加载中...
                </div>
              ) : items.length === 0 && !listError ? (
                <div className="card p-10 text-center">
                  <MessageSquare size={36} className="mx-auto mb-3 text-fg-tertiary" />
                  <p className="text-sm text-fg-secondary">还没有反馈记录</p>
                  <p className="text-xs text-fg-tertiary mt-1">点击右上角「新建反馈」提交你的问题或建议</p>
                </div>
              ) : (
                <div className="space-y-2.5">
                  <p className="text-xs text-fg-tertiary">共 {total} 条反馈</p>
                  {items.map((fb) => {
                    const meta = statusMeta(fb.status);
                    return (
                      <button
                        key={fb.id}
                        onClick={() => openDetail(fb.id)}
                        className="card w-full text-left p-4 hover:bg-hover transition-colors"
                      >
                        <div className="flex items-center gap-2 mb-1.5">
                          <span
                            className="text-[11px] px-2 py-0.5 rounded-full shrink-0"
                            style={{ background: `rgb(${meta.color} / 0.12)`, color: `rgb(${meta.color})` }}
                          >
                            {meta.label}
                          </span>
                          <h3 className="text-sm font-medium text-fg-primary truncate flex-1">
                            {fb.title || fb.description || `反馈 #${fb.id}`}
                          </h3>
                        </div>
                        <div className="flex items-center gap-4 text-[11px] text-fg-tertiary">
                          <span>提交于 {formatTime(fb.created_at)}</span>
                          {formatTime(fb.last_reply_at) !== '—' && (
                            <span>最近回复 {formatTime(fb.last_reply_at)}</span>
                          )}
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </>
          )}

          {/* ── 新建视图 ── */}
          {view === 'create' && (
            <div className="card p-6 space-y-4">
              <div>
                <label className="block text-xs text-fg-secondary mb-1.5">标题（可选）</label>
                <input
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  maxLength={128}
                  placeholder="一句话概括问题或建议"
                  className="w-full px-3 py-2 rounded-lg text-sm card-inset text-fg-primary outline-none focus:ring-1 focus:ring-brand"
                />
              </div>
              <div>
                <label className="block text-xs text-fg-secondary mb-1.5">反馈内容 *</label>
                <textarea
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  maxLength={5000}
                  rows={6}
                  placeholder="请详细描述你遇到的问题或建议（最多 5000 字）"
                  className="w-full px-3 py-2 rounded-lg text-sm card-inset text-fg-primary outline-none focus:ring-1 focus:ring-brand resize-y"
                />
              </div>
              <div>
                <label className="block text-xs text-fg-secondary mb-1.5">附件</label>
                <FilePicker files={createFiles} onChange={setCreateFiles} />
              </div>
              {createError && (
                <div className="p-3 rounded-lg text-xs flex items-center gap-2"
                  style={{ background: 'rgb(var(--danger) / 0.1)', border: '1px solid rgb(var(--danger) / 0.3)', color: 'rgb(var(--danger))' }}>
                  <AlertCircle size={14} />
                  <span>{createError}</span>
                </div>
              )}
              <div className="flex items-center gap-2 pt-1">
                <button onClick={handleCreate} disabled={creating} className="btn btn-primary">
                  {creating ? <RefreshCw size={15} className="animate-spin" /> : <Send size={15} />}
                  提交反馈
                </button>
                <button onClick={() => setView('list')} disabled={creating} className="btn btn-ghost">
                  取消
                </button>
              </div>
            </div>
          )}

          {/* ── 详情视图 ── */}
          {view === 'detail' && (
            <>
              {detailLoading ? (
                <div className="flex items-center justify-center gap-2 py-16 text-fg-tertiary text-sm">
                  <RefreshCw size={16} className="animate-spin" />
                  加载中...
                </div>
              ) : detailError ? (
                <div className="p-3 rounded-lg text-xs flex items-center gap-2"
                  style={{ background: 'rgb(var(--danger) / 0.1)', border: '1px solid rgb(var(--danger) / 0.3)', color: 'rgb(var(--danger))' }}>
                  <AlertCircle size={14} />
                  <span>{detailError}</span>
                  <button onClick={() => detail && openDetail(detail.id)} className="ml-auto underline">重试</button>
                </div>
              ) : detail ? (
                <>
                  <div className="card p-5">
                    <div className="flex items-center gap-2 mb-2">
                      {(() => {
                        const meta = statusMeta(detail.status);
                        return (
                          <span className="text-[11px] px-2 py-0.5 rounded-full"
                            style={{ background: `rgb(${meta.color} / 0.12)`, color: `rgb(${meta.color})` }}>
                            {meta.label}
                          </span>
                        );
                      })()}
                      <h2 className="text-base font-semibold text-fg-primary flex-1">
                        {detail.title || `反馈 #${detail.id}`}
                      </h2>
                      <button onClick={() => openDetail(detail.id)} className="icon-btn" title="刷新">
                        <RefreshCw size={15} />
                      </button>
                    </div>
                    <p className="text-[11px] text-fg-tertiary">提交于 {formatTime(detail.created_at)}</p>
                  </div>

                  <div className="space-y-3">
                    {(detail.messages && detail.messages.length > 0
                      ? detail.messages
                      : [{
                          id: 0,
                          feedback_id: detail.id,
                          sender_role: 'user' as const,
                          sender_id: detail.user_id,
                          sender_name: detail.username,
                          content: detail.description,
                          created_at: detail.created_at,
                          attachments: detail.attachments || [],
                        }]
                    ).map((msg) => (
                      <MessageBubble key={msg.id} nodeApiUrl={nodeApiUrl} msg={msg} />
                    ))}
                  </div>

                  {detail.status !== 'closed' ? (
                    <div className="card p-4 space-y-3">
                      <textarea
                        value={replyContent}
                        onChange={(e) => setReplyContent(e.target.value)}
                        maxLength={5000}
                        rows={3}
                        placeholder="补充说明或回复管理员…"
                        className="w-full px-3 py-2 rounded-lg text-sm card-inset text-fg-primary outline-none focus:ring-1 focus:ring-brand resize-y"
                      />
                      <FilePicker files={replyFiles} onChange={setReplyFiles} />
                      {replyError && (
                        <p className="text-[11px]" style={{ color: 'rgb(var(--danger))' }}>{replyError}</p>
                      )}
                      <div className="flex justify-end">
                        <button onClick={handleReply} disabled={replying} className="btn btn-primary !px-3 !py-1.5 text-xs">
                          {replying ? <RefreshCw size={14} className="animate-spin" /> : <Send size={14} />}
                          发送
                        </button>
                      </div>
                    </div>
                  ) : (
                    <p className="text-center text-xs text-fg-tertiary py-2">该反馈已关闭</p>
                  )}
                </>
              ) : null}
            </>
          )}
        </div>
      </div>
    </div>
  );
}
