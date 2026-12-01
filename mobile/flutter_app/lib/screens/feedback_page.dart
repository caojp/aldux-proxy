import 'package:file_picker/file_picker.dart';
import 'package:material_ui/material_ui.dart';
import 'package:open_filex/open_filex.dart';
import 'package:provider/provider.dart';

import '../models/feedback.dart';
import '../services/vpn_service.dart';
import '../utils/format.dart';
import '../widgets/app_dialogs.dart';

/// 我的反馈：列表、提交新反馈、查看管理员回复。
class FeedbackPage extends StatefulWidget {
  const FeedbackPage({super.key});

  @override
  State<FeedbackPage> createState() => _FeedbackPageState();
}

class _FeedbackPageState extends State<FeedbackPage> {
  List<FeedbackSummary> _items = const [];
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<void> _load() async {
    if (!mounted) return;
    setState(() => _loading = true);
    try {
      final items = await context.read<VpnService>().listFeedbacks();
      if (!mounted) return;
      setState(() {
        _items = items;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() => _loading = false);
      await showErrorDialog(context, e, title: '获取反馈失败');
    }
  }

  Future<void> _create() async {
    final created = await showModalBottomSheet<FeedbackDetail>(
      context: context,
      isScrollControlled: true,
      showDragHandle: true,
      builder: (_) => const _CreateFeedbackSheet(),
    );
    if (created != null) {
      await _load();
      if (!mounted) return;
      await Navigator.of(context).push(
        MaterialPageRoute(
          builder: (_) => FeedbackDetailPage(feedbackId: created.id),
        ),
      );
      if (mounted) await _load();
    }
  }

  Future<void> _open(FeedbackSummary item) async {
    await Navigator.of(context).push(
      MaterialPageRoute(
        builder: (_) => FeedbackDetailPage(feedbackId: item.id),
      ),
    );
    if (mounted) await _load();
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Scaffold(
      appBar: AppBar(
        title: const Text('我的反馈'),
        actions: [
          IconButton(
            tooltip: '刷新',
            onPressed: _loading ? null : _load,
            icon: const Icon(Icons.refresh, size: 20),
          ),
        ],
      ),
      floatingActionButton: FloatingActionButton.extended(
        onPressed: _create,
        icon: const Icon(Icons.add_comment_outlined, size: 19),
        label: const Text('提交反馈'),
      ),
      body: _loading
          ? const Center(child: CircularProgressIndicator())
          : _items.isEmpty
              ? Center(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(Icons.forum_outlined,
                          size: 52,
                          color: scheme.onSurface.withValues(alpha: 0.25)),
                      const SizedBox(height: 12),
                      Text(
                        '还没有反馈记录\n点击右下角提交你的第一条反馈',
                        textAlign: TextAlign.center,
                        style: TextStyle(
                          fontSize: 12.5,
                          height: 1.6,
                          color: scheme.onSurface.withValues(alpha: 0.45),
                        ),
                      ),
                    ],
                  ),
                )
              : RefreshIndicator(
                  onRefresh: _load,
                  child: ListView.separated(
                    padding: const EdgeInsets.fromLTRB(16, 12, 16, 96),
                    itemCount: _items.length,
                    separatorBuilder: (_, __) => const SizedBox(height: 10),
                    itemBuilder: (_, index) {
                      final item = _items[index];
                      return _FeedbackTile(
                        item: item,
                        onTap: () => _open(item),
                      );
                    },
                  ),
                ),
    );
  }
}

class _FeedbackTile extends StatelessWidget {
  const _FeedbackTile({required this.item, required this.onTap});

  final FeedbackSummary item;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final statusColor = switch (item.status) {
      FeedbackStatus.open => const Color(0xFFF59E0B),
      FeedbackStatus.replied => const Color(0xFF10B981),
      FeedbackStatus.closed => scheme.onSurface.withValues(alpha: 0.4),
    };

