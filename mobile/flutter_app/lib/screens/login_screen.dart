import 'dart:math' as math;
import 'dart:typed_data';

import 'package:material_ui/material_ui.dart';
import 'package:flutter_secure_storage/flutter_secure_storage.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/captcha.dart';
import '../services/vpn_service.dart';
import '../theme/app_theme.dart';
import '../widgets/app_dialogs.dart';
import '../widgets/network_check_dialog.dart';

/// 登录页面
///
/// 深/浅色主题自适应，支持滑块验证、记住密码、网络环境检查。
class LoginScreen extends StatefulWidget {
  const LoginScreen({super.key});

  @override
  State<LoginScreen> createState() => _LoginScreenState();
}

class _LoginScreenState extends State<LoginScreen> {
  static const String _defaultServer = 'https://www.aldus.cn:8443';

  final _formKey = GlobalKey<FormState>();
  final _serverCtrl = TextEditingController(text: _defaultServer);
  final _usernameCtrl = TextEditingController();
  final _passwordCtrl = TextEditingController();
  final _storage = const FlutterSecureStorage();

  bool _obscurePassword = true;
  bool _loading = false;
  bool _remember = true;
  bool _loaded = false;
  String? _error;

  // 滑块验证状态
  String? _captchaToken;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _loadSaved());
  }

  @override
  void dispose() {
    _serverCtrl.dispose();
    _usernameCtrl.dispose();
    _passwordCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadSaved() async {
    final prefs = await SharedPreferences.getInstance();
    final settings = context.read<AppSettings>();
    final server = prefs.getString('manager_addr');
    final username = prefs.getString('saved_username') ?? '';
    final remember = settings.rememberPassword;

    String password = '';
    if (remember) {
      password = await _storage.read(key: 'saved_password') ?? '';
    }

    if (!mounted) return;
    setState(() {
      if (server != null && server.isNotEmpty) _serverCtrl.text = server;
      _usernameCtrl.text = username;
      _passwordCtrl.text = password;
      _remember = remember;
      _loaded = true;
    });
  }

  Future<void> _toggleRemember(bool value) async {
    setState(() => _remember = value);
    await context.read<AppSettings>().setRememberPassword(value);
    if (!value) {
      await _storage.delete(key: 'saved_password');
    }
  }

  Future<void> _handleLogin() async {
    FocusScope.of(context).unfocus();
    if (!_formKey.currentState!.validate()) return;

    final vpn = context.read<VpnService>();
    final managerAddr = _serverCtrl.text.trim();
    final username = _usernameCtrl.text.trim();
    final password = _passwordCtrl.text;

    if (_captchaToken == null) {
      final token = await _openCaptcha(managerAddr);
      if (token == null) return;
      _captchaToken = token;
    }

    setState(() {
      _loading = true;
      _error = null;
    });

    try {
      await vpn.loginWithCaptcha(managerAddr, username, password, _captchaToken!);

      final prefs = await SharedPreferences.getInstance();
      await prefs.setString('manager_addr', managerAddr);
      await prefs.setString('token', vpn.token ?? '');
      if (_remember) {
        await prefs.setString('saved_username', username);
        await _storage.write(key: 'saved_password', value: password);
      } else {
        await prefs.remove('saved_username');
        await _storage.delete(key: 'saved_password');
      }

      if (!mounted) return;
      Navigator.of(context).pushReplacementNamed('/home');
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _error = null;
        _captchaToken = null;
      });
      await showErrorDialog(context, e, title: '登录失败');
    } finally {
      if (mounted) setState(() => _loading = false);
    }
  }

  Future<String?> _openCaptcha(String managerAddr) async {
    if (managerAddr.isEmpty) {
      await showErrorDialog(context, '请先填写服务器地址', title: '无法登录');
      return null;
    }
    final token = await showDialog<String>(
      context: context,
      barrierDismissible: false,
      builder: (_) => _CaptchaDialog(managerAddr: managerAddr),
    );
    if (token != null && mounted) {
      setState(() {
        _captchaToken = token;
        _error = null;
      });
    }
    return token;
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final settings = context.watch<AppSettings>();

    return Scaffold(
      body: Container(
        decoration: BoxDecoration(
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [
              scheme.primary.withValues(alpha: 0.16),
              Theme.of(context).scaffoldBackgroundColor,
              Theme.of(context).scaffoldBackgroundColor,
            ],
            stops: const [0, 0.42, 1],
          ),
        ),
        child: SafeArea(
          child: Stack(
            children: [
              Positioned(
                top: 4,
                right: 8,
                child: IconButton(
                  tooltip: '主题：${settings.themeMode.label}',
                  onPressed: () => settings.cycleTheme(),
                  icon: Icon(settings.themeMode.icon, size: 22),
                ),
              ),
              Center(
                child: SingleChildScrollView(
                  padding: const EdgeInsets.fromLTRB(20, 48, 20, 24),
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 440),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      children: [
                        _buildBrand(scheme),
                        const SizedBox(height: 22),
                        _buildCard(scheme),
                        const SizedBox(height: 18),
                        _buildFooter(scheme),
                      ],
                    ),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildBrand(ColorScheme scheme) {
    return Column(
      children: [
        Container(
          width: 76,
          height: 76,
          decoration: BoxDecoration(
            color: scheme.primary,
            borderRadius: BorderRadius.circular(22),
            boxShadow: [
              BoxShadow(
                color: scheme.primary.withValues(alpha: 0.35),
                blurRadius: 24,
                offset: const Offset(0, 8),
              ),
            ],
          ),
          child: Icon(Icons.shield_rounded, size: 40, color: scheme.onPrimary),
        ),
        const SizedBox(height: 16),
        Text(
          'Aldux Proxy',
          style: TextStyle(
            fontSize: 24,
            fontWeight: FontWeight.w700,
            color: scheme.onSurface,
            letterSpacing: 0.2,
          ),
        ),
        const SizedBox(height: 6),
        Text(
          '安全、快速、稳定的代理服务',
          style: TextStyle(
            fontSize: 13,
            color: scheme.onSurface.withValues(alpha: 0.55),
          ),
        ),
      ],
    );
  }

  Widget _buildCard(ColorScheme scheme) {
    return Card(
      child: Padding(
        padding: const EdgeInsets.fromLTRB(20, 22, 20, 20),
        child: Form(
          key: _formKey,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [
              Text(
                '欢迎回来',
                style: TextStyle(
                  fontSize: 20,
                  fontWeight: FontWeight.w700,
                  color: scheme.onSurface,
                ),
              ),
              const SizedBox(height: 4),
              Text(
                '请登录以继续使用代理服务',
                style: TextStyle(
                  fontSize: 13,
                  color: scheme.onSurface.withValues(alpha: 0.55),
                ),
              ),
              const SizedBox(height: 20),

              _label('服务器地址', scheme),
              TextFormField(
                controller: _serverCtrl,
                keyboardType: TextInputType.url,
                autocorrect: false,
                decoration: const InputDecoration(
                  hintText: 'https://your-server:8443',
                  prefixIcon: Icon(Icons.dns_outlined, size: 20),
                ),
                validator: (v) {
                  final s = v?.trim() ?? '';
                  if (s.isEmpty) return '请输入服务器地址';
                  if (!s.startsWith('http://') && !s.startsWith('https://')) {
                    return '地址需以 http:// 或 https:// 开头';
                  }
                  return null;
                },
              ),
              const SizedBox(height: 14),

              _label('用户名', scheme),
              TextFormField(
                controller: _usernameCtrl,
                textInputAction: TextInputAction.next,
                autocorrect: false,
                decoration: const InputDecoration(
                  hintText: '请输入用户名',
                  prefixIcon: Icon(Icons.person_outline, size: 20),
                ),
                validator: (v) =>
                    (v == null || v.trim().isEmpty) ? '请输入用户名' : null,
              ),
              const SizedBox(height: 14),

              _label('密码', scheme),
              TextFormField(
                controller: _passwordCtrl,
                obscureText: _obscurePassword,
                decoration: InputDecoration(
                  hintText: '请输入密码',
                  prefixIcon: const Icon(Icons.lock_outline, size: 20),
                  suffixIcon: IconButton(
                    onPressed: () => setState(
                      () => _obscurePassword = !_obscurePassword,
                    ),
                    icon: Icon(
                      _obscurePassword
                          ? Icons.visibility_off_outlined
                          : Icons.visibility_outlined,
                      size: 20,
                    ),
                  ),
                ),
                validator: (v) =>
                    (v == null || v.isEmpty) ? '请输入密码' : null,
              ),
              const SizedBox(height: 10),

              // 记住密码
              Row(
                children: [
                  Checkbox(
                    value: _remember,
                    onChanged: (v) => _toggleRemember(v ?? false),
                    visualDensity: VisualDensity.compact,
                    materialTapTargetSize:
                        MaterialTapTargetSize.shrinkWrap,
                  ),
                  Expanded(
                    child: GestureDetector(
                      onTap: () => _toggleRemember(!_remember),
                      child: Text(
                        '记住用户名和密码',
                        style: TextStyle(
                          fontSize: 13,
                          color: scheme.onSurface.withValues(alpha: 0.7),
                        ),
                      ),
                    ),
                  ),
                  Text(
                    '密码使用系统安全存储保存',
                    style: TextStyle(
                      fontSize: 10,
                      color: scheme.onSurface.withValues(alpha: 0.35),
                    ),
                  ),
                ],
              ),
              const SizedBox(height: 6),

              // 滑块验证状态
              _buildCaptchaRow(scheme),
              const SizedBox(height: 14),

              if (_error != null)
                Container(
                  padding: const EdgeInsets.all(10),
                  decoration: BoxDecoration(
                    color: scheme.error.withValues(alpha: 0.10),
                    borderRadius: BorderRadius.circular(10),
                    border: Border.all(
                        color: scheme.error.withValues(alpha: 0.3)),
                  ),
                  child: Row(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Icon(Icons.error_outline,
                          size: 16, color: scheme.error),
                      const SizedBox(width: 8),
                      Expanded(
                        child: Text(
                          _error!,
                          style: TextStyle(fontSize: 12, color: scheme.error),
                        ),
                      ),
                    ],
                  ),
                ),
              if (_error != null) const SizedBox(height: 12),

              FilledButton.icon(
                onPressed: _loading || !_loaded ? null : _handleLogin,
                icon: _loading
                    ? const SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.login, size: 18),
                label: Text(_loading ? '登录中...' : '登 录'),
              ),
              const SizedBox(height: 6),
              TextButton.icon(
                onPressed: () => NetworkCheckDialog.show(context),
                icon: const Icon(Icons.wifi_tethering, size: 18),
                label: const Text('网络环境检查'),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _buildCaptchaRow(ColorScheme scheme) {
    final verified = _captchaToken != null;
    final color = verified ? const Color(0xFF10B981) : const Color(0xFFF59E0B);
    return Container(
      padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 10),
      decoration: BoxDecoration(
        color: color.withValues(alpha: 0.08),
        borderRadius: BorderRadius.circular(12),
        border: Border.all(color: color.withValues(alpha: 0.25)),
      ),
      child: Row(
        children: [
          Icon(verified ? Icons.verified_user_outlined : Icons.security,
              size: 20, color: color),
          const SizedBox(width: 10),
          Expanded(
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  verified ? '安全验证已通过' : '需要完成安全验证',
                  style: TextStyle(
                    fontSize: 13,
                    fontWeight: FontWeight.w600,
                    color: scheme.onSurface,
                  ),
                ),
                Text(
                  verified ? '可以点击登录了' : '点击右侧按钮拖动滑块完成验证',
                  style: TextStyle(
                    fontSize: 11,
                    color: scheme.onSurface.withValues(alpha: 0.5),
                  ),
                ),
              ],
            ),
          ),
          TextButton(
            onPressed: () async {
              setState(() => _captchaToken = null);
              await _openCaptcha(_serverCtrl.text.trim());
            },
            style: TextButton.styleFrom(
              minimumSize: const Size(0, 34),
              padding: const EdgeInsets.symmetric(horizontal: 10),
              foregroundColor: color,
            ),
            child: Text(verified ? '重新验证' : '开始验证',
                style: const TextStyle(fontSize: 12)),
          ),
        ],
      ),
    );
  }

  Widget _buildFooter(ColorScheme scheme) {
    return Consumer<VpnService>(
      builder: (_, vpn, __) {
        return Text(
          'Aldux Proxy v${vpn.appVersion} · 安全隧道客户端',
          style: TextStyle(
            fontSize: 11,
            color: scheme.onSurface.withValues(alpha: 0.4),
          ),
        );
      },
    );
  }

  Widget _label(String text, ColorScheme scheme) {
    return Padding(
      padding: const EdgeInsets.only(left: 2, bottom: 6),
      child: Text(
        text,
        style: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w500,
          color: scheme.onSurface.withValues(alpha: 0.65),
        ),
      ),
    );
  }
}

/// 滑块验证码浮窗
class _CaptchaDialog extends StatefulWidget {
  const _CaptchaDialog({required this.managerAddr});

  final String managerAddr;

  @override
  State<_CaptchaDialog> createState() => _CaptchaDialogState();
}

class _CaptchaDialogState extends State<_CaptchaDialog> {
  static const double _bgWidth = 320;
  static const double _bgHeight = 160;
  static const double _thumbSize = 42;

  Captcha? _captcha;
  bool _loading = true;
  bool _verifying = false;
  String? _error;

  double _drag = 0;
  double _boxWidth = 300;

  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _load());
  }

  Future<void> _load() async {
    setState(() {
      _loading = true;
      _error = null;
      _drag = 0;
    });
    try {
      final captcha =
          await context.read<VpnService>().getCaptcha(widget.managerAddr);
      if (!mounted) return;
      setState(() {
        _captcha = captcha;
        _loading = false;
      });
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _loading = false;
        _error = '验证码加载失败：${friendlyError(e)}';
      });
    }
  }

  double get _scale => _boxWidth / _bgWidth;

  double get _maxDrag => _boxWidth - _thumbSize;

  Future<void> _verify() async {
    final captcha = _captcha;
    if (captcha == null || _verifying) return;
    if (_drag < _maxDrag * 0.2) {
      setState(() => _drag = 0);
      return;
    }
    // 拼图在背景图上的实际左边界（背景图逻辑宽 320）
    final actualX = ((_drag / _scale) - 5).round().clamp(0, 320);

    setState(() => _verifying = true);
    try {
      final token = await context
          .read<VpnService>()
          .verifyCaptcha(widget.managerAddr, captcha.captchaId, actualX);
      if (!mounted) return;
      Navigator.of(context).pop(token);
    } catch (e) {
      if (!mounted) return;
      setState(() {
        _verifying = false;
        _drag = 0;
        _error = friendlyError(e, fallback: '验证失败，请重试');
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Dialog(
      insetPadding: const EdgeInsets.symmetric(horizontal: 20, vertical: 24),
      child: ConstrainedBox(
        constraints: const BoxConstraints(maxWidth: 400),
        child: Padding(
          padding: const EdgeInsets.fromLTRB(18, 16, 18, 18),
          child: Column(
            mainAxisSize: MainAxisSize.min,
            children: [
              Row(
                children: [
                  Container(
                    width: 38,
                    height: 38,
                    decoration: BoxDecoration(
                      color: scheme.primary.withValues(alpha: 0.12),
                      borderRadius: BorderRadius.circular(11),
                    ),
                    child: Icon(Icons.security, size: 19, color: scheme.primary),
                  ),
                  const SizedBox(width: 10),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        const Text('安全验证',
                            style: TextStyle(
                                fontSize: 15, fontWeight: FontWeight.w600)),
                        Text('拖动滑块，使拼图对齐缺口',
                            style: TextStyle(
                              fontSize: 11,
                              color: scheme.onSurface.withValues(alpha: 0.5),
                            )),
                      ],
                    ),
                  ),
                  IconButton(
                    tooltip: '刷新',
                    onPressed: _loading ? null : _load,
                    icon: const Icon(Icons.refresh, size: 20),
                  ),
                  IconButton(
                    tooltip: '关闭',
                    onPressed: () => Navigator.of(context).pop(),
                    icon: const Icon(Icons.close, size: 20),
                  ),
                ],
              ),
              const SizedBox(height: 14),
              LayoutBuilder(
                builder: (context, constraints) {
                  _boxWidth = math.min(_bgWidth, constraints.maxWidth);
                  final boxHeight = _bgHeight * _scale;
                  final captcha = _captcha;

                  return Column(
                    children: [
                      Container(
                        width: _boxWidth,
                        height: boxHeight,
                        decoration: BoxDecoration(
                          color: scheme.onSurface.withValues(alpha: 0.05),
                          borderRadius: BorderRadius.circular(12),
                        ),
                        clipBehavior: Clip.antiAlias,
                        child: Stack(
                          children: [
                            if (_loading)
                              const Center(
                                child: SizedBox(
                                  width: 22,
                                  height: 22,
                                  child:
                                      CircularProgressIndicator(strokeWidth: 2.4),
                                ),
                              )
                            else if (captcha?.backgroundBytes != null)
                              Image.memory(
                                captcha!.backgroundBytes as Uint8List,
                                width: _boxWidth,
                                height: boxHeight,
                                fit: BoxFit.fill,
                                gaplessPlayback: true,
                              ),
                            if (!_loading &&
                                captcha?.sliderBytes != null &&
                                captcha != null)
                              Positioned(
                                left: _drag - 5 * _scale,
                                top: captcha.sliderY * _scale,
                                width: captcha.sliderWidth * _scale,
                                height: captcha.sliderHeight * _scale,
                                child: Image.memory(
                                  captcha.sliderBytes as Uint8List,
                                  fit: BoxFit.fill,
                                  gaplessPlayback: true,
                                ),
                              ),
                            if (!_loading &&
                                _captcha == null &&
                                _error != null)
                              Positioned.fill(
                                child: Padding(
                                  padding: const EdgeInsets.all(16),
                                  child: Center(
                                    child: Text(
                                      _error!,
                                      textAlign: TextAlign.center,
                                      style: TextStyle(
                                          fontSize: 12,
                                          color: scheme.error),
                                    ),
                                  ),
                                ),
                              ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 14),
                      // 滑轨
                      Container(
                        width: _boxWidth,
                        height: _thumbSize,
                        decoration: BoxDecoration(
                          color: scheme.onSurface.withValues(alpha: 0.06),
                          borderRadius: BorderRadius.circular(12),
                        ),
                        child: Stack(
                          children: [
                            Positioned(
                              left: 0,
                              top: 0,
                              bottom: 0,
                              width: _drag + _thumbSize / 2,
                              child: Container(
                                decoration: BoxDecoration(
                                  color: scheme.primary.withValues(alpha: 0.18),
                                  borderRadius: BorderRadius.circular(12),
                                ),
                              ),
                            ),
                            Center(
                              child: Text(
                                _verifying
                                    ? '验证中...'
                                    : _drag > 0
                                        ? '松开完成验证'
                                        : '按住滑块向右拖动',
                                style: TextStyle(
                                  fontSize: 11,
                                  color:
                                      scheme.onSurface.withValues(alpha: 0.45),
                                ),
                              ),
                            ),
                            Positioned(
                              left: _drag,
                              top: 0,
                              child: GestureDetector(
                                onHorizontalDragStart: (_) {},
                                onHorizontalDragUpdate: (details) {
                                  if (_verifying || _loading) return;
                                  setState(() {
                                    _drag = (_drag + details.delta.dx)
                                        .clamp(0.0, _maxDrag);
                                  });
                                },
                                onHorizontalDragEnd: (_) => _verify(),
                                child: Container(
                                  width: _thumbSize,
                                  height: _thumbSize,
                                  decoration: BoxDecoration(
                                    color: scheme.primary,
                                    borderRadius: BorderRadius.circular(12),
                                  ),
                                  child: Icon(Icons.chevron_right,
                                      color: scheme.onPrimary, size: 22),
                                ),
                              ),
                            ),
                          ],
                        ),
                      ),
                      const SizedBox(height: 10),
                      SizedBox(
                        height: 18,
                        child: Text(
                          _error != null && _captcha != null ? _error! : '',
                          style: TextStyle(fontSize: 11, color: scheme.error),
                        ),
                      ),
                    ],
                  );
                },
              ),
            ],
          ),
        ),
      ),
    );
  }
}
