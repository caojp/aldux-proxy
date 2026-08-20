/// 用户数据模型
///
/// 与 Go 核心 mobile_core.MobileUserInfo 结构对应。
class User {
  /// 用户 ID
  final int id;

  /// 用户名
  final String username;

  /// 邮箱
  final String email;

  /// 流量总额（字节）
  final int trafficTotal;

  /// 已用流量（字节）
  final int trafficUsed;

  /// 是否启用
  final bool enabled;

  /// 账户过期时间（Unix 时间戳，秒）
  final int expiresAt;

  const User({
    required this.id,
    required this.username,
    required this.email,
    required this.trafficTotal,
    required this.trafficUsed,
    required this.enabled,
    required this.expiresAt,
  });

  /// 从 MethodChannel 返回的 Map 构造用户对象
  factory User.fromMap(Map<String, dynamic> map) {
    return User(
      id: _toInt(map['id']),
      username: map['username']?.toString() ?? '',
      email: map['email']?.toString() ?? '',
      trafficTotal: _toInt(map['trafficTotal']),
      trafficUsed: _toInt(map['trafficUsed']),
      enabled: map['enabled'] is bool
          ? map['enabled'] as bool
          : map['enabled']?.toString() == 'true',
      expiresAt: _toInt(map['expiresAt']),
    );
  }

  /// 兼容 int / num / String 的整数解析
  static int _toInt(dynamic value) {
    if (value == null) return 0;
    if (value is int) return value;
    if (value is num) return value.toInt();
    return int.tryParse(value.toString()) ?? 0;
  }

  /// 剩余流量（字节）
  int get trafficRemaining =>
      trafficTotal > trafficUsed ? trafficTotal - trafficUsed : 0;

  /// 账户是否已过期
  bool get isExpired {
    if (expiresAt <= 0) return false;
    return DateTime.now().millisecondsSinceEpoch ~/ 1000 > expiresAt;
  }

  /// 转换为 Map
  Map<String, dynamic> toMap() {
    return {
      'id': id,
      'username': username,
      'email': email,
      'trafficTotal': trafficTotal,
      'trafficUsed': trafficUsed,
      'enabled': enabled,
      'expiresAt': expiresAt,
    };
  }

  @override
  String toString() {
    return 'User(id: $id, username: $username, email: $email, enabled: $enabled)';
  }
}
