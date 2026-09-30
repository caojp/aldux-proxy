import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../models/node.dart';
import '../services/vpn_service.dart';

/// 节点页：VPN 总开关 + 节点列表 + 断开按钮。
class NodesPage extends StatefulWidget {
  const NodesPage({super.key});

  @override
  State<NodesPage> createState() => _NodesPageState();
}

class _NodesPageState extends State<NodesPage> {
  @override
  void initState() {
    super.initState();
    // 进入页面后异步拉取节点
    WidgetsBinding.instance.addPostFrameCallback((_) => _refreshNodes());
  }

  Future<void> _refreshNodes() async {
    final vpn = context.read<VpnService>();
    try {
      await vpn.getNodes();
    } catch (e) {
      if (!mounted) return;
      _toast('获取节点失败：$e');
    }
  }

  void _toast(String msg) {
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg), behavior: SnackBarBehavior.floating),
    );
  }

  Future<void> _onConnect(Node node) async {
    final vpn = context.read<VpnService>();
    try {
      await vpn.connectNode(node.id);
      _toast('已选择节点：${node.name}');
    } catch (e) {
      _toast('连接节点失败：$e');
    }
  }

  Future<void> _onToggleVpn(bool value) async {
    final vpn = context.read<VpnService>();
    try {
      if (value) {
        // 启动 VPN 需要一个 TUN fd，由原生层（Android VpnService）提供。
        // 这里通过 MethodChannel 传递 -1 作为占位符，由原生侧处理申请流程。
        await vpn.startVPN(-1);
      } else {
        await vpn.stopVPN();
      }
    } catch (e) {
      _toast('VPN 切换失败：$e');
    }
  }

  Future<void> _onDisconnect() async {
    final vpn = context.read<VpnService>();
    try {
      await vpn.disconnect();
      _toast('已断开连接');
    } catch (e) {
      _toast('断开失败：$e');
    }
  }

  @override
  Widget build(BuildContext context) {
    return Consumer<VpnService>(
      builder: (_, vpn, __) {
        final nodes = vpn.nodes;
        final selectedId = vpn.selectedNodeId;
        final status = vpn.status;

        return RefreshIndicator(
          onRefresh: _refreshNodes,
          child: ListView(
            padding: const EdgeInsets.all(16),
            children: [
              // VPN 总开关
              _VpnSwitchCard(
                status: status,
                busy: vpn.busy,
                onChanged: vpn.selectedNodeId == null ? null : _onToggleVpn,
              ),
              const SizedBox(height: 16),

              // 节点列表头部
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  const Text(
                    '节点列表',
                    style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold),
                  ),
                  Text(
                    '${nodes.length} 个节点',
                    style: const TextStyle(color: Colors.white54),
                  ),
                ],
              ),
              const SizedBox(height: 8),

              if (nodes.isEmpty)
                const _EmptyHint(text: '暂无节点，下拉刷新')
              else
                ...nodes.map(
                  (n) => _NodeTile(
                    node: n,
                    selected: n.id == selectedId,
                    onTap: () => _onConnect(n),
                  ),
                ),

              const SizedBox(height: 16),
              // 断开按钮
              if (status != VpnStatus.disconnected)
                SizedBox(
                  width: double.infinity,
                  child: OutlinedButton.icon(
                    onPressed: vpn.busy ? null : _onDisconnect,
                    icon: const Icon(Icons.power_settings_new),
                    label: const Text('断开连接'),
                    style: OutlinedButton.styleFrom(
                      foregroundColor: Colors.redAccent,
                      side: const BorderSide(color: Colors.redAccent),
                    ),
                  ),
                ),
            ],
          ),
        );
      },
    );
  }
}

/// VPN 开关卡片
class _VpnSwitchCard extends StatelessWidget {
  const _VpnSwitchCard({
    required this.status,
    required this.busy,
    required this.onChanged,
  });

  final VpnStatus status;
  final bool busy;
  final ValueChanged<bool>? onChanged;

  @override
  Widget build(BuildContext context) {
    final active = status == VpnStatus.vpnActive;
    return Card(
      color: const Color(0xFF22223B),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      child: Padding(
        padding: const EdgeInsets.symmetric(horizontal: 20, vertical: 18),
        child: Row(
          children: [
            Icon(
              active ? Icons.shield : Icons.shield_outlined,
              size: 40,
              color: active ? Colors.greenAccent : Colors.white54,
            ),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  const Text(
                    'VPN 开关',
                    style: TextStyle(fontSize: 16, fontWeight: FontWeight.bold),
                  ),
                  Text(
                    active ? '已启用' : '未启用',
                    style: const TextStyle(color: Colors.white54, fontSize: 12),
                  ),
                ],
              ),
            ),
            Switch.adaptive(
              value: active,
              onChanged: busy ? null : onChanged,
            ),
          ],
        ),
      ),
    );
  }
}

/// 节点条目
class _NodeTile extends StatelessWidget {
  const _NodeTile({
    required this.node,
    required this.selected,
    required this.onTap,
  });

  final Node node;
  final bool selected;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final online = node.isOnline;
    return Card(
      color: selected ? const Color(0xFF2A2A4E) : const Color(0xFF22223B),
      shape: RoundedRectangleBorder(
        borderRadius: BorderRadius.circular(12),
        side: selected
            ? const BorderSide(color: Colors.indigoAccent, width: 1.5)
            : BorderSide.none,
      ),
      child: ListTile(
        onTap: online ? onTap : null,
        leading: Icon(
          Icons.public,
          color: online ? Colors.indigoAccent : Colors.white30,
        ),
        title: Text(node.name),
        subtitle: Text(
          '${node.location} · ${node.address}:${node.port}',
          style: const TextStyle(color: Colors.white54, fontSize: 12),
        ),
        trailing: Row(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(
              Icons.circle,
              size: 8,
              color: online ? Colors.greenAccent : Colors.white30,
            ),
            const SizedBox(width: 6),
            Text(
              online ? '在线' : '离线',
              style: TextStyle(
                color: online ? Colors.greenAccent : Colors.white30,
                fontSize: 12,
              ),
            ),
            if (selected) ...[
              const SizedBox(width: 8),
              const Icon(Icons.check_circle, color: Colors.indigoAccent),
            ],
          ],
        ),
      ),
    );
  }
}

class _EmptyHint extends StatelessWidget {
  const _EmptyHint({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 40),
      child: Center(
        child: Text(text, style: const TextStyle(color: Colors.white38)),
      ),
    );
  }
}
