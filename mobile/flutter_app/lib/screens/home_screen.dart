import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../services/vpn_service.dart';
import '../widgets/vpn_status_chip.dart';
import 'nodes_page.dart';
import 'settings_page.dart';
import 'stats_page.dart';

/// 主页面
///
/// 使用 BottomNavigationBar 切换：节点 / 统计 / 设置。
/// 三个页面各自独立成文件，本文件只负责外壳（导航 + 顶部状态）。
class HomeScreen extends StatefulWidget {
  const HomeScreen({super.key});

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> {
  int _currentIndex = 0;

  static const _pages = <Widget>[
    NodesPage(),
    StatsPage(),
    SettingsPage(),
  ];

  static const _navItems = <BottomNavigationBarItem>[
    BottomNavigationBarItem(icon: Icon(Icons.dns_outlined), label: '节点'),
    BottomNavigationBarItem(icon: Icon(Icons.bar_chart_outlined), label: '统计'),
    BottomNavigationBarItem(icon: Icon(Icons.settings_outlined), label: '设置'),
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
                child: Center(child: VpnStatusChip(status: vpn.status)),
              );
            },
          ),
        ],
      ),
      body: IndexedStack(index: _currentIndex, children: _pages),
      bottomNavigationBar: BottomNavigationBar(
        currentIndex: _currentIndex,
        onTap: (i) => setState(() => _currentIndex = i),
        items: _navItems,
      ),
    );
  }
}