    return Card(
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(14),
        side: BorderSide(color: scheme.onSurface.withValues(alpha: 0.06)),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(14),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.all(14),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Row(
                children: [
                  Expanded(
                    child: Text(
                      item.displayTitle,
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: const TextStyle(
                          fontSize: 14, fontWeight: FontWeight.w600),
                    ),
                  ),
                  Container(
                    padding:
                        const EdgeInsets.symmetric(horizontal: 8, vertical: 2),
                    decoration: BoxDecoration(
                      color: statusColor.withValues(alpha: 0.12),
                      borderRadius: BorderRadius.circular(20),
                    ),
                    child: Text(
                      item.status.label,
                      style: TextStyle(fontSize: 10, color: statusColor),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 6),
              Text(
                item.description,
                maxLines: 2,
                overflow: TextOverflow.ellipsis,
                style: TextStyle(
                  fontSize: 12,
                  height: 1.45,
                  color: scheme.onSurface.withValues(alpha: 0.6),
                ),
              ),
              const SizedBox(height: 8),
              Row(
                children: [
                  Icon(Icons.schedule,
                      size: 12,
                      color: scheme.onSurface.withValues(alpha: 0.4)),
                  const SizedBox(width: 4),
                  Text(
                    _formatTime(item.createdAt),
                    style: TextStyle(
                      fontSize: 10.5,
                      color: scheme.onSurface.withValues(alpha: 0.45),
                    ),
                  ),
                  if (item.lastReplyAt != null) ...[
                    const SizedBox(width: 10),
                    Icon(Icons.chat_bubble_outline,
                        size: 12,
                        color: scheme.onSurface.withValues(alpha: 0.4)),
                    const SizedBox(width: 4),
                    Text(
                      '最近回复 ${_formatTime(item.lastReplyAt)}',
                      style: TextStyle(
                        fontSize: 10.5,
                        color: scheme.onSurface.withValues(alpha: 0.45),
                      ),
                    ),
                  ],
                ],
              ),
            ],
          ),
        ),
      ),
    );
  }
}

/// 新建反馈底部弹层
class _CreateFeedbackSheet extends StatefulWidget {
  const _CreateFeedbackSheet();

  @override
  State<_CreateFeedbackSheet> createState() => _CreateFeedbackSheetState();
}

class _CreateFeedbackSheetState extends State<_CreateFeedbackSheet> {
  final _titleCtrl = TextEditingController();
  final _descCtrl = TextEditingController();
  final List<PlatformFile> _files = [];
  bool _submitting = false;

  @override
  void dispose() {
    _titleCtrl.dispose();
    _descCtrl.dispose();
    super.dispose();
  }

