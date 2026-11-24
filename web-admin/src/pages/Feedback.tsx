import { useEffect, useState } from 'react';
import {
  Download,
  File as FileIcon,
  FileImage,
  FileVideo,
  MessageSquare,
  RefreshCw,
  Search,
  Send,
  X,
} from 'lucide-react';

import { Layout } from '@/components/layout/Layout';
import { Button } from '@/components/Button';
import { Pagination } from '@/components/Pagination';
import { StatusPill, type PillTone } from '@/components/StatusPill';
import { errorToast, successToast } from '@/components/Toast';
import { feedbackAPI } from '@/api/client';
import { runApi } from '@/lib/api';
import { useListData } from '@/hooks/useApi';
import type { FeedbackDetail, FeedbackStatus, FeedbackSummary, FeedbackAttachment } from '@/types';

const PAGE_SIZE = 20;

const statusMeta: Record<FeedbackStatus, { label: string; tone: PillTone }> = {
  open: { label: '待处理', tone: 'warning' },
  replied: { label: '已回复', tone: 'success' },
  closed: { label: '已关闭', tone: 'neutral' },
};

function formatTime(value: string | undefined): string {
  if (!value) return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime()) || date.getFullYear() < 1970) return '-';
  return date.toLocaleString('zh-CN');
}

function formatSize(bytes: number): string {
  if (!bytes || bytes < 0) return '0 B';
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
}

