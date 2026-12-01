import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';
import 'package:provider/provider.dart';

import '../models/network_check.dart';
import '../services/vpn_service.dart';
import '../widgets/app_dialogs.dart';

/// 功能特性 & 关于页
class AboutPage extends StatefulWidget {
  const AboutPage({super.key});

  @override
  State<AboutPage> createState() => _AboutPageState();
}

class _AboutPageState extends State<AboutPage> {
  bool _checking = false;
  AppUpdateInfo? _update;

  static const _features = <(IconData, String, String)>[
    (
      Icons.shield_moon_outlined,
      '全局加密代理',
      '基于 TUN 接管全部流量，所有应用自动走安全隧道'
    ),
    (
      Icons.hub_outlined,
      '多节点切换',
      '支持多节点，默认选中最优节点，一键切换不中断使用'
    ),
    (
      Icons.speed_outlined,
      '实时流量统计',
      '上下行速率、已用/剩余/总流量与到期时间一目了然'
    ),
    (
      Icons.receipt_long_outlined,
      '日志中心',
      '支持搜索、级别筛选、自动滚动、导出与清空'
    ),
    (
      Icons.build_circle_outlined,
      '网络自检修复',
      '检测 VPN/TUN 残留并逐项修复，避免异常断网'
    ),
    (
      Icons.palette_outlined,
      '深浅主题',
      '登录前后均可切换深色 / 亮色 / 跟随系统'
    ),
    (
      Icons.lock_outline,
      '安全存储',
      '记住密码使用系统安全存储，不在本地明文保存'
    ),
    (
      Icons.system_update_outlined,
      '版本更新检测',
      '自动对比服务端最新版本，及时获取新功能'
    ),
  ];

