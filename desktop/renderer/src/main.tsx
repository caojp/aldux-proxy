import { useEffect } from 'react';
import ReactDOM from 'react-dom/client';
import { HashRouter as Router, Routes, Route, Navigate, useNavigate } from 'react-router-dom';
import './index.css';
import Login from './pages/Login';
import Dashboard from './pages/Dashboard';
import Settings from './pages/Settings';
import About from './pages/About';
import { useAppStore } from './store';
import { setOnTokenExpired, disconnectBeforeLogout } from './utils/api';
import { applyTheme, watchSystemTheme, type ThemeMode } from './utils/theme';

// 首帧之前先应用主题，避免亮/暗切换闪烁
try {
  const raw = localStorage.getItem('aldux-proxy-config');
  const stored = raw ? JSON.parse(raw)?.themeMode : 'system';
  const mode: ThemeMode = stored === 'light' || stored === 'dark' ? stored : 'system';
  applyTheme(mode);
} catch {
  applyTheme('system');
}

function AppInner() {
  const navigate = useNavigate();
  const isLoggedIn = useAppStore((state) => state.isLoggedIn);
  const initFromStorage = useAppStore((state) => state.initFromStorage);
  const closeToTray = useAppStore((state) => state.config.closeToTray);
  const themeMode = useAppStore((state) => state.config.themeMode);
  const logout = useAppStore((state) => state.logout);

  useEffect(() => {
    initFromStorage();
  }, []);

  // 主题：模式变化时立即应用
  useEffect(() => {
    applyTheme(themeMode);
  }, [themeMode]);

  // 跟随系统时，监听系统亮/暗切换
  useEffect(() => {
    if (themeMode !== 'system') return;
    return watchSystemTheme(() => applyTheme('system'));
  }, [themeMode]);

  // 同步 closeToTray 设置到主进程
  useEffect(() => {
    if (window.electronAPI?.setCloseToTray) {
      window.electronAPI.setCloseToTray(closeToTray);
    }
  }, [closeToTray]);

  // 注册 Token 过期回调：先断开代理，再清除登录态并跳转到登录页
  useEffect(() => {
    setOnTokenExpired(() => {
      console.warn('[Token] Token expired detected, redirecting to login');
      // 必须先断开，否则回到登录页后代理仍在后台跑、系统代理指向死端口
      disconnectBeforeLogout()
        .catch((e) => console.warn('[Token] disconnect before logout failed:', e))
        .finally(() => {
          logout();
          setTimeout(() => {
            navigate('/login', { replace: true });
          }, 50);
        });
    });
  }, [logout, navigate]);

  return (
    <Routes>
      <Route path="/login" element={!isLoggedIn ? <Login /> : <Navigate to="/dashboard" />} />
      <Route path="/dashboard" element={isLoggedIn ? <Dashboard /> : <Navigate to="/login" />} />
      <Route path="/settings" element={isLoggedIn ? <Settings /> : <Navigate to="/login" />} />
      <Route path="/about" element={isLoggedIn ? <About /> : <Navigate to="/login" />} />
      <Route path="*" element={<Navigate to={isLoggedIn ? '/dashboard' : '/login'} />} />
    </Routes>
  );
}

function App() {
  return (
    <Router>
      <AppInner />
    </Router>
  );
}

ReactDOM.createRoot(document.getElementById('root')!).render(<App />);
