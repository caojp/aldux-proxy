import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';

import '../models/node.dart';
import '../models/user.dart';

/// VPN 连接状态枚举
///
/// 与 Go 端 StatusCallback.OnStatusChanged 上报的状态字符串对应。
enum VpnStatus {
  disconnected, // 未连接
  connecting, // 正在连接节点
  connected, // 节点已连接
  vpnActive, // VPN 已启动
  error, // 错误
  unknown, // 未知
}

/// 把 Go 端上报的状态字符串解析为枚举
VpnStatus _parseStatus(String? raw) {
  switch (raw?.toLowerCase()) {
    case 'disconnected':
      return VpnStatus.disconnected;
    case 'connecting':
      return VpnStatus.connecting;
    case 'connected':
      return VpnStatus.connected;
    case 'vpn_active':
    case 'vpnactive':
      return VpnStatus.vpnActive;
    case 'error':
      return VpnStatus.error;
    default:
      return VpnStatus.unknown;
  }
}

/// VPN 服务类
///
/// 通过 MethodChannel ("aldux_proxy/vpn") 调用 Go 核心，
/// 通过 EventChannel ("aldux_proxy/vpn/events") 接收状态和流量回调。
/// 继承 ChangeNotifier，UI 通过 Provider 监听状态变化。
class VpnService extends ChangeNotifier {
  // ---- Channel ----
  static const MethodChannel _methodChannel =
      MethodChannel('aldux_proxy/vpn');
  static const EventChannel _eventChannel =
      EventChannel('aldux_proxy/vpn/events');

  StreamSubscription<dynamic>? _eventSub;

  // ---- 状态 ----
  VpnStatus _status = VpnStatus.disconnected;
  VpnStatus get status => _status;

  /// 上次状态变更时间
  DateTime? _statusChangedAt;
  DateTime? get statusChangedAt => _statusChangedAt;

  /// 当前选中的节点 ID
  String? _selectedNodeId;
  String? get selectedNodeId => _selectedNodeId;

  /// 节点列表
  List<Node> _nodes = [];
  List<Node> get nodes => List.unmodifiable(_nodes);

  /// 当前用户信息
  User? _user;
  User? get user => _user;

  /// 上传流量（字节）
  int _uploadBytes = 0;
  int get uploadBytes => _uploadBytes;

  /// 下载流量（字节）
  int _downloadBytes = 0;
  int get downloadBytes => _downloadBytes;

  /// 最近一次连接开始时间（用于计算连接时长）
  DateTime? _connectedSince;
  DateTime? get connectedSince => _connectedSince;

  /// 最近一次错误信息
  String? _lastError;
  String? get lastError => _lastError;

  /// 是否正在处理中（按钮防抖）
  bool _busy = false;
  bool get busy => _busy;

  /// 服务是否已经初始化（已登录或 token 已恢复）
  bool _initialized = false;
  bool get initialized => _initialized;

  VpnService() {
    _startEventListening();
  }

  // ============================================================
  //  EventChannel 监听
  // ============================================================

  void _startEventListening() {
    _eventSub = _eventChannel.receiveBroadcastStream().listen(
      _handleEvent,
      onError: (Object e) {
        debugPrint('[VpnService] 事件流错误: $e');
      },
      onDone: () {
        debugPrint('[VpnService] 事件流已关闭');
      },
    );
  }

  /// 处理 Go 端推送的事件
  ///
  /// 事件格式：{"type": "status" | "traffic", ...}
  void _handleEvent(dynamic event) {
    if (event is! Map) {
      // 兼容 JSON 字符串形式
      if (event is String) {
        try {
          final decoded = jsonDecode(event);
          if (decoded is Map) {
            _handleEventMap(decoded.cast<String, dynamic>());
          }
        } catch (_) {
          debugPrint('[VpnService] 无法解析事件: $event');
        }
      }
      return;
    }
    _handleEventMap(event.cast<String, dynamic>());
  }

  void _handleEventMap(Map<String, dynamic> evt) {
    final type = evt['type']?.toString();
    switch (type) {
      case 'status':
        final raw = evt['status']?.toString();
        _setStatus(_parseStatus(raw));
        if (evt['message'] != null) {
          _lastError = evt['message'].toString();
        }
        break;
      case 'traffic':
        _uploadBytes = _toInt(evt['upload']);
        _downloadBytes = _toInt(evt['download']);
        notifyListeners();
        break;
      default:
        debugPrint('[VpnService] 未知事件类型: $type');
    }
  }

  void _setStatus(VpnStatus next) {
    if (_status == next) return;
    _status = next;
    _statusChangedAt = DateTime.now();
    if (next == VpnStatus.connected || next == VpnStatus.vpnActive) {
      _connectedSince ??= DateTime.now();
    }
    if (next == VpnStatus.disconnected || next == VpnStatus.error) {
      _connectedSince = null;
    }
    notifyListeners();
  }

