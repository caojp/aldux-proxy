import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:provider/provider.dart';

import '../services/log_store.dart';
import '../services/vpn_service.dart';
import '../widgets/app_dialogs.dart';

/// 日志页：搜索、级别筛选、自动滚动、导出与清空。
class LogsPage extends StatefulWidget {
  const LogsPage({super.key});

  @override
  State<LogsPage> createState() => _LogsPageState();
}

class _LogsPageState extends State<LogsPage> {
  static const _levels = ['ALL', 'DEBUG', 'INFO', 'WARN', 'ERROR'];

  final _searchCtrl = TextEditingController();
  final _scrollCtrl = ScrollController();

  String _level = 'ALL';
  bool _autoScroll = true;

  @override
  void initState() {
    super.initState();
    _searchCtrl.addListener(() => setState(() {}));
  }

  @override
  void dispose() {
    _searchCtrl.dispose();
    _scrollCtrl.dispose();
    super.dispose();
  }

  List<LogEntry> _filtered(List<LogEntry> entries) {
    final keyword = _searchCtrl.text.trim().toLowerCase();
    return entries.where((e) {
      if (_level != 'ALL' && e.level != _level) return false;
      if (keyword.isEmpty) return true;
      return e.message.toLowerCase().contains(keyword) ||
          e.level.toLowerCase().contains(keyword);
    }).toList();
  }

  void _scrollToBottom() {
    if (!_scrollCtrl.hasClients) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!_scrollCtrl.hasClients) return;
      _scrollCtrl.jumpTo(_scrollCtrl.position.maxScrollExtent);
    });
  }

  Future<void> _export(LogStore store) async {
    if (store.isEmpty) {
      await showNoticeDialog(context, '当前没有日志可导出', title: '暂无日志');
      return;
    }
    try {
      final path = await context.read<VpnService>().exportLogs();
      if (!mounted) return;
      await showDialog<void>(
        context: context,
        builder: (ctx) => AlertDialog(
          title: const Text('导出成功'),
          content: Column(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const Text('日志已写入以下文件：', style: TextStyle(fontSize: 13)),
              const SizedBox(height: 8),
              SelectableText(
                path.isEmpty ? '（未获取到路径）' : path,
                style: const TextStyle(fontSize: 11, fontFamily: 'monospace'),
              ),
            ],
          ),
          actions: [
            TextButton(
              onPressed: () async {
                await Clipboard.setData(
                    ClipboardData(text: store.exportText()));
                if (ctx.mounted) Navigator.pop(ctx);
                _toast('日志内容已复制到剪贴板');
              },
              child: const Text('复制内容'),
            ),
            FilledButton(
              onPressed: () => Navigator.pop(ctx),
              child: const Text('知道了'),
            ),
          ],
        ),
      );
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '导出失败');
    }
  }

  Future<void> _clear(LogStore store) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('清空日志'),
        content: const Text('确定要清空当前所有日志吗？此操作不可恢复。'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('清空'),
          ),
        ],
      ),
    );
    if (ok == true) {
      store.clear();
      _toast('日志已清空');
    }
  }

  void _toast(String message) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(message)),
    );
  }

  @override
  Widget build(BuildContext context) {
    final store = context.watch<LogStore>();
    final scheme = Theme.of(context).colorScheme;
    final entries = _filtered(store.entries);

    if (_autoScroll && entries.isNotEmpty) {
      _scrollToBottom();
    }

    return Column(
      children: [
        // 工具栏
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 10, 16, 8),
          child: Column(
            children: [
              Row(
                children: [
                  Expanded(
                    child: TextField(
                      controller: _searchCtrl,
                      style: const TextStyle(fontSize: 13),
                      decoration: InputDecoration(
                        hintText: '搜索日志内容',
                        prefixIcon: const Icon(Icons.search, size: 19),
                        suffixIcon: _searchCtrl.text.isEmpty
                            ? null
                            : IconButton(
                                onPressed: () => _searchCtrl.clear(),
                                icon: const Icon(Icons.close, size: 18),
                              ),
                        contentPadding:
                            const EdgeInsets.symmetric(vertical: 10),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  IconButton(
                    tooltip: '导出日志',
                    onPressed: () => _export(store),
                    icon: const Icon(Icons.download_outlined, size: 21),
                  ),
                  IconButton(
                    tooltip: '清空日志',
                    onPressed: () => _clear(store),
                    icon: const Icon(Icons.delete_outline, size: 21),
                  ),
                ],
              ),
              const SizedBox(height: 8),
              SingleChildScrollView(
                scrollDirection: Axis.horizontal,
                child: Row(
                  children: [
                    for (final level in _levels)
                      Padding(
                        padding: const EdgeInsets.only(right: 8),
                        child: _LevelChip(
                          label: level,
                          selected: _level == level,
                          color: _levelColor(level),
                          onTap: () => setState(() => _level = level),
                        ),
                      ),
                  ],
                ),
              ),
              const SizedBox(height: 2),
              Row(
                children: [
                  Text(
                    '共 ${entries.length} 条',
                    style: TextStyle(
                      fontSize: 11,
                      color: scheme.onSurface.withValues(alpha: 0.4),
                    ),
                  ),
                  if (store.entries.length >= LogStore.maxEntries) ...[
                    const SizedBox(width: 8),
                    Text(
                      '仅保留最近 ${LogStore.maxEntries} 条',
                      style: TextStyle(
                        fontSize: 10,
                        color: scheme.onSurface.withValues(alpha: 0.35),
                      ),
                    ),
                  ],
                  const Spacer(),
                  Text(
                    '自动滚动',
                    style: TextStyle(
                      fontSize: 11,
                      color: scheme.onSurface.withValues(alpha: 0.5),
                    ),
                  ),
                  Transform.scale(
                    scale: 0.8,
                    child: Switch(
                      value: _autoScroll,
                      onChanged: (v) {
                        setState(() => _autoScroll = v);
                        if (v) _scrollToBottom();
                      },
                      materialTapTargetSize:
                          MaterialTapTargetSize.shrinkWrap,
                    ),
                  ),
                ],
              ),
            ],
          ),
        ),
        const SizedBox(height: 2),
        Expanded(
          child: entries.isEmpty
              ? Center(
                  child: Column(
                    mainAxisSize: MainAxisSize.min,
                    children: [
                      Icon(Icons.receipt_long_outlined,
                          size: 42,
                          color: scheme.onSurface.withValues(alpha: 0.2)),
                      const SizedBox(height: 10),
                      Text(
                        store.isEmpty ? '暂无日志' : '没有匹配的日志',
                        style: TextStyle(
                          fontSize: 13,
                          color: scheme.onSurface.withValues(alpha: 0.4),
                        ),
                      ),
                    ],
                  ),
                )
              : ListView.builder(
                  controller: _scrollCtrl,
                  padding: const EdgeInsets.fromLTRB(16, 4, 16, 20),
                  itemCount: entries.length,
                  itemBuilder: (_, index) {
                    final entry = entries[index];
                    return _LogRow(entry: entry);
                  },
                ),
        ),
      ],
    );
  }

  Color _levelColor(String level) {
    switch (level) {
      case 'ERROR':
        return const Color(0xFFEF4444);
      case 'WARN':
        return const Color(0xFFF59E0B);
      case 'INFO':
        return const Color(0xFF3B82F6);
      case 'DEBUG':
        return const Color(0xFF94A3B8);
      default:
        return const Color(0xFF6366F1);
    }
  }
}

