import React from 'react';
import { HashRouter, Routes, Route, Navigate } from 'react-router-dom';
import { ConfigProvider, Spin, Result, Button } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useAuth } from './hooks/useAuth';
import AdminLayout from './layouts/AdminLayout';
import Login from './pages/Login';
import Dashboard from './pages/dashboard';
import Resources from './pages/resources';
import Namespaces from './pages/namespaces';
import Users from './pages/users';
import AuditLogs from './pages/audit';
import Drivers from './pages/dashboard/Drivers';
import AIResources from './pages/ai';

const queryClient = new QueryClient({
  defaultOptions: {
    queries: { retry: 1, refetchOnWindowFocus: false },
  },
});

const AppRoutes: React.FC = () => {
  const { user, loading, login, logout, isLoggedIn } = useAuth();

  if (loading) {
    return <Spin size="large" style={{ display: 'block', margin: '200px auto' }} />;
  }

  if (!isLoggedIn || !user) {
    return <Login onLogin={login} />;
  }

  // Only admin and superadmin can access the admin dashboard
  if (user.role !== 'admin' && user.role !== 'superadmin') {
    return (
      <Result
        status="403"
        title="无权访问"
        subTitle="你没有管理后台的访问权限，请联系管理员。"
        extra={<Button type="primary" onClick={logout}>退出登录</Button>}
      />
    );
  }

  return (
    <Routes>
      <Route element={<AdminLayout user={user} onLogout={logout} />}>
        <Route index element={<Dashboard />} />
        <Route path="resources" element={<Resources />} />
        <Route path="ai" element={<AIResources />} />
        <Route path="namespaces" element={<Namespaces />} />
        <Route path="users" element={<Users />} />
        <Route path="audit" element={<AuditLogs />} />
        <Route path="drivers" element={<Drivers />} />
      </Route>
      <Route path="*" element={<Navigate to="/admin" replace />} />
    </Routes>
  );
};

const App: React.FC = () => (
  <ConfigProvider locale={zhCN}>
    <QueryClientProvider client={queryClient}>
      <HashRouter>
        <Routes>
          <Route path="/admin/*" element={<AppRoutes />} />
          <Route path="*" element={<Navigate to="/admin" replace />} />
        </Routes>
      </HashRouter>
    </QueryClientProvider>
  </ConfigProvider>
);

export default App;
