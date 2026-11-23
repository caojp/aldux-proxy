import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/captcha.dart';
import '../models/feedback.dart';
import '../models/network_check.dart';
import '../models/node.dart';
import '../models/user.dart';
import '../widgets/app_dialogs.dart';
import 'log_store.dart';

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
/// 通过 EventChannel ("aldux_proxy/vpn/events") 接收状态、流量和日志回调。
class VpnService extends ChangeNotifier {
  // ---- Channel ----
  static const MethodChannel _methodChannel = MethodChannel('aldux_proxy/vpn');
  static const EventChannel _eventChannel =
      EventChannel('aldux_proxy/vpn/events');

  /// 日志中心
  final LogStore logStore;

  StreamSubscription<dynamic>? _eventSub;

  VpnService(this.logStore) {
    _startEventListening();
  }

  // ---- 状态 ----
  VpnStatus _status = VpnStatus.disconnected;
  VpnStatus get status => _status;

  DateTime? _statusChangedAt;
  DateTime? get statusChangedAt => _statusChangedAt;

  /// 当前服务器地址
  String? _managerAddr;
  String? get managerAddr => _managerAddr;

  /// 登录 Token（用于下次启动恢复会话）
  String? _token;
  String? get token => _token;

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

  /// 实时上下行速率（字节/秒）
  double _uploadSpeed = 0;
  double get uploadSpeed => _uploadSpeed;

  double _downloadSpeed = 0;
  double get downloadSpeed => _downloadSpeed;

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

  /// 应用版本号（原生读取）
  String _appVersion = '1.0.0';
  String get appVersion => _appVersion;

  /// 当前选中的节点对象
  Node? get currentNode {
    for (final node in _nodes) {
      if (node.id == _selectedNodeId) return node;
    }
    return null;
  }

  /// 默认节点：第一个在线节点，否则第一个节点
  Node? get defaultNode {
    for (final node in _nodes) {
      if (node.isOnline) return node;
    }
    return _nodes.isEmpty ? null : _nodes.first;
  }

  /// 剩余流量（按用户配额计算）
  int get trafficRemaining {
    final u = _user;
    if (u == null) return 0;
    return u.trafficRemaining;
  }

  // 速率采样
  DateTime? _lastSampleAt;
  int _lastUp = 0;
  int _lastDown = 0;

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