  Future<void> _pickFiles() async {
    try {
      final result = await FilePicker.platform.pickFiles(allowMultiple: true);
      if (result == null || !mounted) return;
      setState(() {
        for (final file in result.files) {
          if (_files.length >= 6) break;
          if (_files.any((f) => f.path == file.path)) continue;
          _files.add(file);
        }
      });
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '选择附件失败');
    }
  }

  Future<void> _submit() async {
    final description = _descCtrl.text.trim();
    if (description.isEmpty) {
      await showErrorDialog(context, '请填写反馈描述', title: '无法提交');
      return;
    }
    setState(() => _submitting = true);
    try {
      final detail = await context.read<VpnService>().createFeedback(
            title: _titleCtrl.text.trim(),
            description: description,
            filePaths: _files
                .map((f) => f.path)
                .whereType<String>()
                .toList(growable: false),
          );
      if (!mounted) return;
      Navigator.of(context).pop(detail);
    } catch (e) {
      if (!mounted) return;
      setState(() => _submitting = false);
      await showErrorDialog(context, e, title: '提交反馈失败');
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final bottomInset = MediaQuery.of(context).viewInsets.bottom;

    return Padding(
      padding: EdgeInsets.fromLTRB(16, 0, 16, bottomInset + 16),
      child: SingleChildScrollView(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('提交反馈',
                style: TextStyle(fontSize: 17, fontWeight: FontWeight.w600)),
            const SizedBox(height: 4),
            Text(
              '可上传图片、视频或文件，我们会尽快处理',
              style: TextStyle(
                fontSize: 11.5,
                color: scheme.onSurface.withValues(alpha: 0.5),
              ),
            ),
            const SizedBox(height: 14),
            TextField(
              controller: _titleCtrl,
              maxLength: 128,
              decoration: const InputDecoration(
                labelText: '标题（可选）',
                prefixIcon: Icon(Icons.title, size: 19),
              ),
            ),
            const SizedBox(height: 4),
            TextField(
              controller: _descCtrl,
              minLines: 4,
              maxLines: 8,
              maxLength: 5000,
              decoration: const InputDecoration(
                labelText: '反馈描述（必填）',
                alignLabelWithHint: true,
                hintText: '请详细描述遇到的问题或建议...',
              ),
            ),
            const SizedBox(height: 8),
            OutlinedButton.icon(
              onPressed: _submitting ? null : _pickFiles,
              icon: const Icon(Icons.attach_file, size: 18),
              label: Text('添加附件（${_files.length}/6）'),
            ),
            if (_files.isNotEmpty) ...[
              const SizedBox(height: 8),
              Wrap(
                spacing: 8,
                runSpacing: 8,
                children: [
                  for (final file in _files)
                    InputChip(
                      label: Text(
                        file.name,
                        style: const TextStyle(fontSize: 11),
                      ),
                      onDeleted: _submitting
                          ? null
                          : () => setState(() => _files.remove(file)),
                    ),
                ],
              ),
            ],
            const SizedBox(height: 16),
            FilledButton.icon(
              onPressed: _submitting ? null : _submit,
              icon: _submitting
                  ? const SizedBox(
                      width: 16,
                      height: 16,
                      child: CircularProgressIndicator(strokeWidth: 2),
                    )
                  : const Icon(Icons.send, size: 18),
              label: Text(_submitting ? '提交中...' : '提交反馈'),
              style: FilledButton.styleFrom(
                minimumSize: const Size.fromHeight(44),
              ),
            ),
          ],
        ),
      ),
    );
  }
}

/// 反馈详情页：消息时间线 + 回复
class FeedbackDetailPage extends StatefulWidget {
  const FeedbackDetailPage({super.key, required this.feedbackId});

  final int feedbackId;

  @override
  State<FeedbackDetailPage> createState() => _FeedbackDetailPageState();
}

class _FeedbackDetailPageState extends State<FeedbackDetailPage> {
  final _replyCtrl = TextEditingController();
  final List<PlatformFile> _replyFiles = [];

  FeedbackDetail? _detail;
  bool _loading = true;
  bool _sending = false;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  @override
  void dispose() {
    _replyCtrl.dispose();
    super.dispose();
  }

  Future<void> _load() async {
    if (!mounted) return;
    setState(() => _loading = true);
    try {
      final detail =
          await context.read<VpnService>().getFeedback(widget.feedbackId);
      if (!mounted) return;
      setState(() {
        _detail = detail;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() => _loading = false);
      await showErrorDialog(context, e, title: '获取反馈详情失败');
    }
  }

  Future<void> _pickReplyFiles() async {
    try {
      final result = await FilePicker.platform.pickFiles(allowMultiple: true);
      if (result == null || !mounted) return;
      setState(() {
        for (final file in result.files) {
          if (_replyFiles.length >= 6) break;
          if (_replyFiles.any((f) => f.path == file.path)) continue;
          _replyFiles.add(file);
        }
      });
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '选择附件失败');
    }
  }