  Future<void> _checkUpdate() async {
    setState(() => _checking = true);
    try {
      final info = await context.read<VpnService>().checkAppUpdate();
      if (!mounted) return;
      setState(() => _update = info);
      if (info.hasUpdate) {
        await _showUpdateDialog(info);
      } else {
        await showNoticeDialog(
          context,
          '当前已是最新版本 v${info.current}',
          title: '检测更新',
        );
      }
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '检查更新失败');
    } finally {
      if (mounted) setState(() => _checking = false);
    }
  }

  Future<void> _showUpdateDialog(AppUpdateInfo info) {
    return showDialog<void>(
      context: context,
      barrierDismissible: false,
      builder: (ctx) => AlertDialog(
        title: const Text('发现新版本'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('当前版本：v${info.current}'),
            const SizedBox(height: 4),
            Text('最新版本：v${info.latest}',
                style: const TextStyle(fontWeight: FontWeight.w600)),
            if (info.notes.isNotEmpty) ...[
              const SizedBox(height: 12),
              const Text('更新说明', style: TextStyle(fontSize: 12)),
              const SizedBox(height: 4),
              Text(info.notes,
                  style: TextStyle(
                    fontSize: 12,
                    color: Theme.of(ctx)
                        .colorScheme
                        .onSurface
                        .withValues(alpha: 0.7),
                  )),
            ],
            if (info.downloadUrl.isNotEmpty) ...[
              const SizedBox(height: 12),
              SelectableText(
                info.downloadUrl,
                style: const TextStyle(fontSize: 11, fontFamily: 'monospace'),
              ),
            ],
          ],
        ),
        actions: [
          if (info.downloadUrl.isNotEmpty)
            TextButton(
              onPressed: () async {
                await Clipboard.setData(
                    ClipboardData(text: info.downloadUrl));
                if (ctx.mounted) Navigator.pop(ctx);
                _toast('下载地址已复制');
              },
              child: const Text('复制下载地址'),
            ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('知道了'),
          ),
        ],
      ),
    );
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg)),
    );
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final vpn = context.watch<VpnService>();

    return Scaffold(
      appBar: AppBar(title: const Text('功能特性')),
      body: ListView(
        padding: const EdgeInsets.fromLTRB(16, 8, 16, 28),
        children: [
          Card(
            child: Padding(
              padding: const EdgeInsets.all(20),
              child: Column(
                children: [
                  Container(
                    width: 68,
                    height: 68,
                    decoration: BoxDecoration(
                      color: scheme.primary,
                      borderRadius: BorderRadius.circular(20),
                    ),
                    child: Icon(Icons.shield_rounded,
                        size: 36, color: scheme.onPrimary),
                  ),
                  const SizedBox(height: 14),
                  const Text('Aldux Proxy',
                      style: TextStyle(
                          fontSize: 19, fontWeight: FontWeight.w700)),
                  const SizedBox(height: 4),
                  Text(
                    '版本 v${vpn.appVersion}',
                    style: TextStyle(
                      fontSize: 12,
                      color: scheme.onSurface.withValues(alpha: 0.5),
                    ),
                  ),
                  const SizedBox(height: 12),
                  Text(
                    '安全、快速、稳定的代理客户端\n为你提供可靠的安全隧道连接',
                    textAlign: TextAlign.center,
                    style: TextStyle(
                      fontSize: 12,
                      height: 1.6,
                      color: scheme.onSurface.withValues(alpha: 0.6),
                    ),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 16),
          const Padding(
            padding: EdgeInsets.only(left: 4, bottom: 10),
            child: Text('功能特性',
                style: TextStyle(fontSize: 15, fontWeight: FontWeight.w600)),
          ),
          for (final feature in _features)
            Padding(
              padding: const EdgeInsets.only(bottom: 10),
              child: Card(
                margin: EdgeInsets.zero,
                child: Padding(
                  padding: const EdgeInsets.all(14),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Container(
                        width: 38,
                        height: 38,
                        decoration: BoxDecoration(
                          color: scheme.primary.withValues(alpha: 0.10),
                          borderRadius: BorderRadius.circular(11),
                        ),
                        child: Icon(feature.$1,
                            size: 19, color: scheme.primary),
                      ),
                      const SizedBox(width: 12),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(feature.$2,
                                style: const TextStyle(
                                    fontSize: 13.5,
                                    fontWeight: FontWeight.w600)),
                            const SizedBox(height: 3),
                            Text(
                              feature.$3,
                              style: TextStyle(
                                fontSize: 11.5,
                                height: 1.45,
                                color: scheme.onSurface.withValues(alpha: 0.55),
                              ),
                            ),
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ),
          const SizedBox(height: 8),
          Card(
            child: Padding(
              padding: const EdgeInsets.all(16),
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  Row(
                    children: [
                      Icon(Icons.system_update_outlined,
                          size: 18, color: scheme.primary),
                      const SizedBox(width: 8),
                      const Text('版本更新',
                          style: TextStyle(
                              fontSize: 14, fontWeight: FontWeight.w600)),
                      const Spacer(),
                      Text('v${vpn.appVersion}',
                          style: TextStyle(
                            fontSize: 11,
                            color: scheme.onSurface.withValues(alpha: 0.45),
                          )),
                    ],
                  ),
                  if (_update != null) ...[
                    const SizedBox(height: 8),
                    Text(
                      _update!.hasUpdate
                          ? '发现新版本 v${_update!.latest}'
                          : '已是最新版本',
                      style: TextStyle(
                        fontSize: 12,
                        color: _update!.hasUpdate
                            ? const Color(0xFFF59E0B)
                            : const Color(0xFF10B981),
                      ),
                    ),
                  ],
                  const SizedBox(height: 12),
                  FilledButton.icon(
                    onPressed: _checking ? null : _checkUpdate,
                    icon: _checking
                        ? const SizedBox(
                            width: 16,
                            height: 16,
                            child: CircularProgressIndicator(strokeWidth: 2),
                          )
                        : const Icon(Icons.refresh, size: 18),
                    label: Text(_checking ? '检查中...' : '检查更新'),
                  ),
                ],
              ),
            ),
          ),
          const SizedBox(height: 20),
          Center(
            child: Text(
              '© 2026 Aldux Proxy · 保留所有权利',
              style: TextStyle(
                fontSize: 10.5,
                color: scheme.onSurface.withValues(alpha: 0.35),
              ),
            ),
          ),
        ],
      ),
    );
  }
}
