import { BrowserRouter as Router, Routes, Route, Navigate } from 'react-router-dom';
import { useEffect } from 'react';
import { useAuthStore } from './stores/useAuthStore';
import { useTheme } from './hooks/useTheme';
import { Login } from './pages/Login';
import { Dashboard } from './pages/Dashboard';
import { Users } from './pages/Users';
import { Nodes } from './pages/Nodes';
import { AuditLogs } from './pages/AuditLogs';
import { ErrorLogs } from './pages/ErrorLogs';
import { RateLimit } from './pages/RateLimit';
import { Security } from './pages/Security';
import { Sessions } from './pages/Sessions';
import { TOTPSettings } from './pages/TOTPSettings';
import { Profile } from './pages/Profile';
import { Notifications } from './pages/Notifications';
import { Feedback } from './pages/Feedback';
import { ProtectedRoute } from './components/ProtectedRoute';
import { ToastContainer } from './components/Toast';

function App() {
  const { initAuth } = useAuthStore();
  // 主题由 useTheme 管理在 <html> 上（localStorage 持久化 + 系统偏好），无需包一层固定 class
  useTheme();

  useEffect(() => {
    initAuth();
    // 监听登出事件
    const handleLogout = () => {
      window.location.href = '/login';
    };
    window.addEventListener('auth:logout', handleLogout);
    return () => window.removeEventListener('auth:logout', handleLogout);
  }, [initAuth]);

  return (
    <Router>
        <ToastContainer />
        <Routes>
          <Route path="/" element={<Navigate to="/dashboard" replace />} />
          <Route path="/login" element={<Login />} />
        
        {/* Protected Routes */}
        <Route
          path="/dashboard"
          element={
            <ProtectedRoute>
              <Dashboard />
            </ProtectedRoute>
          }
        />
        <Route
          path="/users"
          element={
            <ProtectedRoute>
              <Users />
            </ProtectedRoute>
          }
        />
        <Route
          path="/nodes"
          element={
            <ProtectedRoute>
              <Nodes />
            </ProtectedRoute>
          }
        />
        <Route
          path="/logs/audit"
          element={
            <ProtectedRoute>
              <AuditLogs />
            </ProtectedRoute>
          }
        />
        <Route
          path="/logs/errors"
          element={
            <ProtectedRoute>
              <ErrorLogs />
            </ProtectedRoute>
          }
        />
        <Route
          path="/settings/rate-limit"
          element={
            <ProtectedRoute>
              <RateLimit />
            </ProtectedRoute>
          }
        />
        <Route
          path="/settings/security"
          element={
            <ProtectedRoute>
              <Security />
            </ProtectedRoute>
          }
        />
        <Route
          path="/sessions"
          element={
            <ProtectedRoute>
              <Sessions />
            </ProtectedRoute>
          }
        />
        <Route
          path="/totp"
          element={
            <ProtectedRoute>
              <TOTPSettings />
            </ProtectedRoute>
          }
        />
        <Route
          path="/profile"
          element={
            <ProtectedRoute>
              <Profile />
            </ProtectedRoute>
          }
        />
        <Route
          path="/notifications"
          element={
            <ProtectedRoute>
              <Notifications />
            </ProtectedRoute>
          }
        />
        <Route
          path="/feedback"
          element={
            <ProtectedRoute>
              <Feedback />
            </ProtectedRoute>
          }
        />

        {/* Catch all */}
        <Route path="*" element={<Navigate to="/dashboard" replace />} />
        </Routes>
    </Router>
  );
}

export default App;
