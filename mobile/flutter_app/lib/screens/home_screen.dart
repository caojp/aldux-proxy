import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/node.dart';
import '../services/vpn_service.dart';

/// 主页面
///
/// 使用 BottomNavigationBar 切换：节点 / 统计 / 设置
class HomeScreen extends StatefulWidget {
  const HomeScreen({super.key});

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> {
  int _currentIndex = 0;

  final _pages = <Widget>[
    const _NodesPage(),
    const _StatsPage(),
    const _SettingsPage(),
  ];

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('AlduxProxy'),
        centerTitle: true,
        actions: [
          // 顶部小状态指示
          Consumer<VpnService>(
            builder: (_, vpn, __) {
              return Padding(
                padding: const EdgeInsets.only(right: 12),
                child: Center(
                  child: _StatusChip(status: vpn.status),
                ),
              );
            },
          ),
        ],
      ),
      body: IndexedStack(index: _currentIndex, children: _pages),
      bottomNavigationBar: BottomNavigationBar(
        currentIndex: _currentIndex,
        onTap: (i) => setState(() => _currentIndex = i),
        items: const [
          BottomNavigationBarItem(
            icon: Icon(Icons.dns_outlined),
            label: '节点',
          ),
          BottomNavigationBarItem(
            icon: Icon(Icons.bar_chart_outlined),
            label: '统计',
          ),
          BottomNavigationBarItem(
            icon: Icon(Icons.settings_outlined),
            label: '设置',
          ),
        ],
      ),
    );
  }
}

// ============================================================
//  节点页
// ============================================================
class _NodesPage extends StatefulWidget {
  const _NodesPage();

  @override
  State<_NodesPage> createState() => _NodesPageState();
}

class _NodesPageState extends State<_NodesPage> {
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
                onChanged: vpn.selectedNodeId == null
                    ? null
                    : _onToggleVpn,
              ),
              const SizedBox(height: 16),

              // 节点列表头部
              Row(
                mainAxisAlignment: MainAxisAlignment.spaceBetween,
                children: [
                  const Text(
                    '节点列表',
                    style: TextStyle(
                      fontSize: 16,
                      fontWeight: FontWeight.bold,
                    ),
                  ),
                  Text(
                    '${nodes.length} 个节点',
                    style: const TextStyle(color: Colors.white54),
                  ),
                ],
              ),
              const SizedBox(height: 8),

              if (nodes.isEmpty)
                const _EmptyHint(text: '暂无节点，下拉刷新'),
              ...nodes.map((n) {
                final selected = n.id == selectedId;
                return _NodeTile(
                  node: n,
                  selected: selected,
                  onTap: () => _onConnect(n),
                );
              }),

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

/// 顶部状态胶囊
class _StatusChip extends StatelessWidget {
  const _StatusChip({required this.status});
  final VpnStatus status;

  @override
  Widget build(BuildContext context) {
    final (text, color) = switch (status) {
      VpnStatus.disconnected => ('未连接', Colors.white54),
      VpnStatus.connecting => ('连接中', Colors.amber),
      VpnStatus.connected => ('已连接', Colors.lightBlue),
      VpnStatus.vpnActive => ('VPN 中', Colors.greenAccent),
      VpnStatus.error => ('错误', Colors.redAccent),
      VpnStatus.unknown => ('未知', Colors.white54),
    };
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 10, vertical: 4),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.15),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: color.withValues(alpha: 0.4)),
      ),
      child: Row(
        mainAxisSize: MainAxisSize.min,
        children: [
          Icon(Icons.circle, color: color, size: 8),
          const SizedBox(width: 6),
          Text(text, style: TextStyle(color: color, fontSize: 12)),
        ],
      ),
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
                    style: TextStyle(color: Colors.white54, fontSize: 12),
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
      color: selected
          ? const Color(0xFF2A2A4E)
          : const Color(0xFF22223B),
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

// ============================================================
//  统计页
// ============================================================
class _StatsPage extends StatefulWidget {
  const _StatsPage();

  @override
  State<_StatsPage> createState() => _StatsPageState();
}

class _StatsPageState extends State<_StatsPage> {
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    // 每 2 秒拉取一次统计
    _timer = Timer.periodic(const Duration(seconds: 2), (_) {
      context.read<VpnService>().getStats();
    });
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return Consumer<VpnService>(
      builder: (_, vpn, __) {
        return ListView(
          padding: const EdgeInsets.all(16),
          children: [
            _StatCard(
              icon: Icons.cloud_upload_outlined,
              title: '上传流量',
              value: _formatBytes(vpn.uploadBytes),
              color: Colors.indigoAccent,
            ),
            const SizedBox(height: 12),
            _StatCard(
              icon: Icons.cloud_download_outlined,
              title: '下载流量',
              value: _formatBytes(vpn.downloadBytes),
              color: Colors.greenAccent,
            ),
            const SizedBox(height: 12),
            _StatCard(
              icon: Icons.timer_outlined,
              title: '连接时长',
              value: _formatDuration(vpn.connectedSince),
              color: Colors.amber,
            ),
            const SizedBox(height: 12),
            _StatCard(
              icon: Icons.vpn_key_outlined,
              title: 'VPN 状态',
              value: _statusText(vpn.status),
              color: Colors.lightBlue,
            ),
            const SizedBox(height: 24),
            if (vpn.lastError != null)
              Card(
                color: Colors.red.shade900.withValues(alpha: 0.3),
                child: Padding(
                  padding: const EdgeInsets.all(12),
                  child: Row(
                    children: [
                      const Icon(Icons.error_outline, color: Colors.redAccent),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          vpn.lastError!,
                          style: const TextStyle(color: Colors.redAccent),
                        ),
                      ),
                    ],
                  ),
                ),
              ),
          ],
        );
      },
    );
  }

  String _statusText(VpnStatus s) {
    return switch (s) {
      VpnStatus.disconnected => '未连接',
      VpnStatus.connecting => '连接中',
      VpnStatus.connected => '已连接',
      VpnStatus.vpnActive => 'VPN 已启用',
      VpnStatus.error => '错误',
      VpnStatus.unknown => '未知',
    };
  }

  String _formatBytes(int bytes) {
    if (bytes <= 0) return '0 B';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    var size = bytes.toDouble();
    var i = 0;
    while (size >= 1024 && i < units.length - 1) {
      size /= 1024;
      i++;
    }
    return '${size.toStringAsFixed(size >= 100 ? 0 : 2)} ${units[i]}';
  }

  String _formatDuration(DateTime? since) {
    if (since == null) return '—';
    final diff = DateTime.now().difference(since);
    final h = diff.inHours.toString().padLeft(2, '0');
    final m = (diff.inMinutes % 60).toString().padLeft(2, '0');
    final s = (diff.inSeconds % 60).toString().padLeft(2, '0');
    return '$h:$m:$s';
  }
}