  Future<void> _send() async {
    final content = _replyCtrl.text.trim();
    if (content.isEmpty) {
      await showErrorDialog(context, '请填写回复内容', title: '无法发送');
      return;
    }
    setState(() => _sending = true);
    try {
      final detail = await context.read<VpnService>().replyFeedback(
            id: widget.feedbackId,
            content: content,
            filePaths: _replyFiles
                .map((f) => f.path)
                .whereType<String>()
                .toList(growable: false),
          );
      if (!mounted) return;
      setState(() {
        _detail = detail;
        _replyCtrl.clear();
        _replyFiles.clear();
        _sending = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() => _sending = false);
      await showErrorDialog(context, e, title: '发送失败');
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final detail = _detail;
    final closed = detail?.status == FeedbackStatus.closed;

    return Scaffold(
      appBar: AppBar(
        title: Text(detail?.displayTitle ?? '反馈详情'),
        actions: [
          IconButton(
            tooltip: '刷新',
            onPressed: _loading ? null : _load,
            icon: const Icon(Icons.refresh, size: 20),
          ),
        ],
      ),
      body: _loading && detail == null
          ? const Center(child: CircularProgressIndicator())
          : detail == null
              ? const Center(child: Text('反馈不存在或已被删除'))
              : Column(
                  children: [
                    Expanded(
                      child: ListView(
                        padding: const EdgeInsets.fromLTRB(16, 12, 16, 12),
                        children: [
                          Row(
                            children: [
                              Container(
                                padding: const EdgeInsets.symmetric(
                                    horizontal: 8, vertical: 2),
                                decoration: BoxDecoration(
                                  color: scheme.primary.withValues(alpha: 0.12),
                                  borderRadius: BorderRadius.circular(20),
                                ),
                                child: Text(
                                  detail.status.label,
                                  style: TextStyle(
                                      fontSize: 10, color: scheme.primary),
                                ),
                              ),
                              const Spacer(),
                              Text(
                                '提交于 ${_formatTime(detail.createdAt)}',
                                style: TextStyle(
                                  fontSize: 10.5,
                                  color:
                                      scheme.onSurface.withValues(alpha: 0.45),
                                ),
                              ),
                            ],
                          ),
                          const SizedBox(height: 12),
                          for (final message in detail.messages)
                            _MessageCard(
                              message: message,
                              onAttachment: (att) =>
                                  _openAttachment(context, att),
                            ),
                        ],
                      ),
                    ),
                    if (!closed)
                      _ReplyComposer(
                        controller: _replyCtrl,
                        files: _replyFiles,
                        sending: _sending,
                        onPickFiles: _pickReplyFiles,
                        onRemoveFile: (file) =>
                            setState(() => _replyFiles.remove(file)),
                        onSend: _send,
                      ),
                  ],
                ),
    );
  }

  Future<void> _openAttachment(
      BuildContext context, FeedbackAttachment attachment) async {
    try {
      final path = await context
          .read<VpnService>()
          .downloadFeedbackAttachment(attachment.id);
      final result = await OpenFilex.open(path);
      if (result.type != ResultType.done && context.mounted) {
        await showErrorDialog(
          context,
          '附件已下载到 $path，但系统无法打开该文件类型',
          title: '无法打开附件',
        );
      }
    } catch (e) {
      if (!context.mounted) return;
      await showErrorDialog(context, e, title: '下载附件失败');
    }
  }
}

class _MessageCard extends StatelessWidget {
  const _MessageCard({required this.message, required this.onAttachment});

  final FeedbackMessage message;
  final ValueChanged<FeedbackAttachment> onAttachment;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final isAdmin = message.isAdmin;

    return Container(
      margin: const EdgeInsets.only(bottom: 10),
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: isAdmin
            ? scheme.primary.withValues(alpha: 0.06)
            : scheme.onSurface.withValues(alpha: 0.035),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(
          color: isAdmin
              ? scheme.primary.withValues(alpha: 0.22)
              : scheme.onSurface.withValues(alpha: 0.07),
        ),
      ),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            children: [
              Icon(
                isAdmin ? Icons.support_agent : Icons.person_outline,
                size: 14,
                color: isAdmin
                    ? scheme.primary
                    : scheme.onSurface.withValues(alpha: 0.5),
              ),
              const SizedBox(width: 5),
              Text(
                isAdmin ? '管理员回复' : '我',
                style: TextStyle(
                  fontSize: 11,
                  fontWeight: FontWeight.w600,
                  color: isAdmin
                      ? scheme.primary
                      : scheme.onSurface.withValues(alpha: 0.6),
                ),
              ),
              const Spacer(),
              Text(
                _formatTime(message.createdAt),
                style: TextStyle(
                  fontSize: 10,
                  color: scheme.onSurface.withValues(alpha: 0.4),
                ),
              ),
            ],
          ),
          const SizedBox(height: 6),
          SelectableText(
            message.content,
            style: const TextStyle(fontSize: 13, height: 1.5),
          ),
          if (message.attachments.isNotEmpty) ...[
            const SizedBox(height: 8),
            Wrap(
              spacing: 8,
              runSpacing: 8,
              children: [
                for (final attachment in message.attachments)
                  _AttachmentChip(
                    attachment: attachment,
                    onTap: () => onAttachment(attachment),
                  ),
              ],
            ),
          ],
        ],
      ),
    );
  }
}

