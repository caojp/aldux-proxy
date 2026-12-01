import 'dart:convert';

import 'package:material_ui/material_ui.dart';
import 'package:flutter/services.dart';

/// 把任意异常/后端响应转换为可读的中文错误信息。
///
/// 规则：
/// - 剥离 `PlatformException(...)` / `Exception:` 等包装；
/// - 文本中包含 JSON（如 `{"success":false,"message":"..."}`）时提取 message 字段；
/// - 常见网络异常映射为中文提示；
/// - 兜底不返回以 `{` 开头的原始 JSON。
String friendlyError(Object error, {String fallback = '操作失败，请稍后重试'}) {
  String raw;
  if (error is PlatformException) {
    raw = error.message ?? '';
    if (raw.trim().isEmpty) raw = error.code;
  } else {
    raw = error.toString();
  }

  raw = _extractJsonMessage(raw) ?? raw;
  raw = _stripWrappers(raw);

  if (raw.trim().isEmpty || raw == 'null') return fallback;

  final lower = raw.toLowerCase();
  if (lower.contains('sockettimeoutexception') ||
      lower.contains('timed out') ||
      lower.contains('timeout')) {
    return '请求超时，请检查网络后重试';
  }
  if (lower.contains('sockexception') ||
      lower.contains('socketexception') ||
      lower.contains('connection refused') ||
      lower.contains('connection reset') ||
      lower.contains('connection closed') ||
      lower.contains('network is unreachable') ||
      lower.contains('failed host lookup') ||
      lower.contains('nodename nor servname')) {
    return '无法连接服务器，请检查网络与服务器地址';
  }
  if (lower.contains('handshakeexception') ||
      lower.contains('certificate') ||
      lower.contains('ssl')) {
    return '安全连接失败，请检查服务器证书或地址';
  }

  // 兜底：如果仍是 JSON 形态，去掉符号只保留内容
  if (raw.trimLeft().startsWith('{') || raw.trimLeft().startsWith('[')) {
    final cleaned = raw
        .replaceAll(RegExp(r'[{}"\[\]]'), ' ')
        .replaceAll(RegExp(r'\s+'), ' ')
        .trim();
    return cleaned.isEmpty ? fallback : cleaned;
  }

  return raw.trim();
}

/// 尝试从字符串中提取 JSON 的 message/msg/error/detail 字段。
String? _extractJsonMessage(String input) {
  final start = input.indexOf('{');
  final end = input.lastIndexOf('}');
  if (start < 0 || end <= start) return null;

  final candidate = input.substring(start, end + 1);
  try {
    final decoded = jsonDecode(candidate);
    if (decoded is Map) {
      for (final key in const ['message', 'msg', 'error', 'detail', 'reason']) {
        final value = decoded[key];
        if (value is String && value.trim().isNotEmpty) {
          return value;
        }
      }
    }
  } catch (_) {
    // 不是合法 JSON，保留原文
  }
  return null;
}

/// 去掉 Dart 异常包装前缀与尾部括号。
String _stripWrappers(String input) {
  var text = input.trim();
  for (final prefix in const [
    'PlatformException(',
    'Exception: ',
    'Exception:',
    'Error: ',
    'DioException [',
  ]) {
    if (text.startsWith(prefix)) {
      text = text.substring(prefix.length).trim();
    }
  }
  while (text.endsWith(')') && !text.contains('(')) {
    text = text.substring(0, text.length - 1).trim();
  }
  return text;
}

/// 统一的错误弹窗：带“关闭”按钮，不会自动消失。
Future<void> showErrorDialog(
  BuildContext context,
  Object error, {
  String title = '操作失败',
}) {
  final message = friendlyError(error);
  final scheme = Theme.of(context).colorScheme;

  return showDialog<void>(
    context: context,
    barrierDismissible: false,
    builder: (ctx) => AlertDialog(
      title: Row(
        children: [
          Icon(Icons.error_outline, color: scheme.error, size: 22),
          const SizedBox(width: 8),
          Expanded(
            child: Text(
              title,
              style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
            ),
          ),
        ],
      ),
      content: SingleChildScrollView(
        child: SelectableText(
          message,
          style: const TextStyle(fontSize: 13.5, height: 1.5),
        ),
      ),
      actions: [
        FilledButton(
          onPressed: () => Navigator.of(ctx).pop(),
          child: const Text('关闭'),
        ),
      ],
    ),
  );
}

/// 统一的提示弹窗（同样不会自动消失，用于必须让用户确认的信息）。
Future<void> showNoticeDialog(
  BuildContext context,
  String message, {
  String title = '提示',
}) {
  return showDialog<void>(
    context: context,
    barrierDismissible: false,
    builder: (ctx) => AlertDialog(
      title: Text(
        title,
        style: const TextStyle(fontSize: 16, fontWeight: FontWeight.w600),
      ),
      content: SingleChildScrollView(
        child: SelectableText(
          message,
          style: const TextStyle(fontSize: 13.5, height: 1.5),
        ),
      ),
      actions: [
        FilledButton(
          onPressed: () => Navigator.of(ctx).pop(),
          child: const Text('关闭'),
        ),
      ],
    ),
  );
}