class _StatCard extends StatelessWidget {
  const _StatCard({
    required this.icon,
    required this.title,
    required this.value,
    required this.color,
  });
  final IconData icon;
  final String title;
  final String value;
  final Color color;

  @override
  Widget build(BuildContext context) {
    return Card(
      color: const Color(0xFF22223B),
      shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      child: Padding(
        padding: const EdgeInsets.all(20),
        child: Row(
          children: [
            Container(
              padding: const EdgeInsets.all(10),
              decoration: BoxDecoration(
                color: color.withValues(alpha: 0.15),
                shape: BoxShape.circle,
              ),
              child: Icon(icon, color: color),
            ),
            const SizedBox(width: 16),
            Expanded(
              child: Column(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  Text(
                    title,
                    style: const TextStyle(color: Colors.white54, fontSize: 13),
                  ),
                  const SizedBox(height: 4),
                  Text(
                    value,
                    style: const TextStyle(
                      fontSize: 20,
                      fontWeight: FontWeight.bold,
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

// ============================================================
//  设置页
// ============================================================
class _SettingsPage extends StatefulWidget {
  const _SettingsPage();

  @override
  State<_SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<_SettingsPage> {
  final _serverCtrl = TextEditingController();
  bool _loaded = false;

  @override
  void initState() {
    super.initState();
    _loadSettings();
  }

  @override
  void dispose() {
    _serverCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadSettings() async {
    final prefs = await SharedPreferences.getInstance();
    _serverCtrl.text = prefs.getString('manager_addr') ?? '';
    if (mounted) setState(() => _loaded = true);
  }

  Future<void> _saveServer() async {
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString('manager_addr', _serverCtrl.text.trim());
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      const SnackBar(content: Text('服务器地址已保存')),
    );
  }

  Future<void> _logout() async {
    final confirmed = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('登出'),
        content: const Text('确定要退出登录吗？'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('确定'),
          ),
        ],
      ),
    );
    if (confirmed != true) return;

    final vpn = context.read<VpnService>();
    try {
      await vpn.disconnect();
    } catch (_) {}
    vpn.reset();

    final prefs = await SharedPreferences.getInstance();
    await prefs.remove('token');
    await prefs.remove('username');

    if (!mounted) return;
    Navigator.of(context).pushReplacementNamed('/login');
  }

  @override
  Widget build(BuildContext context) {
    final user = context.watch<VpnService>().user;
    return ListView(
      padding: const EdgeInsets.all(16),
      children: [
        // 用户信息卡片
        Card(
          color: const Color(0xFF22223B),
          shape: RoundedRectangleBorder(
            borderRadius: BorderRadius.circular(16),
          ),
          child: Padding(
            padding: const EdgeInsets.all(20),
            child: Row(
              children: [
                const CircleAvatar(
                  radius: 28,
                  backgroundColor: Colors.indigoAccent,
                  child: Icon(Icons.person, color: Colors.white),
                ),
                const SizedBox(width: 16),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        user?.username ?? '未登录',
                        style: const TextStyle(
                          fontSize: 16,
                          fontWeight: FontWeight.bold,
                        ),
                      ),
                      const SizedBox(height: 4),
                      Text(
                        user?.email ?? '',
                        style: const TextStyle(
                          color: Colors.white54,
                          fontSize: 12,
                        ),
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),

        // 服务器地址
        const Padding(
          padding: EdgeInsets.only(left: 4, bottom: 6),
          child: Text(
            '服务器地址',
            style: TextStyle(color: Colors.white70, fontSize: 13),
          ),
        ),
        TextField(
          controller: _serverCtrl,
          style: const TextStyle(color: Colors.white),
          decoration: InputDecoration(
            hintText: 'http://your-server:8080',
            hintStyle: const TextStyle(color: Colors.white38),
            filled: true,
            fillColor: const Color(0xFF1A1A2E),
            border: OutlineInputBorder(
              borderRadius: BorderRadius.circular(12),
              borderSide: BorderSide.none,
            ),
            suffixIcon: IconButton(
              icon: const Icon(Icons.save_outlined),
              onPressed: _loaded ? _saveServer : null,
            ),
          ),
        ),
        const SizedBox(height: 24),

        // 登出按钮
        SizedBox(
          width: double.infinity,
          height: 48,
          child: FilledButton.icon(
            onPressed: _logout,
            icon: const Icon(Icons.logout),
            label: const Text('登出'),
            style: FilledButton.styleFrom(
              backgroundColor: Colors.redAccent,
              shape: RoundedRectangleBorder(
                borderRadius: BorderRadius.circular(12),
              ),
            ),
          ),
        ),
      ],
    );
  }
}
