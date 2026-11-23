import 'dart:convert';

/// 检查项状态
enum CheckStatus { success, warning, error, info }

CheckStatus parseCheckStatus(String? raw) {
  switch (raw?.toLowerCase()) {
    case 'success':
      return CheckStatus.success;
    case 'warning':
      return CheckStatus.warning;
    case 'error':
      return CheckStatus.error;
    default:
      return CheckStatus.info;
  }
}

/// 单条网络检查项
class CheckItem {
  final String id;
  final String name;
  final CheckStatus status;
  final String value;
  final String message;
  final bool fixable;
  final int durationMs;

  const CheckItem({
    required this.id,
    required this.name,
    required this.status,
    this.value = '',
    this.message = '',
    this.fixable = false,
    this.durationMs = 0,
  });

  factory CheckItem.fromMap(Map<String, dynamic> map) {
    return CheckItem(
      id: map['id']?.toString() ?? '',
      name: map['name']?.toString() ?? '',
      status: parseCheckStatus(map['status']?.toString()),
      value: map['value']?.toString() ?? '',
      message: map['message']?.toString() ?? '',
      fixable: map['fixable'] == true,
      durationMs: _toInt(map['durationMs']),
    );
  }

  static int _toInt(dynamic v) {
    if (v is int) return v;
    if (v is num) return v.toInt();
    return int.tryParse(v?.toString() ?? '') ?? 0;
  }
}

/// 网络检查汇总
class CheckReport {
  final List<CheckItem> items;
  final DateTime checkedAt;

  CheckReport({required this.items, DateTime? checkedAt})
      : checkedAt = checkedAt ?? DateTime.now();

  int count(CheckStatus status) =>
      items.where((i) => i.status == status).length;

  int get problemCount =>
      count(CheckStatus.warning) + count(CheckStatus.error);

  int get fixableCount => items.where((i) => i.fixable).length;

  String toText() {
    final buffer = StringBuffer()
      ..writeln('网络检查报告 - ${checkedAt.toString().split('.').first}')
      ..writeln('=' * 42)
      ..writeln('正常=${count(CheckStatus.success)} '
          '警告=${count(CheckStatus.warning)} '
          '失败=${count(CheckStatus.error)} '
          '提示=${count(CheckStatus.info)}');
    for (final item in items) {
      buffer.writeln('');
      buffer.writeln('[${item.status.name.toUpperCase()}] ${item.name}');
      if (item.value.isNotEmpty) buffer.writeln('  值: ${item.value}');
      if (item.message.isNotEmpty) buffer.writeln('  说明: ${item.message}');
      if (item.durationMs > 0) buffer.writeln('  耗时: ${item.durationMs}ms');
    }
    return buffer.toString();
  }
}

/// Go 端网络探测结果
class ProbeResult {
  final bool ok;
  final int latencyMs;
  final String message;

  const ProbeResult({
    required this.ok,
    this.latencyMs = 0,
    this.message = '',
  });

  factory ProbeResult.fromJson(String raw) {
    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map) {
        return ProbeResult(
          ok: decoded['ok'] == true,
          latencyMs: (decoded['latencyMs'] as num?)?.toInt() ?? 0,
          message: decoded['message']?.toString() ?? '',
        );
      }
    } catch (_) {
      // 非法 JSON 时退化为失败结果
    }
    return const ProbeResult(ok: false, message: '探测结果解析失败');
  }
}

/// 应用更新信息
class AppUpdateInfo {
  final String current;
  final String latest;
  final bool hasUpdate;
  final String downloadUrl;
  final String notes;
  final String releasedAt;

  const AppUpdateInfo({
    required this.current,
    required this.latest,
    required this.hasUpdate,
    this.downloadUrl = '',
    this.notes = '',
    this.releasedAt = '',
  });

  factory AppUpdateInfo.fromJson(String raw) {
    try {
      final decoded = jsonDecode(raw);
      if (decoded is Map) {
        return AppUpdateInfo(
          current: decoded['current']?.toString() ?? '',
          latest: decoded['latest']?.toString() ?? '',
          hasUpdate: decoded['hasUpdate'] == true,
          downloadUrl: decoded['downloadUrl']?.toString() ?? '',
          notes: decoded['notes']?.toString() ?? '',
          releasedAt: decoded['releasedAt']?.toString() ?? '',
        );
      }
    } catch (_) {
      // 忽略
    }
    throw const FormatException('无法解析版本信息');
  }
}
