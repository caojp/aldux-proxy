import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../models/node.dart';
import '../services/vpn_service.dart';
import '../utils/vpn_display.dart';
import '../widgets/app_dialogs.dart';

/// 节点页：节点列表、默认节点标记与连接切换。
class NodesPage extends StatefulWidget {
  const NodesPage({super.key});

  @override
  State<NodesPage> createState() => _NodesPageState();
}

class _NodesPageState extends State<NodesPage> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _refreshNodes());
  }

  Future<void> _refreshNodes() async {
    final vpn = context.read<VpnService>();
    try {
      await vpn.getNodes();
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '获取节点失败');
    }
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg)),
    );
  }

  Future<void> _onSelect(Node node) async {
    final vpn = context.read<VpnService>();
    if (vpn.busy) return;
    final wasActive = vpn.status == VpnStatus.vpnActive;
    try {
      if (wasActive) await vpn.stopVPN();
      await vpn.selectNode(node.id);
      await vpn.connectNode(node.id);
      if (wasActive) {
        await vpn.startVPN(-1);
      }
      _toast(wasActive ? '已切换到 ${node.name}' : '已选择 ${node.name}');
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '连接节点失败');
    }
  }

  Future<void> _disconnect() async {
    final vpn = context.read<VpnService>();
    try {
      await vpn.disconnect();
      _toast('已断开连接');
    } catch (e) {
      if (!mounted) return;
      await showErrorDialog(context, e, title: '断开失败');
    }
  }

  @override
  Widget build(BuildContext context) {
    return Consumer<VpnService>(
      builder: (_, vpn, __) {
        final scheme = Theme.of(context).colorScheme;
        final nodes = vpn.nodes;
        final defaultNode = vpn.defaultNode;
        final status = vpn.status;

        return RefreshIndicator(
          onRefresh: _refreshNodes,
          child: ListView(
            padding: const EdgeInsets.fromLTRB(16, 12, 16, 24),
            children: [
              // 当前连接状态
              Card(
                child: Padding(
                  padding: const EdgeInsets.fromLTRB(16, 14, 12, 14),
                  child: Row(
                    children: [
                      Icon(
                        status == VpnStatus.vpnActive
                            ? Icons.shield_rounded
                            : Icons.shield_outlined,
                        size: 34,
                        color: vpnStatusColor(status),
                      ),
                      const SizedBox(width: 14),
                      Expanded(
                        child: Column(
                          crossAxisAlignment: CrossAxisAlignment.start,
                          children: [
                            Text(
                              vpnStatusLabel(status),
                              style: const TextStyle(
                                fontSize: 15,
                                fontWeight: FontWeight.w600,
                              ),
                            ),
                            const SizedBox(height: 2),
                            Text(
                              vpn.currentNode?.name ??
                                  (defaultNode == null
                                      ? '暂无可用节点'
                                      : '默认节点：${defaultNode.name}'),
                              style: TextStyle(
                                fontSize: 12,
                                color: scheme.onSurface.withValues(alpha: 0.5),
                              ),
                            ),
                          ],
                        ),
                      ),
                      if (status != VpnStatus.disconnected)
                        TextButton(
                          onPressed: vpn.busy ? null : _disconnect,
                          style: TextButton.styleFrom(
                            foregroundColor: scheme.error,
                            minimumSize: const Size(0, 34),
                          ),
                          child: const Text('断开', style: TextStyle(fontSize: 12)),
                        ),
                    ],
                  ),
                ),
              ),
              const SizedBox(height: 16),

              Row(
                children: [
                  const Text('节点列表',
                      style: TextStyle(
                          fontSize: 15, fontWeight: FontWeight.w600)),
                  const Spacer(),
                  Text('${nodes.length} 个节点',
                      style: TextStyle(
                        fontSize: 11,
                        color: scheme.onSurface.withValues(alpha: 0.45),
                      )),
                ],
              ),
              const SizedBox(height: 10),

              if (nodes.isEmpty)
                Padding(
                  padding: const EdgeInsets.symmetric(vertical: 48),
                  child: Center(
                    child: Text(
                      '暂无节点，下拉刷新试试',
                      style: TextStyle(
                        fontSize: 13,
                        color: scheme.onSurface.withValues(alpha: 0.4),
                      ),
                    ),
                  ),
                )
              else
                for (final node in nodes)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 10),
                    child: _NodeTile(
                      node: node,
                      selected: node.id == vpn.selectedNodeId,
                      isDefault: node.id == defaultNode?.id,
                      onTap: node.isOnline && !vpn.busy
                          ? () => _onSelect(node)
                          : null,
                    ),
                  ),
            ],
          ),
        );
      },
    );
  }
}

class _NodeTile extends StatelessWidget {
  const _NodeTile({
    required this.node,
    required this.selected,
    required this.isDefault,
    required this.onTap,
  });

  final Node node;
  final bool selected;
  final bool isDefault;
  final VoidCallback? onTap;

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final online = node.isOnline;

    return Card(
      margin: EdgeInsets.zero,
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(16),
        side: BorderSide(
          color: selected
              ? scheme.primary.withValues(alpha: 0.6)
              : scheme.onSurface.withValues(alpha: 0.06),
          width: selected ? 1.4 : 1,
        ),
      ),
      child: InkWell(
        borderRadius: BorderRadius.circular(16),
        onTap: onTap,
        child: Padding(
          padding: const EdgeInsets.fromLTRB(14, 13, 12, 13),
          child: Row(
            children: [
              Container(
                width: 38,
                height: 38,
                decoration: BoxDecoration(
                  color: online
                      ? scheme.primary.withValues(alpha: 0.10)
                      : scheme.onSurface.withValues(alpha: 0.05),
                  borderRadius: BorderRadius.circular(11),
                ),
                child: Icon(
                  Icons.public,
                  size: 19,
                  color: online
                      ? scheme.primary
                      : scheme.onSurface.withValues(alpha: 0.3),
                ),
              ),
              const SizedBox(width: 12),
              Expanded(
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Row(
                      children: [
                        Flexible(
                          child: Text(
                            node.name,
                            maxLines: 1,
                            overflow: TextOverflow.ellipsis,
                            style: const TextStyle(
                              fontSize: 14,
                              fontWeight: FontWeight.w600,
                            ),
                          ),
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
                    const SizedBox(height: 3),
                    Text(
                      '${node.location} · ${node.address}:${node.port}',
                      maxLines: 1,
                      overflow: TextOverflow.ellipsis,
                      style: TextStyle(
                        fontSize: 11,
                        color: scheme.onSurface.withValues(alpha: 0.45),
                      ),
                    ),
                  ],
                ),
              ),
              const SizedBox(width: 8),
              if (selected)
                Icon(Icons.check_circle, size: 19, color: scheme.primary)
              else
                Row(
                  children: [
                    Icon(
                      Icons.circle,
                      size: 7,
                      color: online
                          ? const Color(0xFF10B981)
                          : scheme.onSurface.withValues(alpha: 0.3),
                    ),
                    const SizedBox(width: 5),
                    Text(
                      online ? '在线' : '离线',
                      style: TextStyle(
                        fontSize: 10,
                        color: online
                            ? const Color(0xFF10B981)
                            : scheme.onSurface.withValues(alpha: 0.35),
                      ),
                    ),
                  ],
                ),
            ],
          ),
        ),
      ),
    );
  }
}
