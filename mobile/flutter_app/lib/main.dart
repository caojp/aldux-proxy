import 'package:flutter/material.dart';
import 'package:provider/provider.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'screens/home_screen.dart';
import 'screens/login_screen.dart';
import 'services/vpn_service.dart';

/// 应用入口
///
/// 启动流程：
/// 1. 初始化 SharedPreferences，检查本地是否保存有 token 和服务器地址
/// 2. 若 token 存在，则尝试用 token 恢复会话（登录成功跳首页，失败跳登录页）
/// 3. 若 token 不存在，直接跳转登录页
Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  runApp(const AlduxProxyApp());
}

class AlduxProxyApp extends StatelessWidget {
  const AlduxProxyApp({super.key});

  @override
  Widget build(BuildContext context) {
    // 使用 Provider 在全局共享 VpnService
    return ChangeNotifierProvider<VpnService>(
      create: (_) => VpnService(),
      child: MaterialApp(
        title: 'AlduxProxy',
        debugShowCheckedModeBanner: false,
        theme: _buildDarkTheme(),
        initialRoute: '/',
        onGenerateRoute: (settings) {
          switch (settings.name) {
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
      ),
    );
  }

  /// 深色主题：ColorScheme.dark，主色 indigo
  ThemeData _buildDarkTheme() {
    final scheme = ColorScheme.fromSeed(
      seedColor: Colors.indigo,
      brightness: Brightness.dark,
    );
    return ThemeData(
      useMaterial3: true,
      colorScheme: scheme,
      scaffoldBackgroundColor: const Color(0xFF1A1A2E),
      appBarTheme: const AppBarTheme(
        backgroundColor: Color(0xFF1A1A2E),
        elevation: 0,
        centerTitle: true,
        titleTextStyle: TextStyle(
          color: Colors.white,
          fontSize: 18,
          fontWeight: FontWeight.w600,
        ),
        iconTheme: IconThemeData(color: Colors.white),
      ),
      cardTheme: CardThemeData(
        color: const Color(0xFF22223B),
        elevation: 0,
        shape: RoundedRectangleBorder(
          borderRadius: BorderRadius.circular(16),
        ),
      ),
      bottomNavigationBarTheme: const BottomNavigationBarThemeData(
        backgroundColor: Color(0xFF22223B),
        selectedItemColor: Colors.indigoAccent,
        unselectedItemColor: Colors.white54,
        type: BottomNavigationBarType.fixed,
      ),
      inputDecorationTheme: InputDecorationTheme(
        hintStyle: const TextStyle(color: Colors.white38),
        filled: true,
        fillColor: const Color(0xFF1A1A2E),
        border: OutlineInputBorder(
          borderRadius: BorderRadius.circular(12),
          borderSide: BorderSide.none,
        ),
      ),
    );
  }
}

/// 启动闸门
///
/// 在此读取 token 并决定首屏路由。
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
    final managerAddr =
        prefs.getString('manager_addr') ?? 'http://your-server:8080';

    final vpn = context.read<VpnService>();

    if (token == null || token.isEmpty) {
      if (!mounted) return;
      Navigator.of(context).pushReplacementNamed('/login');
      return;
    }

    // 尝试使用 token 恢复会话
    try {
      await vpn.loginWithToken(managerAddr, token);
      if (!mounted) return;
      Navigator.of(context).pushReplacementNamed('/home');
    } catch (e) {
      // token 失效，清除并跳转登录页
      await prefs.remove('token');
      if (!mounted) return;
      Navigator.of(context).pushReplacementNamed('/login');
    }
  }

  @override
  Widget build(BuildContext context) {
    return const Scaffold(
      backgroundColor: Color(0xFF1A1A2E),
      body: Center(
        child: Column(
          mainAxisSize: MainAxisSize.min,
          children: [
            Icon(Icons.shield_outlined, size: 72, color: Colors.indigoAccent),
            SizedBox(height: 16),
            CircularProgressIndicator(color: Colors.indigoAccent),
            SizedBox(height: 12),
            Text(
              '正在初始化...',
              style: TextStyle(color: Colors.white54),
            ),
          ],
        ),
      ),
    );
  }
}