class _AttachmentChip extends StatelessWidget {
  const _AttachmentChip({required this.attachment, required this.onTap});

  final FeedbackAttachment attachment;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final icon = attachment.isImage
        ? Icons.image_outlined
        : attachment.isVideo
            ? Icons.videocam_outlined
            : Icons.insert_drive_file_outlined;

    return InkWell(
      borderRadius: BorderRadius.circular(10),
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 8),
        decoration: BoxDecoration(
          color: scheme.onSurface.withValues(alpha: 0.05),
          borderRadius: BorderRadius.circular(10),
        ),
        child: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(icon, size: 16, color: scheme.primary),
            const SizedBox(width: 6),
            ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 150),
              child: Text(
                attachment.fileName,
                maxLines: 1,
                overflow: TextOverflow.ellipsis,
                style: const TextStyle(fontSize: 11),
              ),
            ),
            const SizedBox(width: 6),
            Text(
              formatBytes(attachment.fileSize),
              style: TextStyle(
                fontSize: 9.5,
                color: scheme.onSurface.withValues(alpha: 0.4),
              ),
            ),
            const SizedBox(width: 4),
            Icon(Icons.download_outlined,
                size: 14,
                color: scheme.onSurface.withValues(alpha: 0.5)),
          ],
        ),
      ),
    );
  }
}

class _ReplyComposer extends StatelessWidget {
  const _ReplyComposer({
    required this.controller,
    required this.files,
    required this.sending,
    required this.onPickFiles,
    required this.onRemoveFile,
    required this.onSend,
  });

  final TextEditingController controller;
  final List<PlatformFile> files;
  final bool sending;
  final VoidCallback onPickFiles;
  final ValueChanged<PlatformFile> onRemoveFile;
  final VoidCallback onSend;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;

    return Container(
      decoration: BoxDecoration(
        color: Theme.of(context).cardColor,
        border: Border(
          top: BorderSide(color: scheme.onSurface.withValues(alpha: 0.08)),
        ),
      ),
      padding: const EdgeInsets.fromLTRB(12, 8, 12, 12),
      child: SafeArea(
        top: false,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            if (files.isNotEmpty)
              Padding(
                padding: const EdgeInsets.only(bottom: 6),
                child: Align(
                  alignment: Alignment.centerLeft,
                  child: Wrap(
                    spacing: 6,
                    runSpacing: 6,
                    children: [
                      for (final file in files)
                        InputChip(
                          label: Text(file.name,
                              style: const TextStyle(fontSize: 10.5)),
                          onDeleted:
                              sending ? null : () => onRemoveFile(file),
                        ),
                    ],
                  ),
                ),
              ),
            Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                IconButton(
                  tooltip: '添加附件',
                  onPressed: sending ? null : onPickFiles,
                  icon: const Icon(Icons.attach_file, size: 20),
                ),
                Expanded(
                  child: TextField(
                    controller: controller,
                    minLines: 1,
                    maxLines: 4,
                    decoration: const InputDecoration(
                      hintText: '补充说明或回复...',
                      isDense: true,
                    ),
                  ),
                ),
                const SizedBox(width: 8),
                IconButton.filled(
                  onPressed: sending ? null : onSend,
                  icon: sending
                      ? const SizedBox(
                          width: 16,
                          height: 16,
                          child: CircularProgressIndicator(strokeWidth: 2),
                        )
                      : const Icon(Icons.send, size: 18),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

String _formatTime(DateTime? time) {
  if (time == null) return '—';
  String two(int v) => v.toString().padLeft(2, '0');
  return '${time.year}-${two(time.month)}-${two(time.day)} '
      '${two(time.hour)}:${two(time.minute)}';
}
