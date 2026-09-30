import 'dart:async';

import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../services/vpn_service.dart';
import '../utils/format.dart';
import '../utils/vpn_display.dart';

/// 统计页：流量 / 连接时长 / VPN 状态，每 2 秒自动刷新。
class StatsPage extends StatefulWidget {
  const StatsPage({super.key});

  @override
  State<StatsPage> createState() => _StatsPageState();
}

class _StatsPageState extends State<StatsPage> {
  /// 统计刷新间隔
  static const _refreshInterval = Duration(seconds: 2);

  Timer? _timer;

  @override
  void initState() {
    super.initState();
    // 每 2 秒拉取一次统计
    _timer = Timer.periodic(_refreshInterval, (_) {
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
              value: formatBytes(vpn.uploadBytes),
              color: Colors.indigoAccent,
            ),
            const SizedBox(height: 12),
            _StatCard(
              icon: Icons.cloud_download_outlined,
              title: '下载流量',
              value: formatBytes(vpn.downloadBytes),
              color: Colors.greenAccent,
            ),
            const SizedBox(height: 12),
            _StatCard(
              icon: Icons.timer_outlined,
              title: '连接时长',
              value: formatDuration(vpn.connectedSince),
              color: Colors.amber,
            ),
            const SizedBox(height: 12),
            _StatCard(
              icon: Icons.vpn_key_outlined,
              title: 'VPN 状态',
              value: vpnStatusLabel(vpn.status),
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
