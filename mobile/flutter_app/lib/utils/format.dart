/// 字节数格式化：把字节数转为带单位的可读字符串。
///
/// 此前作为私有方法写在 `_StatsPageState` 内部，无法被其它页面复用。
String formatBytes(int bytes) {
  if (bytes <= 0) return '0 B';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  var size = bytes.toDouble();
  var i = 0;
  while (size >= 1024 && i < units.length - 1) {
    size /= 1024;
    i++;
  }
  return '${size.toStringAsFixed(size >= 100 ? 0 : 2)} ${units[i]}';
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
