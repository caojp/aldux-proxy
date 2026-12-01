import 'dart:async';

import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../models/node.dart';
import '../models/user.dart';
import '../services/vpn_service.dart';
import '../utils/format.dart';
import '../utils/vpn_display.dart';
import '../widgets/app_dialogs.dart';

/// 概览页：连接控制、实时速率、流量与账户信息。
class StatsPage extends StatefulWidget {
  const StatsPage({super.key});

  @override
  State<StatsPage> createState() => _StatsPageState();
}

class _StatsPageState extends State<StatsPage> {
  Timer? _ticker;
  Timer? _poll;

  @override
  void initState() {
    super.initState();
    _ticker = Timer.periodic(const Duration(seconds: 1), (_) {
      if (mounted) setState(() {});
    });
    _poll = Timer.periodic(const Duration(seconds: 3), (_) async {
      if (!mounted) return;
      try {
        await context.read<VpnService>().getStats();
      } catch (_) {
        // 轮询失败由状态区域展示，不打断 UI
      }
    });
  }

  @override
  void dispose() {
    _ticker?.cancel();
    _poll?.cancel();
    super.dispose();
  }

  void _toast(String message) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(message)),
    );
  }

  Future<void> _toggleConnection(VpnService vpn) async {
    if (vpn.busy) return;
    try {
      if (vpn.status == VpnStatus.vpnActive) {
        await vpn.stopVPN();
        return;
      }
      if (vpn.status == VpnStatus.connected) {
        await vpn.startVPN(-1);
        return;
      }
      final node = vpn.currentNode ?? vpn.defaultNode;
      if (node == null) {
        await showNoticeDialog(context, '暂无可用节点，请稍后刷新节点列表', title: '无法连接');
        return;
      }
      await vpn.connectNode(node.id);
      await vpn.startVPN(-1);
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '操作失败');
    }
  }

  Future<void> _refresh(VpnService vpn) async {
    try {
      await vpn.getNodes();
      await vpn.getStats();
      await vpn.refreshProfile();
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '刷新失败');
    }
  }

  Future<void> _pickNode(VpnService vpn) async {
    final nodes = vpn.nodes;
    if (nodes.isEmpty) {
      await showNoticeDialog(context, '暂无可用节点，请稍后刷新', title: '暂无节点');
      return;
    }
    final selected = await showModalBottomSheet<Node>(
      context: context,
      showDragHandle: true,
      builder: (_) => _NodePickerSheet(
        nodes: nodes,
        selectedId: vpn.selectedNodeId,
        defaultId: vpn.defaultNode?.id,
      ),
    );
    if (selected == null) return;

    final wasActive = vpn.status == VpnStatus.vpnActive;
    try {
      if (wasActive) await vpn.stopVPN();
      await vpn.selectNode(selected.id);
      if (wasActive) {
        await vpn.connectNode(selected.id);
        await vpn.startVPN(-1);
        _toast('已切换到 ${selected.name}');
      }
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '切换节点失败');
    }
  }

  @override
  Widget build(BuildContext context) {
    return Consumer<VpnService>(
      builder: (_, vpn, __) {
        final scheme = Theme.of(context).colorScheme;
        final user = vpn.user;
        final node = vpn.currentNode ?? vpn.defaultNode;

        return RefreshIndicator(
          onRefresh: () => _refresh(vpn),
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
            children: [
              _buildConnectionCard(vpn, scheme, node),
              const SizedBox(height: 14),
              _buildSpeedRow(vpn, scheme),
              const SizedBox(height: 14),
              _buildTrafficCard(vpn, user, scheme),
              const SizedBox(height: 14),
              _buildInfoGrid(vpn, user, scheme),
              if (vpn.lastError != null) ...[
                const SizedBox(height: 14),
                Container(
                  padding: const EdgeInsets.all(12),
                  decoration: BoxDecoration(
                    color: scheme.error.withValues(alpha: 0.08),
                    borderRadius: BorderRadius.circular(14),
                    border:
                        Border.all(color: scheme.error.withValues(alpha: 0.25)),
                  ),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(Icons.error_outline,
                          size: 18, color: scheme.error),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          vpn.lastError!,
                          style: TextStyle(fontSize: 12, color: scheme.error),
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ],
          ),
        );
      },
    );
  }

  Widget _buildConnectionCard(
      VpnService vpn, ColorScheme scheme, Node? node) {
    final active = vpn.status == VpnStatus.vpnActive;
    final connecting =
        vpn.status == VpnStatus.connecting || vpn.busy;
    final statusColor = vpnStatusColor(vpn.status);

    return Container(
      padding: const EdgeInsets.fromLTRB(18, 18, 18, 16),
      decoration: BoxDecoration(
        gradient: LinearGradient(
          begin: Alignment.topLeft,
          end: Alignment.bottomRight,
          colors: [
            scheme.primary,
            Color.lerp(scheme.primary, Colors.black, 0.22) ?? scheme.primary,
          ],
        ),
        borderRadius: BorderRadius.circular(22),
        boxShadow: [
          BoxShadow(
            color: scheme.primary.withValues(alpha: 0.28),
            blurRadius: 22,
            offset: const Offset(0, 10),
          ),
        ],
      ),
      child: Column(
        children: [
          Row(
            children: [
              Container(
                padding:
                    const EdgeInsets.symmetric(horizontal: 10, vertical: 5),
                decoration: BoxDecoration(
                  color: Colors.white.withValues(alpha: 0.18),
                  borderRadius: BorderRadius.circular(20),
                ),
                child: Row(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Icon(Icons.circle, size: 8, color: statusColor),
                    const SizedBox(width: 6),
                    Text(
                      vpnStatusLabel(vpn.status),
                      style: const TextStyle(
                          fontSize: 11, color: Colors.white),
                    ),
                  ],
                ),
              ),
              const Spacer(),
              Text(
                active ? '代理已接管全局流量' : '点击按钮建立安全连接',
                style: TextStyle(
                  fontSize: 11,
                  color: Colors.white.withValues(alpha: 0.75),
                ),
              ),
            ],
          ),
          const SizedBox(height: 18),
          GestureDetector(
            onTap: connecting ? null : () => _toggleConnection(vpn),
            child: AnimatedContainer(
              duration: const Duration(milliseconds: 220),
              width: 96,
              height: 96,
              decoration: BoxDecoration(
                shape: BoxShape.circle,
                color: Colors.white.withValues(alpha: active ? 0.95 : 0.16),
                border: Border.all(
                  color: Colors.white.withValues(alpha: 0.35),
                  width: 2,
                ),
              ),
              child: connecting
                  ? const Padding(
                      padding: EdgeInsets.all(30),
                      child: CircularProgressIndicator(
                        strokeWidth: 2.6,
                        color: Colors.white,
                      ),
                    )
                  : Icon(
                      Icons.power_settings_new_rounded,
                      size: 42,
                      color: active ? scheme.primary : Colors.white,
                    ),
            ),
          ),
          const SizedBox(height: 12),
          Text(
            connecting
                ? '正在连接...'
                : active
                    ? '连接已开启'
                    : '未连接',
            style: const TextStyle(
              fontSize: 15,
              fontWeight: FontWeight.w600,
              color: Colors.white,
            ),
          ),
          const SizedBox(height: 16),
          Container(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
            decoration: BoxDecoration(
              color: Colors.white.withValues(alpha: 0.14),
              borderRadius: BorderRadius.circular(14),
            ),
            child: Row(
              children: [
                const Icon(Icons.public, size: 18, color: Colors.white),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        node?.name ?? '未选择节点',
                        style: const TextStyle(
                          fontSize: 13,
                          fontWeight: FontWeight.w600,
                          color: Colors.white,
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                      Text(
                        node == null
                            ? '请选择节点后连接'
                            : '${node.location} · ${node.address}:${node.port}',
                        style: TextStyle(
                          fontSize: 10,
                          color: Colors.white.withValues(alpha: 0.7),
                        ),
                        maxLines: 1,
                        overflow: TextOverflow.ellipsis,
                      ),
                    ],
                  ),
                ),
                TextButton(
                  onPressed: () => _pickNode(vpn),
                  style: TextButton.styleFrom(
                    foregroundColor: Colors.white,
                    minimumSize: const Size(0, 32),
                    padding: const EdgeInsets.symmetric(horizontal: 10),
                  ),
                  child: const Text('切换', style: TextStyle(fontSize: 12)),
                ),
              ],
            ),
          ),
        ],
      ),
    );
  }

  Widget _buildSpeedRow(VpnService vpn, ColorScheme scheme) {
    return Row(
      children: [
        Expanded(
          child: _SpeedCard(
            icon: Icons.arrow_upward_rounded,
            label: '上传速率',
            value: formatSpeed(vpn.uploadSpeed),
            color: const Color(0xFFF59E0B),
          ),
        ),
        const SizedBox(width: 12),
        Expanded(
          child: _SpeedCard(
            icon: Icons.arrow_downward_rounded,
            label: '下载速率',
            value: formatSpeed(vpn.downloadSpeed),
            color: const Color(0xFF10B981),
          ),
        ),
      ],
    );
  }

  Widget _buildTrafficCard(VpnService vpn, User? user, ColorScheme scheme) {
    final total = user?.trafficTotal ?? 0;
    final used = user?.trafficUsed ?? 0;
    final remaining = user?.trafficRemaining ?? 0;
    final ratio = trafficRatio(used, total);
    final unlimited = total <= 0;

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Icon(Icons.data_usage_rounded, size: 18, color: scheme.primary),
                const SizedBox(width: 8),
                const Text('流量统计',
                    style: TextStyle(
                        fontSize: 14, fontWeight: FontWeight.w600)),
                const Spacer(),
                IconButton(
                  tooltip: '刷新用量',
                  onPressed: () async {
                    try {
                      await vpn.refreshProfile();
                      _toast('用量已刷新');
                    } catch (e) {
                      if (!context.mounted) return;
                      await showErrorDialog(context, e, title: '刷新失败');
                    }
                  },
                  icon: const Icon(Icons.refresh, size: 18),
                  visualDensity: VisualDensity.compact,
                ),
              ],
            ),
            const SizedBox(height: 6),
            Row(
              crossAxisAlignment: CrossAxisAlignment.end,
              children: [
                Text(
                  formatBytes(used),
                  style: TextStyle(
                    fontSize: 24,
                    fontWeight: FontWeight.w700,
                    color: scheme.onSurface,
                  ),
                ),
                Padding(
                  padding: const EdgeInsets.only(bottom: 4, left: 6),
                  child: Text(
                    unlimited ? '已用' : '/ ${formatBytes(total)}',
                    style: TextStyle(
                      fontSize: 12,
                      color: scheme.onSurface.withValues(alpha: 0.45),
                    ),
                  ),
                ),
              ],
            ),
            const SizedBox(height: 10),
            ClipRRect(
              borderRadius: BorderRadius.circular(8),
              child: LinearProgressIndicator(
                value: ratio ?? 0,
                minHeight: 8,
                backgroundColor: scheme.onSurface.withValues(alpha: 0.08),
                valueColor: AlwaysStoppedAnimation(
                  ratio != null && ratio > 0.9
                      ? const Color(0xFFEF4444)
                      : scheme.primary,
                ),
              ),
            ),
            const SizedBox(height: 10),
            Row(
              mainAxisAlignment: MainAxisAlignment.spaceBetween,
              children: [
                _MiniStat(
                    label: '已用', value: formatBytes(used)),
                _MiniStat(
                    label: '剩余',
                    value: unlimited ? '不限量' : formatBytes(remaining)),
                _MiniStat(
                    label: '总量',
                    value: unlimited ? '不限量' : formatBytes(total)),
              ],
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildInfoGrid(VpnService vpn, User? user, ColorScheme scheme) {
    final items = <(IconData, String, String)>[
      (Icons.timer_outlined, '连接时长', formatDuration(vpn.connectedSince)),
      (
        Icons.event_available_outlined,
        '到期时间',
        user == null ? '—' : formatExpiry(user.expiresAt)
      ),
      (Icons.lan_outlined, '代理类型', 'TUN 全局代理'),
      (Icons.dns_outlined, '本地代理', 'SOCKS5/HTTP · 1080'),
    ];

    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            const Text('连接信息',
                style:
                    TextStyle(fontSize: 14, fontWeight: FontWeight.w600)),
            const SizedBox(height: 12),
            for (var i = 0; i < items.length; i++) ...[
              Row(
                children: [
                  Icon(items[i].$1,
                      size: 17,
                      color: scheme.onSurface.withValues(alpha: 0.45)),
                  const SizedBox(width: 10),
                  Text(
                    items[i].$2,
                    style: TextStyle(
                      fontSize: 12.5,
                      color: scheme.onSurface.withValues(alpha: 0.6),
                    ),
                  ),
                  const Spacer(),
                  Text(
                    items[i].$3,
                    style: TextStyle(
                      fontSize: 13,
                      fontWeight: FontWeight.w600,
                      color: scheme.onSurface,
                    ),
                  ),
                ],
              ),
              if (i != items.length - 1)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 10),
                  child: Divider(
                      height: 1,
                      color: scheme.onSurface.withValues(alpha: 0.06)),
                ),
            ],
          ],
        ),
      ),
    );
  }
}

