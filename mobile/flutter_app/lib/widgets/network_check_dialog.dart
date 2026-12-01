import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:provider/provider.dart';

import '../models/network_check.dart';
import '../services/vpn_service.dart';
import 'app_dialogs.dart';

/// 网络检查 / 修复对话框
///
/// 打开即自动检测；可对 VPN/TUN 残留执行一键修复，并支持复制诊断报告。
class NetworkCheckDialog extends StatefulWidget {
  const NetworkCheckDialog({super.key});

  static Future<void> show(BuildContext context) {
    return showDialog<void>(
      context: context,
      barrierDismissible: false,
      builder: (_) => const NetworkCheckDialog(),
    );
  }

  @override
  State<NetworkCheckDialog> createState() => _NetworkCheckDialogState();
}

class _NetworkCheckDialogState extends State<NetworkCheckDialog> {
  CheckReport? _report;
  bool _running = true;
  bool _repairing = false;
  final Set<String> _fixing = {};
  final List<String> _notes = [];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _runCheck());
  }

  Future<void> _runCheck() async {
    if (!mounted) return;
    setState(() {
      _running = true;
      _notes.clear();
    });
    final vpn = context.read<VpnService>();
    try {
      final report = await vpn.networkCheck();
      if (!mounted) return;
      setState(() {
        _report = report;
        _running = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _report = CheckReport(items: [
          CheckItem(
            id: 'fatal',
            name: '执行检查失败',
            status: CheckStatus.error,
            message: friendlyError(e),
          ),
        ]);
        _running = false;
      });
    }
  }

  Future<void> _repairAll() async {
    final vpn = context.read<VpnService>();
    setState(() => _repairing = true);
    try {
      final report = await vpn.repairNetwork();
      if (!mounted) return;
      setState(() {
        _report = report;
        _notes.add('已执行一键修复：停止 VPN、断开节点并清理 TUN 状态');
      });
    } catch (e) {
      if (!mounted) return;
      setState(() => _notes.add('修复失败：${friendlyError(e)}'));
      await showErrorDialog(context, e, title: '修复失败');
    } finally {
      if (mounted) setState(() => _repairing = false);
    }
  }

  Future<void> _fixItem(CheckItem item) async {
    if (item.id == 'vpn_permission' || item.id == 'vpn_service' ||
        item.id == 'tun_interface') {
      setState(() => _fixing.add(item.id));
      try {
        final report = await context.read<VpnService>().repairNetwork();
        if (!mounted) return;
        setState(() {
          _report = report;
          _notes.add('已修复「${item.name}」');
        });
      } catch (e) {
        if (!mounted) return;
        setState(() => _notes.add('修复「${item.name}」失败：${friendlyError(e)}'));
        await showErrorDialog(context, e, title: '修复「${item.name}」失败');
      } finally {
        if (mounted) setState(() => _fixing.remove(item.id));
      }
      return;
    }
    setState(() => _notes.add('「${item.name}」不支持自动修复，请按说明人工排查'));
  }

  Future<void> _copyReport() async {
    final report = _report;
    if (report == null) return;
    await Clipboard.setData(ClipboardData(text: report.toText()));
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text('诊断报告已复制')),
    );
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final report = _report;
    final busy = _running || _repairing || _fixing.isNotEmpty;

    return Dialog(
      insetPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 24),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 520, maxHeight: 640),
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            // 标题栏
            Padding(
              padding: const EdgeInsets.fromLTRB(20, 18, 12, 12),
              child: Row(
                children: [
                  Container(
                    width: 40,
                    height: 40,
                    decoration: BoxDecoration(
                      color: scheme.primary.withValues(alpha: 0.12),
                      borderRadius: BorderRadius.circular(12),
                    ),
                    child: Icon(Icons.wifi_tethering, color: scheme.primary, size: 20),
                  ),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text('网络环境检查',
                            style: TextStyle(
                                fontSize: 16, fontWeight: FontWeight.w600)),
                        Text(
                          _running
                              ? '正在逐项检测...'
                              : '检测于 ${report?.checkedAt.toString().split('.').first ?? '-'}',
                          style: TextStyle(
                            fontSize: 11,
                            color: scheme.onSurface.withValues(alpha: 0.5),
                          ),
                        ),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: '关闭',
                    icon: const Icon(Icons.close, size: 20),
                    onPressed: () => Navigator.of(context).pop(),
                  ),
                ],
              ),
            ),
            const Divider(height: 1),

            // 操作栏
            Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
              child: Row(
                children: [
                  Expanded(
                    child: FilledButton.icon(
                      onPressed: busy || report == null ? null : _repairAll,
                      icon: _repairing
                          ? const SizedBox(
                              width: 16,
                              height: 16,
                              child: CircularProgressIndicator(strokeWidth: 2),
                            )
                          : const Icon(Icons.build_outlined, size: 18),
                      label: Text(_repairing ? '修复中...' : '一键修复'),
                      style: FilledButton.styleFrom(
                        minimumSize: const Size.fromHeight(40),
                      ),
                    ),
                  ),
                  const SizedBox(width: 8),
                  OutlinedButton.icon(
                    onPressed: busy ? null : _runCheck,
                    icon: const Icon(Icons.refresh, size: 18),
                    label: const Text('重新检查'),
                    style: OutlinedButton.styleFrom(
                      minimumSize: const Size(0, 40),
                    ),
                  ),
                  const SizedBox(width: 8),
                  IconButton(
                    tooltip: '复制报告',
                    onPressed: report == null ? null : _copyReport,
                    icon: const Icon(Icons.copy_all_outlined, size: 20),
                  ),
                ],
              ),
            ),

            if (report != null)
              Padding(
                padding: const EdgeInsets.symmetric(horizontal: 16),
                child: Row(
                  children: [
                    _summaryChip('正常', report.count(CheckStatus.success),
                        CheckStatus.success),
                    const SizedBox(width: 8),
                    _summaryChip('警告', report.count(CheckStatus.warning),
                        CheckStatus.warning),
                    const SizedBox(width: 8),
                    _summaryChip('失败', report.count(CheckStatus.error),
                        CheckStatus.error),
                    const SizedBox(width: 8),
                    _summaryChip('提示', report.count(CheckStatus.info),
                        CheckStatus.info),
                  ],
                ),
              ),

            if (_notes.isNotEmpty)
              Container(
                width: double.infinity,
                margin: const EdgeInsets.fromLTRB(16, 10, 16, 0),
                padding: const EdgeInsets.all(10),
                decoration: BoxDecoration(
                  color: scheme.primary.withValues(alpha: 0.08),
                  borderRadius: BorderRadius.circular(10),
                ),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    for (final note in _notes)
                      Padding(
                        padding: const EdgeInsets.symmetric(vertical: 2),
                        child: Text(note, style: const TextStyle(fontSize: 12)),
                      ),
                  ],
                ),
              ),

            // 检查项列表
            Expanded(
              child: _running && report == null
                  ? Center(
                      child: Column(
                        mainAxisSize: MainAxisSize.min,
                        children: [
                          CircularProgressIndicator(color: scheme.primary),
                          const SizedBox(height: 14),
                          Text('正在检测，可能需要几秒钟...',
                              style: TextStyle(
                                  fontSize: 13,
                                  color:
                                      scheme.onSurface.withValues(alpha: 0.55))),
                        ],
                      ),
                    )
                  : ListView.separated(
                      padding: const EdgeInsets.all(16),
                      itemCount: report?.items.length ?? 0,
                      separatorBuilder: (_, __) => const SizedBox(height: 8),
                      itemBuilder: (_, index) {
                        final item = report!.items[index];
                        return _itemCard(item, scheme);
                      },
                    ),
            ),

            const Divider(height: 1),
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 10, 16, 14),
              child: Row(
                children: [
                  Expanded(
                    child: Text(
                      report == null
                          ? ''
                          : report.problemCount > 0
                              ? report.fixableCount > 0
                                  ? '存在 ${report.problemCount} 个异常项，其中 ${report.fixableCount} 个可一键修复'
                                  : '存在 ${report.problemCount} 个异常项，请按说明排查'
                              : '各项检查正常，无需修复',
                      style: TextStyle(
                        fontSize: 11,
                        color: scheme.onSurface.withValues(alpha: 0.55),
                      ),
                    ),
                  ),
                  TextButton(
                    onPressed: () => Navigator.of(context).pop(),
                    child: const Text('完成'),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _summaryChip(String label, int count, CheckStatus status) {
    final color = _statusColor(status);
    return Expanded(
      child: Container(
        padding: const EdgeInsets.symmetric(vertical: 8),
        decoration: BoxDecoration(
          color: color.withValues(alpha: 0.10),
          borderRadius: BorderRadius.circular(10),
          border: Border.all(color: color.withValues(alpha: 0.3)),
        ),
        child: Column(
          children: [
            Text(label,
                style: TextStyle(fontSize: 10, color: color)),
            Text('$count',
                style: TextStyle(
                    fontSize: 15, fontWeight: FontWeight.w600, color: color)),
          ],
        ),
      ),
    );
  }

  Widget _itemCard(CheckItem item, ColorScheme scheme) {
    final color = _statusColor(item.status);
    final icon = switch (item.status) {
      CheckStatus.success => Icons.check_circle_outline,
      CheckStatus.warning => Icons.warning_amber_rounded,
      CheckStatus.error => Icons.error_outline,
      CheckStatus.info => Icons.info_outline,
    };
    final fixing = _fixing.contains(item.id);

    return Container(
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: scheme.onSurface.withValues(alpha: 0.03),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: scheme.onSurface.withValues(alpha: 0.06)),
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Icon(icon, color: color, size: 20),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Row(
                  children: [
                    Expanded(
                      child: Text(item.name,
                          style: const TextStyle(
                              fontSize: 13, fontWeight: FontWeight.w600)),
                    ),
                    if (item.durationMs > 0)
                      Text('${item.durationMs}ms',
                          style: TextStyle(
                              fontSize: 10,
                              color:
                                  scheme.onSurface.withValues(alpha: 0.4))),
                  ],
                ),
                if (item.value.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 2),
                    child: Text(item.value,
                        style: TextStyle(
                            fontSize: 12,
                            color: scheme.onSurface.withValues(alpha: 0.65))),
                  ),
                if (item.message.isNotEmpty)
                  Padding(
                    padding: const EdgeInsets.only(top: 3),
                    child: Text(item.message,
                        style: TextStyle(
                          fontSize: 11,
                          height: 1.45,
                          color: color.withValues(alpha: 0.9),
                        )),
                  ),
              ],
            ),
          ),
          if (item.fixable &&
              (item.status == CheckStatus.warning ||
                  item.status == CheckStatus.error))
            Padding(
              padding: const EdgeInsets.only(left: 8),
              child: TextButton(
                onPressed: fixing ? null : () => _fixItem(item),
                style: TextButton.styleFrom(
                  minimumSize: const Size(0, 32),
                  padding: const EdgeInsets.symmetric(horizontal: 10),
                  foregroundColor: color,
                ),
                child: fixing
                    ? const SizedBox(
                        width: 14,
                        height: 14,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Text('修复', style: TextStyle(fontSize: 12)),
              ),
            ),
        ],
      ),
    );
  }

  Color _statusColor(CheckStatus status) {
    switch (status) {
      case CheckStatus.success:
        return const Color(0xFF10B981);
      case CheckStatus.warning:
        return const Color(0xFFF59E0B);
      case CheckStatus.error:
        return const Color(0xFFEF4444);
      case CheckStatus.info:
        return const Color(0xFF3B82F6);
    }
  }
}
