import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';

import '../services/vpn_service.dart';
import '../theme/app_theme.dart';
import '../widgets/network_check_dialog.dart';
import '../widgets/vpn_status_chip.dart';
import 'about_page.dart';
import 'logs_page.dart';
import 'nodes_page.dart';
import 'settings_page.dart';
import 'stats_page.dart';

/// 登录后的主界面：概览 / 节点 / 日志 / 设置
class HomeScreen extends StatefulWidget {
  const HomeScreen({super.key});

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen>
    with WidgetsBindingObserver {
  int _index = 0;

  static const _titles = ['概览', '节点', '日志', '设置'];

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addObserver(this);
  }

  @override
  void dispose() {
    WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) {
      final vpn = context.read<VpnService>();
      vpn.getStats().catchError((_) => <String, dynamic>{});
      vpn.refreshProfile().catchError((_) {});
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final vpn = context.watch<VpnService>();
    final settings = context.watch<AppSettings>();

    return Scaffold(
      appBar: AppBar(
        title: Text(_titles[_index]),
        actions: [
          VpnStatusChip(status: vpn.status),
          const SizedBox(width: 4),
          IconButton(
            tooltip: '主题：${settings.themeMode.label}',
            onPressed: () => settings.cycleTheme(),
            icon: Icon(settings.themeMode.icon, size: 21),
          ),
          PopupMenuButton<String>(
            icon: const Icon(Icons.more_vert, size: 20),
            onSelected: (value) {
              if (value == 'about') {
                Navigator.of(context).push(
                  MaterialPageRoute(builder: (_) => const AboutPage()),
                );
              } else if (value == 'network') {
                _showNetworkCheck();
              }
            },
            itemBuilder: (_) => [
              const PopupMenuItem(
                value: 'network',
                child: Text('网络环境检查'),
              ),
              const PopupMenuItem(
                value: 'about',
                child: Text('功能特性'),
              ),
            ],
          ),
        ],
      ),
      body: IndexedStack(
        index: _index,
        children: const [
          StatsPage(),
          NodesPage(),
          LogsPage(),
          SettingsPage(),
        ],
      ),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _index,
        onDestinationSelected: (index) => setState(() => _index = index),
        height: 64,
        backgroundColor: Theme.of(context).cardColor,
        indicatorColor: scheme.primary.withValues(alpha: 0.12),
        labelBehavior: NavigationDestinationLabelBehavior.alwaysShow,
        destinations: const [
          NavigationDestination(
            icon: Icon(Icons.dashboard_outlined),
            selectedIcon: Icon(Icons.dashboard),
            label: '概览',
          ),
          NavigationDestination(
            icon: Icon(Icons.public_outlined),
            selectedIcon: Icon(Icons.public),
            label: '节点',
          ),
          NavigationDestination(
            icon: Icon(Icons.receipt_long_outlined),
            selectedIcon: Icon(Icons.receipt_long),
            label: '日志',
          ),
          NavigationDestination(
            icon: Icon(Icons.settings_outlined),
            selectedIcon: Icon(Icons.settings),
            label: '设置',
          ),
        ],
      ),
    );
  }

  void _showNetworkCheck() {
    NetworkCheckDialog.show(context);
  }
}
