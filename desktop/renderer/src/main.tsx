import { useEffect } from 'react';
import ReactDOM from 'react-dom/client';
import { HashRouter as Router, Routes, Route, Navigate, useNavigate } from 'react-router-dom';
import './index.css';
import Login from './pages/Login';
import Dashboard from './pages/Dashboard';
import Settings from './pages/Settings';
import About from './pages/About';
import { useAppStore } from './store';
import { setOnTokenExpired } from './utils/api';

function AppInner() {
  const navigate = useNavigate();
  const isLoggedIn = useAppStore((state) => state.isLoggedIn);
  const initFromStorage = useAppStore((state) => state.initFromStorage);
  const closeToTray = useAppStore((state) => state.config.closeToTray);
  const logout = useAppStore((state) => state.logout);

  useEffect(() => {
    console.log('App useEffect - isLoggedIn:', isLoggedIn);
  }, [isLoggedIn]);

  useEffect(() => {
    initFromStorage();
  }, []);

  // 同步 closeToTray 设置到主进程
  useEffect(() => {
    if (window.electronAPI?.setCloseToTray) {
      window.electronAPI.setCloseToTray(closeToTray);
    }
  }, [closeToTray]);

  // 注册 Token 过期回调：清除登录态并跳转到登录页
  useEffect(() => {
    setOnTokenExpired(() => {
      console.warn('[Token] Token expired detected, redirecting to login');
      logout();
      // 使用 setTimeout 确保 logout 完成 state 更新后再跳转
      setTimeout(() => {
        navigate('/login', { replace: true });
      }, 50);
    });
  }, [logout, navigate]);

  return (
    <Routes>
      <Route path="/login" element={!isLoggedIn ? <Login /> : <Navigate to="/dashboard" />} />
      <Route path="/dashboard" element={isLoggedIn ? <Dashboard /> : <Navigate to="/login" />} />
      <Route path="/settings" element={isLoggedIn ? <Settings /> : <Navigate to="/login" />} />
      <Route path="/about" element={isLoggedIn ? <About /> : <Navigate to="/login" />} />
      <Route path="*" element={<Navigate to={isLoggedIn ? "/dashboard" : "/login"} />} />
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

ReactDOM.createRoot(document.getElementById('root')!).render(
  <App />
);