/** 带鉴权的附件预览：图片/视频内联显示，其他类型提供下载。 */
function AttachmentPreview({ attachment }: { attachment: FeedbackAttachment }) {
  const isImage = attachment.content_type?.startsWith('image/');
  const isVideo = attachment.content_type?.startsWith('video/');
  const [url, setUrl] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    if (!isImage && !isVideo) return;
    let objectUrl: string | null = null;
    let cancelled = false;
    setLoading(true);
    feedbackAPI
      .attachmentBlob(attachment.id)
      .then((blob) => {
        if (cancelled) return;
        objectUrl = URL.createObjectURL(blob);
        setUrl(objectUrl);
      })
      .catch(() => {
        if (!cancelled) setFailed(true);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [attachment.id, isImage, isVideo]);

  const download = async () => {
    try {
      const blob = await feedbackAPI.attachmentBlob(attachment.id);
      const objectUrl = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = objectUrl;
      anchor.download = attachment.file_name || `attachment-${attachment.id}`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(objectUrl);
    } catch (e) {
      errorToast(e instanceof Error ? e.message : '附件下载失败');
    }
  };

  const icon = isImage ? (
    <FileImage className="w-4 h-4" />
  ) : isVideo ? (
    <FileVideo className="w-4 h-4" />
  ) : (
    <FileIcon className="w-4 h-4" />
  );

  return (
    <div className="rounded-lg border border-dark-700 bg-dark-950 p-2 space-y-2">
      {loading && <div className="text-xs text-dark-400">加载预览中...</div>}
      {failed && <div className="text-xs text-amber-600 dark:text-amber-400">预览加载失败，请下载查看</div>}
      {url && isImage && (
        <img
          src={url}
          alt={attachment.file_name}
          className="max-h-56 rounded object-contain bg-dark-950"
        />
      )}
      {url && isVideo && (
        <video src={url} controls className="max-h-56 rounded bg-dark-950" />
      )}
      <div className="flex items-center gap-2 text-xs text-dark-300">
        {icon}
        <span className="truncate flex-1" title={attachment.file_name}>
          {attachment.file_name}
        </span>
        <span className="text-dark-400">{formatSize(attachment.file_size)}</span>
        <button
          type="button"
          onClick={download}
          className="p-1 rounded hover:bg-dark-700 text-dark-300 hover:text-white"
          title="下载附件"
        >
          <Download className="w-4 h-4" />
        </button>
      </div>
    </div>
  );
}

export function Feedback() {
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState('');
  const [detail, setDetail] = useState<FeedbackDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [replyText, setReplyText] = useState('');
  const [replyFiles, setReplyFiles] = useState<File[]>([]);
  const [replying, setReplying] = useState(false);
  const [updatingStatus, setUpdatingStatus] = useState(false);

  const list = useListData<FeedbackSummary>(
    (page, pageSize) =>
      feedbackAPI.list({
        status: status || undefined,
        keyword: search.trim() || undefined,
        page,
        page_size: pageSize,
      }),
    { pageSize: PAGE_SIZE, reloadKey: `${search}|${status}` },
  );

  const loadDetail = async (id: number) => {
    setDetailLoading(true);
    const result = await runApi(() => feedbackAPI.get(id), '获取反馈详情失败');
    if (result.status === 'ok') {
      setDetail(result.data ?? null);
      setReplyText('');
      setReplyFiles([]);
    } else {
      errorToast(result.message);
    }
    setDetailLoading(false);
  };

  const submitReply = async () => {
    if (!detail) return;
    if (!replyText.trim()) {
      errorToast('请填写回复内容');
      return;
    }
    setReplying(true);
    const result = await runApi(
      () => feedbackAPI.reply(detail.id, replyText.trim(), replyFiles),
      '回复失败',
    );
    if (result.status === 'ok') {
      successToast('回复已发送');
      setDetail(result.data ?? detail);
      setReplyText('');
      setReplyFiles([]);
      list.reload();
    } else {
      errorToast(result.message);
    }
    setReplying(false);
  };

  const changeStatus = async (next: FeedbackStatus) => {
    if (!detail) return;
    setUpdatingStatus(true);
    const result = await runApi(
      () => feedbackAPI.updateStatus(detail.id, next),
      '更新状态失败',
    );
    if (result.status === 'ok') {
      successToast('状态已更新');
      setDetail({ ...detail, status: next });
      list.reload();
    } else {
      errorToast(result.message);
    }
    setUpdatingStatus(false);
  };

  return (
    <Layout>
      <div className="space-y-6">
        <div className="flex items-center justify-between flex-wrap gap-4">
          <div>
            <h1 className="text-2xl font-bold text-white">反馈管理</h1>
            <p className="text-dark-400 mt-1">查看客户端提交的反馈并回复（支持图片/视频/文件）</p>
          </div>
          <Button
            variant="secondary"
            size="sm"
            onClick={() => list.reload()}
            loading={list.loading}
          >
            <RefreshCw className="w-4 h-4" />
            刷新
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <div className="relative w-full max-w-md">
            <Search className="absolute left-3 top-1/2 -translate-y-1/2 w-5 h-5 text-dark-400" />
            <input
              type="text"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="搜索用户名 / 标题 / 描述..."
              className="w-full pl-10 pr-4 py-2 bg-dark-800 border border-dark-700 rounded-lg text-white placeholder-dark-500 focus:outline-none focus:border-primary-500"
            />
          </div>
          <select
            value={status}
            onChange={(e) => setStatus(e.target.value)}
            className="px-3 py-2 bg-dark-800 border border-dark-700 rounded-lg text-white focus:outline-none focus:border-primary-500"
          >
            <option value="">全部状态</option>
            <option value="open">待处理</option>
            <option value="replied">已回复</option>
            <option value="closed">已关闭</option>
          </select>
        </div>

        <div className="space-y-3">
          {list.loading ? (
            <div className="py-12 text-center text-dark-400">加载中...</div>
          ) : list.items.length === 0 ? (
            <div className="py-12 text-center text-dark-400">暂无反馈</div>
          ) : (
            list.items.map((item) => {
              const meta = statusMeta[item.status] || statusMeta.open;
              return (
                <div
                  key={item.id}
                  className="bg-dark-800 rounded-xl p-4 border border-dark-700 hover:border-dark-600 transition-colors"
                >
                  <div className="flex items-start gap-4">
                    <div className="p-2 rounded-lg bg-primary-500/10 text-primary-400">
                      <MessageSquare className="w-4 h-4" />
                    </div>
                    <div className="flex-1 min-w-0">
                      <div className="flex items-center gap-2 flex-wrap">
                        <p className="text-white font-medium truncate">
                          {item.title || `反馈 #${item.id}`}
                        </p>
                        <StatusPill tone={meta.tone}>{meta.label}</StatusPill>
                      </div>
                      <p className="text-dark-300 text-sm mt-1 line-clamp-2">
                        {item.description}
                      </p>
                      <div className="flex flex-wrap items-center gap-4 mt-2 text-xs text-dark-400">
                        <span>账户：{item.username}（ID {item.user_id}）</span>
                        <span>提交时间：{formatTime(item.created_at)}</span>
                        <span>最近回复：{formatTime(item.last_reply_at)}</span>
                      </div>
                    </div>
                    <Button
                      variant="secondary"
                      size="sm"
                      onClick={() => void loadDetail(item.id)}
                    >
                      查看详情
                    </Button>
                  </div>
                </div>
              );
            })
          )}
        </div>

        <Pagination
          page={list.page}
          totalPages={list.totalPages}
          total={list.total}
          unit="条反馈"
          onPageChange={list.setPage}
        />
      </div>

      {(detail || detailLoading) && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4">
          <div className="w-full max-w-3xl max-h-[88vh] overflow-y-auto rounded-xl bg-dark-800 border border-dark-700 shadow-2xl">
            <div className="sticky top-0 z-10 flex items-center justify-between px-5 py-3 bg-dark-800 border-b border-dark-700">
              <div>
                <h2 className="text-white font-semibold">
                  {detail ? detail.title || `反馈 #${detail.id}` : '加载中...'}
                </h2>
                {detail && (
                  <p className="text-xs text-dark-400 mt-1">
                    账户：{detail.username}（ID {detail.user_id}） · 提交：
                    {formatTime(detail.created_at)}
                  </p>
                )}
              </div>
              <button
                type="button"
                onClick={() => {
                  setDetail(null);
                  setReplyFiles([]);
                }}
                className="p-2 rounded-lg hover:bg-dark-700 text-dark-300"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            <div className="p-5 space-y-4">
              {detailLoading && !detail && (
                <div className="py-10 text-center text-dark-400">加载中...</div>
              )}

              {detail && (
                <>
                  <div className="flex items-center gap-2 flex-wrap">
                    <StatusPill tone={(statusMeta[detail.status] || statusMeta.open).tone}>
                      {(statusMeta[detail.status] || statusMeta.open).label}
                    </StatusPill>
                    <span className="text-xs text-dark-400">
                      最近回复：{formatTime(detail.last_reply_at)}
                    </span>
                  </div>

                  <div className="space-y-3">
                    {detail.messages.map((message) => {
                      const isAdmin = message.sender_role === 'admin';
                      const senderName = isAdmin ? '管理员' : message.sender_name || '用户';
                      return (
                        <div
                          key={message.id}
                          className={`rounded-xl p-4 border ${
                            isAdmin
                              ? 'bg-cyan-50 border-cyan-200 dark:bg-primary-500/5 dark:border-primary-500/20'
                              : 'bg-dark-950 border-dark-700'
                          }`}
                        >
                          <div className="flex items-center justify-between gap-2 text-xs">
                            <span className="flex items-center gap-2">
                              <span
                                className={`w-5 h-5 rounded-full flex items-center justify-center text-[10px] font-semibold ${
                                  isAdmin
                                    ? 'bg-cyan-600 text-white dark:bg-primary-500/20 dark:text-primary-300'
                                    : 'bg-slate-200 text-slate-600 dark:bg-slate-700 dark:text-slate-200'
                                }`}
                              >
                                {senderName.slice(0, 1)}
                              </span>
                              <span
                                className={
                                  isAdmin
                                    ? 'text-cyan-700 font-medium dark:text-primary-400'
                                    : 'text-dark-300 font-medium'
                                }
                              >
                                {senderName}
                              </span>
                            </span>
                            <span className="text-dark-400">{formatTime(message.created_at)}</span>
                          </div>
                          <p className="text-sm text-slate-700 dark:text-slate-200 mt-2 whitespace-pre-wrap break-words">
                            {message.content}
                          </p>
                          {message.attachments.length > 0 && (
                            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 mt-3">
                              {message.attachments.map((attachment) => (
                                <AttachmentPreview
                                  key={attachment.id}
                                  attachment={attachment}
                                />
                              ))}
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>

                  <div className="border-t border-dark-700 pt-4 space-y-3">
                    <textarea
                      value={replyText}
                      onChange={(e) => setReplyText(e.target.value)}
                      rows={3}
                      placeholder="输入回复内容..."
                      className="w-full px-3 py-2 bg-dark-900 border border-dark-700 rounded-lg text-white placeholder-dark-400 focus:outline-none focus:border-primary-500"
                    />
                    <div className="flex flex-wrap items-center gap-3">
                      <label className="inline-flex items-center gap-2 text-sm text-dark-300 cursor-pointer">
                        <input
                          type="file"
                          multiple
                          className="hidden"
                          onChange={(e) =>
                            setReplyFiles(Array.from(e.target.files ?? []).slice(0, 6))
                          }
                        />
                        <span className="px-3 py-1.5 rounded-lg bg-dark-700 hover:bg-dark-600 text-white">
                          选择附件
                        </span>
                      </label>
                      <span className="text-xs text-dark-400">
                        {replyFiles.length > 0
                          ? `已选择 ${replyFiles.length} 个文件`
                          : '支持图片/视频/文件，单文件 ≤ 20MB，最多 6 个'}
                      </span>
                      <div className="flex-1" />
                      <Button
                        size="sm"
                        onClick={() => void submitReply()}
                        loading={replying}
                      >
                        <Send className="w-4 h-4" />
                        发送回复
                      </Button>
                    </div>

                    <div className="flex flex-wrap items-center gap-2 pt-2">
                      <span className="text-xs text-dark-400">状态：</span>
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={updatingStatus}
                        onClick={() => void changeStatus('open')}
                      >
                        待处理
                      </Button>
                      <Button
                        size="sm"
                        variant="secondary"
                        loading={updatingStatus}
                        onClick={() => void changeStatus('replied')}
                      >
                        已回复
                      </Button>
                      <Button
                        size="sm"
                        variant="danger"
                        loading={updatingStatus}
                        onClick={() => void changeStatus('closed')}
                      >
                        关闭反馈
                      </Button>
                    </div>
                  </div>
                </>
              )}
            </div>
          </div>
        </div>
      )}
    </Layout>
  );
}
