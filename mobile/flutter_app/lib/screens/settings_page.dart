import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../models/network_check.dart';
import '../services/vpn_service.dart';
import '../theme/app_theme.dart';
import '../utils/format.dart';
import '../utils/vpn_display.dart';
import '../widgets/app_dialogs.dart';
import '../widgets/network_check_dialog.dart';
import 'about_page.dart';
import 'feedback_page.dart';

/// 设置页：账户、主题、偏好、安全、更新与关于。
class SettingsPage extends StatefulWidget {
  const SettingsPage({super.key});

  @override
  State<SettingsPage> createState() => _SettingsPageState();
}

class _SettingsPageState extends State<SettingsPage> {
  final _serverCtrl = TextEditingController();
  bool _checkingUpdate = false;
  String? _updateMessage;

  @override
  void initState() {
    super.initState();
    _loadServer();
  }

  @override
  void dispose() {
    _serverCtrl.dispose();
    super.dispose();
  }

  Future<void> _loadServer() async {
    final prefs = await SharedPreferences.getInstance();
    if (!mounted) return;
    setState(() {
      _serverCtrl.text = prefs.getString('manager_addr') ?? '';
    });
  }

  Future<void> _saveServer() async {
    final value = _serverCtrl.text.trim();
    if (value.isEmpty) {
      await showErrorDialog(context, '服务器地址不能为空', title: '无法保存');
      return;
    }
    final prefs = await SharedPreferences.getInstance();
    await prefs.setString('manager_addr', value);
    _toast('服务器地址已保存，下次登录生效');
  }

