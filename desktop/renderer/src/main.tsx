import { useEffect } from 'react';
import ReactDOM from 'react-dom/client';
import { HashRouter as Router, Routes, Route, Navigate } from 'react-router-dom';
import './index.css';
import Login from './pages/Login';
import Dashboard from './pages/Dashboard';
import Settings from './pages/Settings';
import About from './pages/About';
import { useAppStore } from './store';

function App() {
  const isLoggedIn = useAppStore((state) => state.isLoggedIn);
  const initFromStorage = useAppStore((state) => state.initFromStorage);
  const closeToTray = useAppStore((state) => state.config.closeToTray);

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

  return (
    <Router>
      <Routes>
        <Route path="/login" element={!isLoggedIn ? <Login /> : <Navigate to="/dashboard" />} />
        <Route path="/dashboard" element={isLoggedIn ? <Dashboard /> : <Navigate to="/login" />} />
        <Route path="/settings" element={isLoggedIn ? <Settings /> : <Navigate to="/login" />} />
        <Route path="/about" element={isLoggedIn ? <About /> : <Navigate to="/login" />} />
        <Route path="*" element={<Navigate to={isLoggedIn ? "/dashboard" : "/login"} />} />
      </Routes>
    </Router>
  );
}

ReactDOM.createRoot(document.getElementById('root')!).render(
  <App />
);
