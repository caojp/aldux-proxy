/// 字节数格式化：把字节数转为带单位的可读字符串。
String formatBytes(num bytes) {
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var size = bytes.toDouble();
  var i = 0;
  while (size >= 1024 && i < units.length - 1) {
    size /= 1024;
    i++;
  }
  final fixed = size >= 100 ? 0 : (size >= 10 ? 1 : 2);
  return '${size.toStringAsFixed(fixed)} ${units[i]}';
}

/// 速率格式化：字节/秒 → 人类可读。
String formatSpeed(num bytesPerSecond) {
  if (bytesPerSecond <= 0) return '0 B/s';
  return '${formatBytes(bytesPerSecond)}/s';
}

/// 时长格式化：把「起始时间 → 现在」的间隔格式化为 `HH:MM:SS`。
String formatDuration(DateTime? since) {
  if (since == null) return '—';
  final diff = DateTime.now().difference(since);
  final h = diff.inHours.toString().padLeft(2, '0');
  final m = (diff.inMinutes % 60).toString().padLeft(2, '0');
  final s = (diff.inSeconds % 60).toString().padLeft(2, '0');
  return '$h:$m:$s';
}

/// Unix 秒 → `yyyy-MM-dd`（0 或负数表示永久）
String formatExpiry(int unixSeconds) {
  if (unixSeconds <= 0) return '永久';
  final d = DateTime.fromMillisecondsSinceEpoch(unixSeconds * 1000);
  String two(int v) => v.toString().padLeft(2, '0');
  return '${d.year}-${two(d.month)}-${two(d.day)}';
}

/// Unix 秒 → `yyyy-MM-dd HH:mm`
String formatDateTime(int unixSeconds) {
  if (unixSeconds <= 0) return '—';
  final d = DateTime.fromMillisecondsSinceEpoch(unixSeconds * 1000);
  String two(int v) => v.toString().padLeft(2, '0');
  return '${d.year}-${two(d.month)}-${two(d.day)} '
      '${two(d.hour)}:${two(d.minute)}';
}

/// 流量占比（0~1），总流量未知时返回 null。
double? trafficRatio(int used, int total) {
  if (total <= 0) return null;
  return (used / total).clamp(0.0, 1.0);
}