  void _setBusy(bool value) {
    if (_busy == value) return;
    _busy = value;
    notifyListeners();
  }

  // ============================================================
  //  业务方法（与 Go 核心 mobile_core.CoreClient 对应）
  // ============================================================

  /// 使用用户名密码登录
  ///
  /// 返回的 User 和节点列表会缓存到本类状态中。
  Future<User> login(String managerAddr, String username, String password) async {
    _setBusy(true);
    try {
      final result = await _methodChannel.invokeMethod<Map>('login', {
        'managerAddr': managerAddr,
        'username': username,
        'password': password,
      });
      _applyLoginResult(result, managerAddr);
      _initialized = true;
      return _user!;
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  /// 使用 Token 登录（自动续期 / 启动时恢复会话）
  Future<User> loginWithToken(String managerAddr, String token) async {
    _setBusy(true);
    try {
      final result = await _methodChannel.invokeMethod<Map>('loginWithToken', {
        'managerAddr': managerAddr,
        'token': token,
      });
      _applyLoginResult(result, managerAddr);
      _initialized = true;
      return _user!;
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  /// 拉取节点列表
  Future<List<Node>> getNodes() async {
    final raw = await _methodChannel.invokeMethod<List>('getNodes');
    final list = <Node>[];
    if (raw != null) {
      for (final item in raw) {
        if (item is Map) {
          list.add(Node.fromMap(item.cast<String, dynamic>()));
        }
      }
    }
    _nodes = list;
    notifyListeners();
    return List.unmodifiable(_nodes);
  }

  /// 连接到指定节点
  Future<void> connectNode(String nodeId) async {
    _setBusy(true);
    try {
      await _methodChannel.invokeMethod('connectNode', {'nodeId': nodeId});
      _selectedNodeId = nodeId;
      _setStatus(VpnStatus.connecting);
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      _setStatus(VpnStatus.error);
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  /// 启动 VPN（fd 来自 Android VpnService 的 TUN 描述符）
  Future<void> startVPN(int fd) async {
    _setBusy(true);
    try {
      await _methodChannel.invokeMethod('startVPN', {'fd': fd});
      _setStatus(VpnStatus.vpnActive);
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      _setStatus(VpnStatus.error);
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  /// 停止 VPN（仅停 TUN 转发，保留节点连接）
  Future<void> stopVPN() async {
    _setBusy(true);
    try {
      await _methodChannel.invokeMethod('stopVPN');
      _setStatus(VpnStatus.connected);
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  /// 断开节点连接（同时停止 VPN）
  Future<void> disconnect() async {
    _setBusy(true);
    try {
      await _methodChannel.invokeMethod('disconnect');
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
    } finally {
      _selectedNodeId = null;
      _uploadBytes = 0;
      _downloadBytes = 0;
      _connectedSince = null;
      _setStatus(VpnStatus.disconnected);
      _setBusy(false);
    }
  }

  /// 查询统计信息
  ///
  /// 返回 {upload, download, isActive, connectedAt} 形式的 Map。
  Future<Map<String, dynamic>> getStats() async {
    final result =
        await _methodChannel.invokeMethod<Map>('getStats');
    if (result == null) return {};
    final map = Map<String, dynamic>.from(result);
    // 同步刷新本地缓存
    _uploadBytes = _toInt(map['upload']);
    _downloadBytes = _toInt(map['download']);
    final active = map['isActive'] == true;
    final connectedAt = _toInt(map['connectedAt']);
    if (active && _connectedSince == null && connectedAt > 0) {
      _connectedSince =
          DateTime.fromMillisecondsSinceEpoch(connectedAt * 1000);
    }
    notifyListeners();
    return map;
  }

  // ============================================================
  //  内部工具
  // ============================================================

  /// 应用 login / loginWithToken 返回结果
  void _applyLoginResult(Map? result, String managerAddr) {
    if (result == null) return;
    final userMap = result['user'];
    if (userMap is Map) {
      _user = User.fromMap(userMap.cast<String, dynamic>());
    }
    final nodesRaw = result['nodes'];
    if (nodesRaw is List) {
      _nodes = nodesRaw
          .whereType<Map>()
          .map((m) => Node.fromMap(m.cast<String, dynamic>()))
          .toList();
    }
    _setStatus(VpnStatus.disconnected);
    notifyListeners();
  }

  static int _toInt(dynamic v) {
    if (v == null) return 0;
    if (v is int) return v;
    if (v is num) return v.toInt();
    return int.tryParse(v.toString()) ?? 0;
  }

  /// 重置内部状态（登出时调用）
  void reset() {
    _user = null;
    _nodes = [];
    _selectedNodeId = null;
    _uploadBytes = 0;
    _downloadBytes = 0;
    _connectedSince = null;
    _lastError = null;
    _initialized = false;
    _setStatus(VpnStatus.disconnected);
  }

  @override
  void dispose() {
    _eventSub?.cancel();
    _eventSub = null;
    super.dispose();
  }
}
