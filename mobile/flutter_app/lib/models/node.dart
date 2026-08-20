/// 节点数据模型
///
/// 与 Go 核心 mobile_core.MobileNodeInfo 结构对应，
/// 通过 MethodChannel 以 Map 形式传递。
class Node {
  /// 节点唯一 ID
  final String id;

  /// 节点名称
  final String name;

  /// 节点地址
  final String address;

  /// 节点端口
  final int port;

  /// 节点地理位置
  final String location;

  /// 节点状态（online / offline / maintenance 等）
  final String status;

  const Node({
    required this.id,
    required this.name,
    required this.address,
    required this.port,
    required this.location,
    required this.status,
  });

  /// 从 MethodChannel 返回的 Map 构造节点对象
  factory Node.fromMap(Map<String, dynamic> map) {
    return Node(
      id: map['id']?.toString() ?? '',
      name: map['name']?.toString() ?? '',
      address: map['address']?.toString() ?? '',
      port: map['port'] is int
          ? map['port'] as int
          : int.tryParse(map['port']?.toString() ?? '') ?? 0,
      location: map['location']?.toString() ?? '',
      status: map['status']?.toString() ?? 'unknown',
    );
  }

  /// 转换为 Map，方便序列化或日志输出
  Map<String, dynamic> toMap() {
    return {
      'id': id,
      'name': name,
      'address': address,
      'port': port,
      'location': location,
      'status': status,
    };
  }

  /// 节点是否在线
  bool get isOnline => status.toLowerCase() == 'online';

  @override
  String toString() {
    return 'Node(id: $id, name: $name, location: $location, status: $status)';
  }
}