  void _toast(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg)),
    );
  }

  Future<void> _changePassword(VpnService vpn) async {
    final oldCtrl = TextEditingController();
    final newCtrl = TextEditingController();
    final confirmCtrl = TextEditingController();
    var obscure = true;
    var submitting = false;
    String? error;

    await showDialog<void>(
      context: context,
      barrierDismissible: false,
      builder: (ctx) => StatefulBuilder(
        builder: (ctx, setDialogState) {
          Future<void> submit() async {
            final oldPwd = oldCtrl.text;
            final newPwd = newCtrl.text;
            final confirm = confirmCtrl.text;
            if (oldPwd.isEmpty || newPwd.isEmpty) {
              setDialogState(() => error = '请填写原密码与新密码');
              return;
            }
            if (newPwd.length < 6) {
              setDialogState(() => error = '新密码至少 6 位');
              return;
            }
            if (newPwd != confirm) {
              setDialogState(() => error = '两次输入的新密码不一致');
              return;
            }
            setDialogState(() {
              submitting = true;
              error = null;
            });
            try {
              await vpn.changePassword(oldPwd, newPwd);
              if (!ctx.mounted) return;
              Navigator.pop(ctx);
              _toast('密码修改成功');
            } catch (e) {
              if (!ctx.mounted) return;
              setDialogState(() {
                submitting = false;
                error = null;
              });
              await showErrorDialog(ctx, e, title: '修改密码失败');
            }
          }

          return AlertDialog(
            title: const Text('修改密码'),
            content: Column(
              mainAxisSize: MainAxisSize.min,
              children: [
                TextField(
                  controller: oldCtrl,
                  obscureText: obscure,
                  decoration: const InputDecoration(
                    labelText: '原密码',
                    prefixIcon: Icon(Icons.lock_outline, size: 19),
                  ),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: newCtrl,
                  obscureText: obscure,
                  decoration: const InputDecoration(
                    labelText: '新密码（至少 6 位）',
                    prefixIcon: Icon(Icons.lock_reset, size: 19),
                  ),
                ),
                const SizedBox(height: 12),
                TextField(
                  controller: confirmCtrl,
                  obscureText: obscure,
                  decoration: const InputDecoration(
                    labelText: '确认新密码',
                    prefixIcon: Icon(Icons.lock_reset, size: 19),
                  ),
                ),
                const SizedBox(height: 8),
                Row(
                  children: [
                    Checkbox(
                      value: obscure,
                      onChanged: (v) =>
                          setDialogState(() => obscure = v ?? true),
                      visualDensity: VisualDensity.compact,
                    ),
                    const Text('隐藏密码', style: TextStyle(fontSize: 12)),
                  ],
                ),
                if (error != null)
                  Align(
                    alignment: Alignment.centerLeft,
                    child: Text(
                      error!,
                      style: TextStyle(
                        fontSize: 12,
                        color: Theme.of(ctx).colorScheme.error,
                      ),
                    ),
                  ),
              ],
            ),
            actions: [
              TextButton(
                onPressed: submitting ? null : () => Navigator.pop(ctx),
                child: const Text('取消'),
              ),
              FilledButton(
                onPressed: submitting ? null : submit,
                child: submitting
                    ? const SizedBox(
                        width: 16,
                        height: 16,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Text('确认修改'),
              ),
            ],
          );
        },
      ),
    );

    oldCtrl.dispose();
    newCtrl.dispose();
    confirmCtrl.dispose();
  }

  Future<void> _checkUpdate(VpnService vpn) async {
    setState(() {
      _checkingUpdate = true;
      _updateMessage = null;
    });
    try {
      final info = await vpn.checkAppUpdate();
      if (!mounted) return;
      setState(() {
        _updateMessage = info.hasUpdate
            ? '发现新版本 v${info.latest}'
            : '已是最新版本 v${info.current}';
      });
      if (info.hasUpdate) {
        await _showUpdateDialog(info);
      } else {
        _toast('当前已是最新版本');
      }
    } catch (e) {
      if (!mounted) return;
      setState(() => _updateMessage = '检查失败');
      await showErrorDialog(context, e, title: '检查更新失败');
    } finally {
      if (mounted) setState(() => _checkingUpdate = false);
    }
  }

  Future<void> _showUpdateDialog(AppUpdateInfo info) {
    return showDialog<void>(
      context: context,
      barrierDismissible: false,
      builder: (ctx) => AlertDialog(
        title: const Text('发现新版本'),
        content: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('当前版本：v${info.current}'),
            const SizedBox(height: 4),
            Text('最新版本：v${info.latest}',
                style: const TextStyle(fontWeight: FontWeight.w600)),
            if (info.notes.isNotEmpty) ...[
              const SizedBox(height: 10),
              Text(info.notes, style: const TextStyle(fontSize: 12)),
            ],
            if (info.downloadUrl.isNotEmpty) ...[
              const SizedBox(height: 10),
              SelectableText(
                info.downloadUrl,
                style: const TextStyle(fontSize: 11, fontFamily: 'monospace'),
              ),
            ],
          ],
        ),
        actions: [
          FilledButton(
            onPressed: () => Navigator.pop(ctx),
            child: const Text('知道了'),
          ),
        ],
      ),
    );
  }

  Future<void> _logout(VpnService vpn) async {
    final ok = await showDialog<bool>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: const Text('退出登录'),
        content: const Text('退出后将断开当前连接，确定继续吗？'),
        actions: [
          TextButton(
            onPressed: () => Navigator.pop(ctx, false),
            child: const Text('取消'),
          ),
          FilledButton(
            onPressed: () => Navigator.pop(ctx, true),
            child: const Text('退出'),
          ),
        ],
      ),
    );
    if (ok != true) return;

    try {
      await vpn.disconnect();
    } catch (_) {
      // 断开失败也继续清理本地登录态
    }
    final prefs = await SharedPreferences.getInstance();
    await prefs.remove('token');
    vpn.reset();
    if (!mounted) return;
    Navigator.of(context).pushNamedAndRemoveUntil('/login', (route) => false);
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    final settings = context.watch<AppSettings>();
    final vpn = context.watch<VpnService>();
    final user = vpn.user;

    return ListView(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 28),
      children: [
        // 账户卡片
        Card(
          child: Padding(
            padding: const EdgeInsets.all(16),
            child: Row(
              children: [
                CircleAvatar(
                  radius: 26,
                  backgroundColor: scheme.primary.withValues(alpha: 0.14),
                  child: Text(
                    (user?.username.isNotEmpty ?? false)
                        ? user!.username.substring(0, 1).toUpperCase()
                        : 'U',
                    style: TextStyle(
                      fontSize: 20,
                      fontWeight: FontWeight.w700,
                      color: scheme.primary,
                    ),
                  ),
                ),
                const SizedBox(width: 14),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        user?.username ?? '未登录',
                        style: const TextStyle(
                            fontSize: 16, fontWeight: FontWeight.w600),
                      ),
                      if (user?.email.isNotEmpty ?? false)
                        Text(
                          user!.email,
                          style: TextStyle(
                            fontSize: 11.5,
                            color:
                                scheme.onSurface.withValues(alpha: 0.5),
                          ),
                        ),
                      const SizedBox(height: 4),
                      Row(
                        children: [
                          Icon(Icons.circle,
                              size: 7, color: vpnStatusColor(vpn.status)),
                          const SizedBox(width: 5),
                          Text(
                            vpnStatusLabel(vpn.status),
                            style: TextStyle(
                              fontSize: 11,
                              color: scheme.onSurface.withValues(alpha: 0.55),
                            ),
                          ),
                          if (user != null) ...[
                            const SizedBox(width: 10),
                            Text(
                              '到期 ${formatExpiry(user.expiresAt)}',
                              style: TextStyle(
                                fontSize: 11,
                                color:
                                    scheme.onSurface.withValues(alpha: 0.55),
                              ),
                            ),
                          ],
                        ],
                      ),
                    ],
                  ),
                ),
                TextButton(
                  onPressed: () async {
                    try {
                      await vpn.refreshProfile();
                      _toast('账户信息已刷新');
                    } catch (e) {
                      if (!context.mounted) return;
                      await showErrorDialog(context, e, title: '刷新失败');
                    }
                  },
                  style: TextButton.styleFrom(
                    minimumSize: const Size(0, 34),
                  ),
                  child: const Text('刷新', style: TextStyle(fontSize: 12)),
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),

        _sectionTitle('外观', scheme),
        Card(
          child: Padding(
            padding: const EdgeInsets.all(14),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                  '主题模式',
                  style: TextStyle(
                    fontSize: 13,
                    color: scheme.onSurface.withValues(alpha: 0.7),
                  ),
                ),
                const SizedBox(height: 10),
                SegmentedButton<AppThemeMode>(
                  segments: [
                    for (final mode in AppThemeMode.values)
                      ButtonSegment<AppThemeMode>(
                        value: mode,
                        icon: Icon(mode.icon, size: 16),
                        label: Text(mode.label, style: const TextStyle(fontSize: 11)),
                      ),
                  ],
                  selected: {settings.themeMode},
                  showSelectedIcon: false,
                  onSelectionChanged: (value) {
                    if (value.isNotEmpty) settings.setThemeMode(value.first);
                  },
                ),
              ],
            ),
          ),
        ),
        const SizedBox(height: 16),

        _sectionTitle('登录偏好', scheme),
        Card(
          child: Column(
            children: [
              SwitchListTile(
                value: settings.rememberPassword,
                onChanged: (v) => settings.setRememberPassword(v),
                secondary: Icon(Icons.key_outlined, size: 20,
                    color: scheme.onSurface.withValues(alpha: 0.55)),
                title: const Text('记住密码', style: TextStyle(fontSize: 13.5)),
                subtitle: Text(
                  '使用系统安全存储保存登录密码',
                  style: TextStyle(
                    fontSize: 11,
                    color: scheme.onSurface.withValues(alpha: 0.45),
                  ),
                ),
              ),
              const Divider(height: 1),
              Padding(
                padding: const EdgeInsets.all(14),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.stretch,
                  children: [
                    TextField(
                      controller: _serverCtrl,
                      style: const TextStyle(fontSize: 13),
                      decoration: const InputDecoration(
                        labelText: '服务器地址',
                        hintText: 'https://your-server:8443',
                        prefixIcon: Icon(Icons.dns_outlined, size: 19),
                      ),
                    ),
                    const SizedBox(height: 8),
                    Row(
                      children: [
                        Expanded(
                          child: Text(
                            '修改后下次登录生效',
                            style: TextStyle(
                              fontSize: 10.5,
                              color:
                                  scheme.onSurface.withValues(alpha: 0.4),
                            ),
                          ),
                        ),
                        TextButton(
                          onPressed: _saveServer,
                          style: TextButton.styleFrom(
                            minimumSize: const Size(0, 34),
                          ),
                          child: const Text('保存', style: TextStyle(fontSize: 12)),
                        ),
                      ],
                    ),
                  ],
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),

        _sectionTitle('安全与诊断', scheme),
        Card(
          child: Column(
            children: [
              ListTile(
                leading: Icon(Icons.password, size: 20, color: scheme.primary),
                title: const Text('修改密码', style: TextStyle(fontSize: 13.5)),
                subtitle: const Text('定期更换密码可提升账户安全',
                    style: TextStyle(fontSize: 11)),
                trailing: const Icon(Icons.chevron_right, size: 20),
                onTap: () => _changePassword(vpn),
              ),
              const Divider(height: 1),
              ListTile(
                leading: Icon(Icons.wifi_tethering, size: 20,
                    color: scheme.primary),
                title: const Text('网络环境检查', style: TextStyle(fontSize: 13.5)),
                subtitle: const Text('检测 VPN/TUN 残留并逐项修复',
                    style: TextStyle(fontSize: 11)),
                trailing: const Icon(Icons.chevron_right, size: 20),
                onTap: () => NetworkCheckDialog.show(context),
              ),
              const Divider(height: 1),
              ListTile(
                leading: Icon(Icons.feedback_outlined, size: 20,
                    color: scheme.primary),
                title: const Text('意见反馈', style: TextStyle(fontSize: 13.5)),
                subtitle: const Text('提交问题或建议，支持图片/视频/文件',
                    style: TextStyle(fontSize: 11)),
                trailing: const Icon(Icons.chevron_right, size: 20),
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute(builder: (_) => const FeedbackPage()),
                ),
              ),
            ],
          ),
        ),
        const SizedBox(height: 16),

        _sectionTitle('关于', scheme),
        Card(
          child: Column(
            children: [
              ListTile(
                leading: Icon(Icons.info_outline, size: 20,
                    color: scheme.primary),
                title: const Text('功能特性', style: TextStyle(fontSize: 13.5)),
                subtitle: Text('v${vpn.appVersion}',
                    style: const TextStyle(fontSize: 11)),
                trailing: const Icon(Icons.chevron_right, size: 20),
                onTap: () => Navigator.of(context).push(
                  MaterialPageRoute(builder: (_) => const AboutPage()),
                ),
              ),
              const Divider(height: 1),
              ListTile(
                leading: Icon(Icons.system_update_alt, size: 20,
                    color: scheme.primary),
                title: const Text('检测更新', style: TextStyle(fontSize: 13.5)),
                subtitle: Text(
                  _updateMessage ??
                      (_checkingUpdate ? '正在检查...' : '检查服务端最新版本'),
                  style: const TextStyle(fontSize: 11),
                ),
                trailing: _checkingUpdate
                    ? const SizedBox(
                        width: 18,
                        height: 18,
                        child: CircularProgressIndicator(strokeWidth: 2),
                      )
                    : const Icon(Icons.refresh, size: 19),
                onTap: _checkingUpdate ? null : () => _checkUpdate(vpn),
              ),
            ],
          ),
        ),
        const SizedBox(height: 20),

        OutlinedButton.icon(
          onPressed: () => _logout(vpn),
          icon: Icon(Icons.logout, size: 18, color: scheme.error),
          label: Text('退出登录', style: TextStyle(color: scheme.error)),
          style: OutlinedButton.styleFrom(
            side: BorderSide(color: scheme.error.withValues(alpha: 0.4)),
          ),
        ),
        const SizedBox(height: 14),
        Center(
          child: Text(
            'Aldux Proxy v${vpn.appVersion}',
            style: TextStyle(
              fontSize: 10.5,
              color: scheme.onSurface.withValues(alpha: 0.35),
            ),
          ),
        ),
      ],
    );
  }

  Widget _sectionTitle(String text, ColorScheme scheme) {
    return Padding(
      padding: const EdgeInsets.only(left: 4, bottom: 8),
      child: Text(
        text,
        style: TextStyle(
          fontSize: 12,
          fontWeight: FontWeight.w600,
          color: scheme.onSurface.withValues(alpha: 0.5),
        ),
      ),
    );
  }
}
