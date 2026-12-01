import 'package:material_ui/material_ui.dart';

import '../services/vpn_service.dart';

/// VPN 状态的展示文案（全局唯一来源）。
String vpnStatusLabel(VpnStatus status) {
  return switch (status) {
    VpnStatus.disconnected => '未连接',
    VpnStatus.connecting => '连接中',
    VpnStatus.connected => '已连接',
    VpnStatus.vpnActive => 'VPN 已启用',
    VpnStatus.error => '错误',
    VpnStatus.unknown => '未知',
  };
}

/// VPN 状态的展示颜色（全局唯一来源）。
///
/// 使用深浅主题下都能辨识的中性色，避免浅色主题下白色文字不可见。
Color vpnStatusColor(VpnStatus status) {
  return switch (status) {
    VpnStatus.disconnected => const Color(0xFF94A3B8),
    VpnStatus.connecting => const Color(0xFFF59E0B),
    VpnStatus.connected => const Color(0xFF3B82F6),
    VpnStatus.vpnActive => const Color(0xFF10B981),
    VpnStatus.error => const Color(0xFFEF4444),
    VpnStatus.unknown => const Color(0xFF94A3B8),
  };
}