class _SpeedCard extends StatelessWidget {
  const _SpeedCard({
    required this.icon,
    required this.label,
    required this.value,
    required this.color,
  });

  final IconData icon;
  final String label;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Card(
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 14, vertical: 13),
        child: Row(
          children: [
            Container(
              padding: const EdgeInsets.all(8),
              decoration: BoxDecoration(
                color: color.withValues(alpha: 0.12),
                borderRadius: BorderRadius.circular(10),
              ),
              child: Icon(icon, size: 18, color: color),
            ),
            const SizedBox(width: 10),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(label,
                      style: TextStyle(
                        fontSize: 11,
                        color: scheme.onSurface.withValues(alpha: 0.45),
                      )),
                  const SizedBox(height: 2),
                  FittedBox(
                    fit: BoxFit.scaleDown,
                    alignment: Alignment.centerLeft,
                    child: Text(
                      value,
                      style: TextStyle(
                        fontSize: 16,
                        fontWeight: FontWeight.w700,
                        color: scheme.onSurface,
                      ),
                    ),
                  ),
                ],
              ),
            ),
          ],
        ),
      ),
    );
  }
}

class _MiniStat extends StatelessWidget {
  const _MiniStat({required this.label, required this.value});

  final String label;
  final String value;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(label,
            style: TextStyle(
              fontSize: 10,
              color: scheme.onSurface.withValues(alpha: 0.4),
            )),
        const SizedBox(height: 2),
        Text(value,
            style: TextStyle(
              fontSize: 12,
              fontWeight: FontWeight.w600,
              color: scheme.onSurface,
            )),
      ],
    );
  }
}

