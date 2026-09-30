import 'package:flutter/material.dart';

import '../services/vpn_service.dart';

/// VPN 状态的展示文案（全局唯一来源）。
///
/// 此前 `home_screen.dart` 中顶部状态胶囊与统计页各写了一份几乎相同的
/// switch 表达式，且 `vpnActive` 的文案不一致（"VPN 中" vs "VPN 已启用"）。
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
Color vpnStatusColor(VpnStatus status) {
  return switch (status) {
    VpnStatus.disconnected => Colors.white54,
    VpnStatus.connecting => Colors.amber,
    VpnStatus.connected => Colors.lightBlue,
    VpnStatus.vpnActive => Colors.greenAccent,
    VpnStatus.error => Colors.redAccent,
    VpnStatus.unknown => Colors.white54,
  };
}
