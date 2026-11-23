import 'package:flutter/foundation.dart';

/// 单条日志
class LogEntry {
  final DateTime time;
  final String level;
  final String message;
  final String? source;

  const LogEntry({
    required this.time,
    required this.level,
    required this.message,
    this.source,
  });

  String get formattedTime {
    final t = time;
    String two(int v) => v.toString().padLeft(2, '0');
    return '${two(t.hour)}:${two(t.minute)}:${two(t.second)}';
  }

  /// 导出用的完整时间
  String get fullTime {
    final t = time;
    String two(int v) => v.toString().padLeft(2, '0');
    return '${t.year}-${two(t.month)}-${two(t.day)} '
        '${two(t.hour)}:${two(t.minute)}:${two(t.second)}';
  }
}

/// 日志中心：环形缓冲保存最近日志，最多 1000 条。
class LogStore extends ChangeNotifier {
  static const int maxEntries = 1000;

  final List<LogEntry> _entries = [];

  List<LogEntry> get entries => List.unmodifiable(_entries);

  bool get isEmpty => _entries.isEmpty;

  void add(String level, String message, {String? source}) {
    _entries.add(LogEntry(
      time: DateTime.now(),
      level: level.toUpperCase(),
      message: message,
      source: source,
    ));
    if (_entries.length > maxEntries) {
      _entries.removeRange(0, _entries.length - maxEntries);
    }
    notifyListeners();
  }

  void clear() {
    if (_entries.isEmpty) return;
    _entries.clear();
    notifyListeners();
  }

  /// 导出文本（按时间正序）
  String exportText() {
    final buffer = StringBuffer()
      ..writeln('# Aldux Proxy 日志导出')
      ..writeln('# 导出时间: ${DateTime.now()}')
      ..writeln('# 共 ${_entries.length} 条')
      ..writeln();
    for (final e in _entries) {
      buffer.writeln('${e.fullTime} [${e.level}] ${e.message}');
    }
    return buffer.toString();
  }
}
