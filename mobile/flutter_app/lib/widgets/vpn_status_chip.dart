import 'package:material_ui/material_ui.dart';

import '../services/vpn_service.dart';
import '../utils/vpn_display.dart';

/// 顶部状态胶囊：展示当前 VPN 状态。
class VpnStatusChip extends StatelessWidget {
  const VpnStatusChip({super.key, required this.status});

  final VpnStatus status;

  @override
  Widget build(BuildContext context) {
    final color = vpnStatusColor(status);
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
          Text(
            vpnStatusLabel(status),
            style: TextStyle(color: color, fontSize: 12),
          ),
        ],
      ),
    );
  }
}
