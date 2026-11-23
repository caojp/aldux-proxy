import 'dart:convert';
import 'dart:typed_data';

/// 滑块验证码挑战
class Captcha {
  final String captchaId;
  final String background;
  final String slider;
  final int sliderX;
  final int sliderY;
  final int sliderWidth;
  final int sliderHeight;

  const Captcha({
    required this.captchaId,
    required this.background,
    required this.slider,
    required this.sliderX,
    required this.sliderY,
    required this.sliderWidth,
    required this.sliderHeight,
  });

  factory Captcha.fromMap(Map<String, dynamic> map) {
    return Captcha(
      captchaId: map['captchaId']?.toString() ?? '',
      background: map['background']?.toString() ?? '',
      slider: map['slider']?.toString() ?? '',
      sliderX: _toInt(map['sliderX']),
      sliderY: _toInt(map['sliderY']),
      sliderWidth: _toInt(map['sliderWidth'], fallback: 50),
      sliderHeight: _toInt(map['sliderHeight'], fallback: 50),
    );
  }

  Uint8List? get backgroundBytes => _decodeImage(background);

  Uint8List? get sliderBytes => _decodeImage(slider);

  bool get isValid =>
      captchaId.isNotEmpty &&
      backgroundBytes != null &&
      sliderBytes != null;

  static int _toInt(dynamic value, {int fallback = 0}) {
    if (value == null) return fallback;
    if (value is int) return value;
    if (value is num) return value.toInt();
    return int.tryParse(value.toString()) ?? fallback;
  }

  /// 兼容 data URL 与纯 base64
  static Uint8List? _decodeImage(String raw) {
    if (raw.isEmpty) return null;
    var data = raw;
    final comma = data.indexOf(',');
    if (data.startsWith('data:') && comma > 0) {
      data = data.substring(comma + 1);
    }
    try {
      return base64Decode(data);
    } catch (_) {
      return null;
    }
  }
}
