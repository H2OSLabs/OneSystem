import React from 'react';
import { HashRouter, Routes, Route, Navigate } from 'react-router-dom';
import { ConfigProvider, Spin } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { useAuth } from './hooks/useAuth';
import ConsoleLayout from './layouts/ConsoleLayout';
import Login from './pages/Login';
import Dashboard from './pages/dashboard';
import Resources from './pages/resources';
import Namespaces from './pages/namespaces';
import Secrets from './pages/secrets';

const queryClient = new QueryClient({
  defaultOptions: { queries: { retry: 1, refetchOnWindowFocus: false } },
});

const AppRoutes: React.FC = () => {
  const { user, loading, login, logout, isLoggedIn } = useAuth();

  if (loading) return <Spin size="large" style={{ display: 'block', margin: '200px auto' }} />;
  if (!isLoggedIn || !user) return <Login onLogin={login} />;

  return (
    <Routes>
      <Route element={<ConsoleLayout user={user} onLogout={logout} />}>
        <Route index element={<Dashboard />} />
        <Route path="resources" element={<Resources />} />
        <Route path="namespaces" element={<Namespaces />} />
        <Route path="secrets" element={<Secrets />} />
      </Route>
      <Route path="*" element={<Navigate to="/console" replace />} />
    </Routes>
  );
};

const App: React.FC = () => (
  <ConfigProvider locale={zhCN}>
    <QueryClientProvider client={queryClient}>
      <HashRouter>
        <Routes>
          <Route path="/console/*" element={<AppRoutes />} />
          <Route path="*" element={<Navigate to="/console" replace />} />
        </Routes>
      </HashRouter>
    </QueryClientProvider>
  </ConfigProvider>
);

export default App;
