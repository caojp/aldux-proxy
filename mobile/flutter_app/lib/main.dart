import 'package:material_ui/material_ui.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'screens/home_screen.dart';
import 'screens/login_screen.dart';
import 'services/log_store.dart';
import 'services/vpn_service.dart';
import 'theme/app_theme.dart';

/// 应用入口
Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();

  final settings = AppSettings();
  await settings.load();

  runApp(AlduxProxyApp(settings: settings, logStore: LogStore()));
}

class AlduxProxyApp extends StatelessWidget {
  const AlduxProxyApp({
    super.key,
    required this.settings,
    required this.logStore,
  });

  final AppSettings settings;
  final LogStore logStore;

  @override
  Widget build(BuildContext context) {
    return MultiProvider(
      providers: [
        ChangeNotifierProvider<AppSettings>.value(value: settings),
        ChangeNotifierProvider<LogStore>.value(value: logStore),
        ChangeNotifierProvider<VpnService>(
          create: (_) => VpnService(logStore),
        ),
      ],
      child: Consumer<AppSettings>(
        builder: (_, appSettings, __) {
          return MaterialApp(
            title: 'AlduxProxy',
            debugShowCheckedModeBanner: false,
            theme: AppTheme.light,
            darkTheme: AppTheme.dark,
            themeMode: appSettings.themeMode.themeMode,
            initialRoute: '/',
            onGenerateRoute: (routeSettings) {
              switch (routeSettings.name) {
                case '/':
                  return MaterialPageRoute(
                    builder: (_) => const _SplashGate(),
                  );
                case '/login':
                  return MaterialPageRoute(
                    builder: (_) => const LoginScreen(),
                  );
                case '/home':
                  return MaterialPageRoute(
                    builder: (_) => const HomeScreen(),
                  );
                default:
                  return MaterialPageRoute(
                    builder: (_) => const _SplashGate(),
                  );
              }
            },
          );
        },
      ),
    );
  }
}

/// 启动闸门：读取本地 token，尝试恢复会话。
class _SplashGate extends StatefulWidget {
  const _SplashGate();

  @override
  State<_SplashGate> createState() => _SplashGateState();
}

class _SplashGateState extends State<_SplashGate> {
  @override
  void initState() {
    super.initState();
    WidgetsBinding.instance.addPostFrameCallback((_) => _bootstrap());
  }

  Future<void> _bootstrap() async {
    final prefs = await SharedPreferences.getInstance();
    final token = prefs.getString('token');
    final managerAddr = prefs.getString('manager_addr') ?? '';

    final vpn = context.read<VpnService>();
    await vpn.getAppVersion();

    if (token == null || token.isEmpty || managerAddr.isEmpty) {
      if (!mounted) return;
      Navigator.of(context).pushReplacementNamed('/login');
      return;
    }

    try {
      await vpn.loginWithToken(managerAddr, token);
      if (!mounted) return;
      Navigator.of(context).pushReplacementNamed('/home');
    } catch (e) {
      await prefs.remove('token');
      if (!mounted) return;
      Navigator.of(context).pushReplacementNamed('/login');
    }
  }

  @override
  Widget build(BuildContext context) {
    final scheme = Theme.of(context).colorScheme;
    return Scaffold(
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Container(
              width: 84,
              height: 84,
              decoration: BoxDecoration(
                color: scheme.primary.withValues(alpha: 0.12),
                borderRadius: BorderRadius.circular(24),
              ),
              child: Icon(Icons.shield_outlined, size: 44, color: scheme.primary),
            ),
            const SizedBox(height: 20),
            Text(
              'Aldux Proxy',
              style: TextStyle(
                fontSize: 20,
                fontWeight: FontWeight.w600,
                color: scheme.onSurface,
              ),
            ),
            const SizedBox(height: 16),
            SizedBox(
              width: 24,
              height: 24,
              child: CircularProgressIndicator(
                strokeWidth: 2.4,
                color: scheme.primary,
              ),
            ),
            const SizedBox(height: 12),
            Text(
              '正在初始化...',
              style: TextStyle(
                color: scheme.onSurface.withValues(alpha: 0.5),
              ),
            ),
          ],
        ),
      ),
    );
  }
}