  void _handleEvent(dynamic event) {
    if (event is! Map) {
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
        _updateTraffic(_toInt(evt['upload']), _toInt(evt['download']));
        break;
      case 'vpnStarted':
        _setStatus(VpnStatus.vpnActive);
        break;
      case 'vpnStopped':
        _setStatus(VpnStatus.connected);
        break;
      case 'vpnError':
        _lastError = evt['error']?.toString();
        logStore.add('ERROR', _lastError ?? 'VPN 错误', source: 'native');
        _setStatus(VpnStatus.error);
        break;
      case 'log':
        final level = evt['level']?.toString() ?? 'INFO';
        final message = evt['message']?.toString() ?? '';
        logStore.add(level, message, source: 'core');
        break;
      default:
        break;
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

  void _updateTraffic(int upload, int download) {
    final now = DateTime.now();
    if (_lastSampleAt != null) {
      final seconds =
          now.difference(_lastSampleAt!).inMilliseconds / 1000.0;
      if (seconds >= 0.5) {
        final du = upload - _lastUp;
        final dd = download - _lastDown;
        _uploadSpeed = du > 0 ? du / seconds : 0;
        _downloadSpeed = dd > 0 ? dd / seconds : 0;
        _lastSampleAt = now;
        _lastUp = upload;
        _lastDown = download;
      }
    } else {
      _lastSampleAt = now;
      _lastUp = upload;
      _lastDown = download;
    }
    _uploadBytes = upload;
    _downloadBytes = download;
    notifyListeners();
  }

  // ============================================================
  //  认证
  // ============================================================

  /// 使用用户名密码登录（Go 内部自动完成验证码，供自动登录兜底）
  Future<User> login(
      String managerAddr, String username, String password) async {
    _setBusy(true);
    try {
      final result = await _methodChannel.invokeMethod<Map>('login', {
        'managerAddr': managerAddr,
        'username': username,
        'password': password,
      });
      _applyLoginResult(result, managerAddr);
      await _restoreSelectedNode();
      return _user!;
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  /// 使用滑块验证得到的 token 登录
  Future<User> loginWithCaptcha(String managerAddr, String username,
      String password, String captchaToken) async {
    _setBusy(true);
    try {
      final result =
          await _methodChannel.invokeMethod<Map>('loginWithCaptcha', {
        'managerAddr': managerAddr,
        'username': username,
        'password': password,
        'captchaToken': captchaToken,
      });
      _applyLoginResult(result, managerAddr);
      await _restoreSelectedNode();
      return _user!;
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  /// 使用 Token 登录（启动时恢复会话）
  Future<User> loginWithToken(String managerAddr, String token) async {
    _setBusy(true);
    try {
      final result = await _methodChannel.invokeMethod<Map>('loginWithToken', {
        'managerAddr': managerAddr,
        'token': token,
      });
      _applyLoginResult(result, managerAddr);
      await _restoreSelectedNode();
      return _user!;
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  // ============================================================
  //  滑块验证码
  // ============================================================

  Future<Captcha> getCaptcha(String managerAddr) async {
    final result = await _methodChannel.invokeMethod<Map>('getCaptcha', {
      'managerAddr': managerAddr,
    });
    if (result == null) {
      throw PlatformException(code: 'CAPTCHA_EMPTY', message: '验证码为空');
    }
    final captcha = Captcha.fromMap(result.cast<String, dynamic>());
    if (!captcha.isValid) {
      throw PlatformException(
          code: 'CAPTCHA_INVALID', message: '验证码数据不完整');
    }
    return captcha;
  }

  Future<String> verifyCaptcha(
      String managerAddr, String captchaId, int sliderX) async {
    final token = await _methodChannel
        .invokeMethod<String>('verifyCaptcha', {
      'managerAddr': managerAddr,
      'captchaId': captchaId,
      'sliderX': sliderX,
    });
    if (token == null || token.isEmpty) {
      throw PlatformException(code: 'CAPTCHA_FAILED', message: '验证失败');
    }
    return token;
  }

  // ============================================================
  //  节点
  // ============================================================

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
    await _restoreSelectedNode();
    return List.unmodifiable(_nodes);
  }

  /// 选择节点并持久化（不自动连接，由调用方决定）
  Future<void> selectNode(String nodeId) async {
    _selectedNodeId = nodeId;
    notifyListeners();
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString('selected_node_id', nodeId);
  }

  Future<void> connectNode(String nodeId) async {
    _setBusy(true);
    _setStatus(VpnStatus.connecting);
    try {
      await _methodChannel.invokeMethod('connectNode', {'nodeId': nodeId});
      _selectedNodeId = nodeId;
      final prefs = await SharedPreferences.getInstance();
      await prefs.setString('selected_node_id', nodeId);
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      logStore.add('ERROR', '连接节点失败: $_lastError', source: 'ui');
      _setStatus(VpnStatus.error);
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

  Future<void> startVPN(int fd) async {
    _setBusy(true);
    try {
      await _methodChannel.invokeMethod('startVPN', {'fd': fd});
      _setStatus(VpnStatus.vpnActive);
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
      logStore.add('ERROR', '启动 VPN 失败: $_lastError', source: 'ui');
      _setStatus(VpnStatus.error);
      rethrow;
    } finally {
      _setBusy(false);
    }
  }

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

  Future<void> disconnect() async {
    _setBusy(true);
    try {
      await _methodChannel.invokeMethod('disconnect');
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
    } finally {
      _uploadBytes = 0;
      _downloadBytes = 0;
      _uploadSpeed = 0;
      _downloadSpeed = 0;
      _lastSampleAt = null;
      _lastUp = 0;
      _lastDown = 0;
      _connectedSince = null;
      _setStatus(VpnStatus.disconnected);
      _setBusy(false);
    }
  }

  // ============================================================
  //  统计 / 资料
  // ============================================================

  Future<Map<String, dynamic>> getStats() async {
    final result = await _methodChannel.invokeMethod<Map>('getStats');
    if (result == null) return {};
    final map = Map<String, dynamic>.from(result);
    _updateTraffic(_toInt(map['upload']), _toInt(map['download']));
    final active = map['isActive'] == true;
    final connectedAt = _toInt(map['connectedAt']);
    if (active && _connectedSince == null && connectedAt > 0) {
      _connectedSince =
          DateTime.fromMillisecondsSinceEpoch(connectedAt * 1000);
    }
    return map;
  }

  /// 刷新账户资料（流量/到期时间）
  Future<void> refreshProfile() async {
    final result = await _methodChannel.invokeMethod<Map>('getProfile');
    if (result == null) return;
    _user = User.fromMap(result.cast<String, dynamic>());
    notifyListeners();
  }

  Future<void> changePassword(String oldPassword, String newPassword) async {
    await _methodChannel.invokeMethod('changePassword', {
      'oldPassword': oldPassword,
      'newPassword': newPassword,
    });
  }

  // ============================================================
  //  网络检查 / 修复
  // ============================================================

  /// Go 端隧道 / DNS / 本地代理探测
  Future<Map<String, ProbeResult>> probe() async {
    final raw = await _methodChannel.invokeMethod<Map>('probe');
    final result = <String, ProbeResult>{};
    if (raw != null) {
      raw.forEach((key, value) {
        result[key.toString()] = ProbeResult.fromJson(value?.toString() ?? '');
      });
    }
    return result;
  }

  Future<CheckReport> networkCheck() async {
    final items = <CheckItem>[];

    try {
      final raw = await _methodChannel.invokeMethod<List>('networkCheck');
      if (raw != null) {
        for (final item in raw) {
          if (item is Map) {
            items.add(CheckItem.fromMap(item.cast<String, dynamic>()));
          }
        }
      }
    } catch (e) {
      items.add(CheckItem(
        id: 'native',
        name: '原生检查',
        status: CheckStatus.error,
        message: '检查失败: ${friendlyError(e)}',
      ));
    }

    final connected = _status == VpnStatus.connected ||
        _status == VpnStatus.vpnActive;

    if (_initialized && connected) {
      try {
        final probes = await probe();
        items.addAll(_probeItems(probes));
      } catch (e) {
        items.add(CheckItem(
          id: 'probe',
          name: '隧道探测',
          status: CheckStatus.warning,
          message: '探测失败: ${friendlyError(e)}',
        ));
      }
    } else {
      final reason = _initialized ? '未连接节点，跳过隧道探测' : '尚未登录，跳过隧道探测';
      items.addAll([
        CheckItem(
          id: 'node_tunnel',
          name: '节点隧道',
          status: CheckStatus.info,
          message: reason,
        ),
        CheckItem(
          id: 'dns',
          name: 'DNS 解析',
          status: CheckStatus.info,
          message: reason,
        ),
        CheckItem(
          id: 'local_proxy',
          name: '本地代理',
          status: CheckStatus.info,
          message: _status == VpnStatus.vpnActive
              ? 'VPN 已启动，本地代理应可用'
              : 'VPN 未启动，本地代理未监听',
        ),
      ]);
    }

    return CheckReport(items: items);
  }

  List<CheckItem> _probeItems(Map<String, ProbeResult> probes) {
    CheckItem build(String id, String name, ProbeResult? r, String okText,
        {bool vpnRequired = false}) {
      final ok = r?.ok == true;
      final status = ok
          ? CheckStatus.success
          : (vpnRequired && _status != VpnStatus.vpnActive
              ? CheckStatus.info
              : CheckStatus.error);
      return CheckItem(
        id: id,
        name: name,
        status: status,
        value: ok && (r?.latencyMs ?? 0) > 0 ? '${r!.latencyMs}ms' : '',
        message: ok ? okText : (r?.message ?? '不可用'),
      );
    }

    return [
      build('node_tunnel', '节点隧道', probes['tunnel'], '隧道可正常访问公网'),
      build('dns', 'DNS 解析', probes['dns'], '隧道 DNS 解析正常'),
      build('local_proxy', '本地代理', probes['localProxy'], '本地代理端口 1080 正常',
          vpnRequired: true),
    ];
  }

  /// 一键修复：停止 VPN、断开节点、清理 TUN，然后重新检查
  Future<CheckReport> repairNetwork() async {
    try {
      await _methodChannel.invokeMethod('repairNetwork');
    } on PlatformException catch (e) {
      _lastError = e.message ?? e.code;
    }
    _status = VpnStatus.disconnected;
    _uploadBytes = 0;
    _downloadBytes = 0;
    _uploadSpeed = 0;
    _downloadSpeed = 0;
    _lastSampleAt = null;
    _lastUp = 0;
    _lastDown = 0;
    _connectedSince = null;
    notifyListeners();
    logStore.add('INFO', '已执行网络修复：VPN 与 TUN 状态已重置', source: 'ui');
    return networkCheck();
  }

  // ============================================================
  //  版本 / 日志导出
  // ============================================================

  Future<String> getAppVersion() async {
    try {
      final version =
          await _methodChannel.invokeMethod<String>('getAppVersion');
      if (version != null && version.isNotEmpty) {
        _appVersion = version;
      }
    } catch (_) {
      // 保持默认版本号
    }
    return _appVersion;
  }

  Future<AppUpdateInfo> checkAppUpdate() async {
    final addr = _managerAddr ??
        (await SharedPreferences.getInstance()).getString('manager_addr') ??
        '';
    if (addr.isEmpty) {
      throw Exception('请先填写服务器地址');
    }
    final current = await getAppVersion();
    String? raw;
    try {
      raw = await _methodChannel.invokeMethod<String>('checkAppUpdate', {
        'managerAddr': addr,
        'currentVersion': current,
      });
    } catch (e) {
      final text = e.toString();
      if (text.contains('404') || text.contains('decode')) {
        throw Exception('服务端暂未提供版本信息，请部署最新服务端后重试');
      }
      rethrow;
    }
    if (raw == null || raw.isEmpty) {
      throw Exception('服务端未返回版本信息');
    }
    return AppUpdateInfo.fromJson(raw);
  }

  /// 导出日志到应用私有目录，返回文件绝对路径
  Future<String> exportLogs() async {
    final path = await _methodChannel.invokeMethod<String>('exportLogs', {
      'content': logStore.exportText(),
    });
    return path ?? '';
  }

  // ============================================================
  //  反馈
  // ============================================================

  /// 提交反馈（标题 + 描述 + 本地附件路径）
  Future<FeedbackDetail> createFeedback({
    required String title,
    required String description,
    List<String> filePaths = const [],
  }) async {
    final raw = await _methodChannel.invokeMethod<String>('createFeedback', {
      'title': title,
      'description': description,
      'filePaths': jsonEncode(filePaths),
    });
    if (raw == null || raw.isEmpty) {
      throw PlatformException(code: 'FEEDBACK_EMPTY', message: '服务端未返回反馈信息');
    }
    return FeedbackDetail.fromJson(raw);
  }

  /// 我的反馈列表
  Future<List<FeedbackSummary>> listFeedbacks() async {
    final raw = await _methodChannel.invokeMethod<String>('listFeedbacks');
    if (raw == null || raw.isEmpty) return const [];
    return FeedbackDetail.listFromJson(raw);
  }

  /// 反馈详情（含管理员回复）
  Future<FeedbackDetail> getFeedback(int id) async {
    final raw = await _methodChannel.invokeMethod<String>('getFeedback', {
      'id': id,
    });
    if (raw == null || raw.isEmpty) {
      throw PlatformException(code: 'FEEDBACK_EMPTY', message: '服务端未返回反馈详情');
    }
    return FeedbackDetail.fromJson(raw);
  }

  /// 回复自己的反馈
  Future<FeedbackDetail> replyFeedback({
    required int id,
    required String content,
    List<String> filePaths = const [],
  }) async {
    final raw = await _methodChannel.invokeMethod<String>('replyFeedback', {
      'id': id,
      'content': content,
      'filePaths': jsonEncode(filePaths),
    });
    if (raw == null || raw.isEmpty) {
      throw PlatformException(code: 'FEEDBACK_EMPTY', message: '服务端未返回反馈详情');
    }
    return FeedbackDetail.fromJson(raw);
  }

  /// 下载附件到应用缓存目录，返回本地路径
  Future<String> downloadFeedbackAttachment(int id) async {
    final path = await _methodChannel.invokeMethod<String>(
      'downloadFeedbackAttachment',
      {'id': id},
    );
    if (path == null || path.isEmpty) {
      throw PlatformException(code: 'FEEDBACK_DOWNLOAD_EMPTY', message: '附件下载失败');
    }
    return path;
  }

  // ============================================================
  //  内部工具
  // ============================================================

  void _applyLoginResult(Map? result, String managerAddr) {
    if (result == null) return;
    _managerAddr = managerAddr;
    _token = result['token']?.toString();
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
    _initialized = true;
    _setStatus(VpnStatus.disconnected);
    notifyListeners();
  }

  /// 恢复上次选择的节点；没有记录时默认选中第一个在线节点。
  Future<void> _restoreSelectedNode() async {
    if (_nodes.isEmpty) {
      _selectedNodeId = null;
      notifyListeners();
      return;
    }
    final prefs = await SharedPreferences.getInstance();
    final saved = prefs.getString('selected_node_id');
    final exists = _nodes.any((n) => n.id == saved);
    _selectedNodeId = exists ? saved : defaultNode?.id;
    if (_selectedNodeId != null) {
      await prefs.setString('selected_node_id', _selectedNodeId!);
    }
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
    _uploadSpeed = 0;
    _downloadSpeed = 0;
    _lastSampleAt = null;
    _lastUp = 0;
    _lastDown = 0;
    _connectedSince = null;
    _lastError = null;
    _initialized = false;
    _managerAddr = null;
    _token = null;
    _setStatus(VpnStatus.disconnected);
  }

  @override
  void dispose() {
    _eventSub?.cancel();
    super.dispose();
  }
}