class _LevelChip extends StatelessWidget {
  const _LevelChip({
    required this.label,
    required this.selected,
    required this.color,
    required this.onTap,
  });

  final String label;
  final bool selected;
  final Color color;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return GestureDetector(
      onTap: onTap,
      child: Container(
        padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
        decoration: BoxDecoration(
          color: selected
              ? color.withValues(alpha: 0.16)
              : scheme.onSurface.withValues(alpha: 0.05),
          borderRadius: BorderRadius.circular(8),
          border: Border.all(
            color: selected
                ? color.withValues(alpha: 0.45)
                : Colors.transparent,
          ),
        ),
        child: Text(
          label,
          style: TextStyle(
            fontSize: 10.5,
            fontWeight: selected ? FontWeight.w600 : FontWeight.w400,
            color: selected ? color : scheme.onSurface.withValues(alpha: 0.55),
          ),
        ),
      ),
    );
  }
}

class _LogRow extends StatelessWidget {
  const _LogRow({required this.entry});

  final LogEntry entry;

  Color get _color {
    switch (entry.level) {
      case 'ERROR':
        return const Color(0xFFEF4444);
      case 'WARN':
        return const Color(0xFFF59E0B);
      case 'INFO':
        return const Color(0xFF3B82F6);
      case 'DEBUG':
        return const Color(0xFF94A3B8);
      default:
        return const Color(0xFF6366F1);
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 3),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            entry.formattedTime,
            style: TextStyle(
              fontSize: 10.5,
              fontFamily: 'monospace',
              color: scheme.onSurface.withValues(alpha: 0.35),
            ),
          ),
          const SizedBox(width: 8),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 5, vertical: 1),
            decoration: BoxDecoration(
              color: _color.withValues(alpha: 0.12),
              borderRadius: BorderRadius.circular(4),
            ),
            child: Text(
              entry.level,
              style: TextStyle(
                fontSize: 9,
                fontWeight: FontWeight.w600,
                color: _color,
              ),
            ),
          ),
          const SizedBox(width: 8),
          Expanded(
            child: SelectableText(
              entry.message,
              style: TextStyle(
                fontSize: 11.5,
                height: 1.45,
                fontFamily: 'monospace',
                color: scheme.onSurface.withValues(alpha: 0.8),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