/// 节点选择底部弹窗
class _NodePickerSheet extends StatelessWidget {
  const _NodePickerSheet({
    required this.nodes,
    required this.selectedId,
    required this.defaultId,
  });

  final List<Node> nodes;
  final String? selectedId;
  final String? defaultId;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return SafeArea(
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Padding(
            padding: const EdgeInsets.fromLTRB(20, 0, 20, 8),
            child: Row(
              children: [
                const Text('选择节点',
                    style: TextStyle(
                        fontSize: 16, fontWeight: FontWeight.w600)),
                const Spacer(),
                Text('${nodes.length} 个节点',
                    style: TextStyle(
                      fontSize: 11,
                      color: scheme.onSurface.withValues(alpha: 0.45),
                    )),
              ],
            ),
          ),
          Flexible(
            child: ListView.builder(
              shrinkWrap: true,
              itemCount: nodes.length,
              itemBuilder: (_, index) {
                final node = nodes[index];
                final selected = node.id == selectedId;
                final isDefault = node.id == defaultId;
                return ListTile(
                  onTap: node.isOnline
                      ? () => Navigator.of(context).pop(node)
                      : null,
                  leading: Icon(
                    Icons.public,
                    color: node.isOnline
                        ? scheme.primary
                        : scheme.onSurface.withValues(alpha: 0.3),
                  ),
                  title: Row(
                    children: [
                      Flexible(
                        child: Text(node.name,
                            maxLines: 1, overflow: TextOverflow.ellipsis),
                      ),
                      if (isDefault) ...[
                        const SizedBox(width: 6),
                        Container(
                          padding: const EdgeInsets.symmetric(
                              horizontal: 6, vertical: 1),
                          decoration: BoxDecoration(
                            color: scheme.primary.withValues(alpha: 0.12),
                            borderRadius: BorderRadius.circular(6),
                          ),
                          child: Text('默认',
                              style: TextStyle(
                                  fontSize: 9, color: scheme.primary)),
                        ),
                      ],
                    ],
                  ),
                  subtitle: Text(
                    '${node.location} · ${node.address}:${node.port}',
                    style: TextStyle(
                      fontSize: 11,
                      color: scheme.onSurface.withValues(alpha: 0.45),
                    ),
                  ),
                  trailing: selected
                      ? Icon(Icons.check_circle, color: scheme.primary, size: 20)
                      : Text(
                          node.isOnline ? '在线' : '离线',
                          style: TextStyle(
                            fontSize: 11,
                            color: node.isOnline
                                ? const Color(0xFF10B981)
                                : scheme.onSurface.withValues(alpha: 0.35),
                          ),
                        ),
                );
              },
            ),
          ),
        ],
      ),
    );
  }
}
