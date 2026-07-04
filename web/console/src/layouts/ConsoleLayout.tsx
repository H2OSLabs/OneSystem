import React, { useState } from 'react';
import { Outlet, useNavigate, useLocation } from 'react-router-dom';
import { Layout, Menu, Avatar, Dropdown, theme, Typography } from 'antd';
import {
  AppstoreOutlined,
  DatabaseOutlined,
  TeamOutlined,
  LockOutlined,
  UserOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  SettingOutlined,
} from '@ant-design/icons';
import type { UserInfo } from '../hooks/useAuth';

const { Header, Sider, Content } = Layout;

interface Props {
  user: UserInfo;
  onLogout: () => void;
}

const menuItems = [
  { key: '/console', icon: <AppstoreOutlined />, label: '概览' },
  { key: '/console/resources', icon: <DatabaseOutlined />, label: '我的资源' },
  { key: '/console/namespaces', icon: <TeamOutlined />, label: '命名空间' },
  { key: '/console/secrets', icon: <LockOutlined />, label: '密钥管理' },
];

const ConsoleLayout: React.FC<Props> = ({ user, onLogout }) => {
  const [collapsed, setCollapsed] = useState(false);
  const navigate = useNavigate();
  const location = useLocation();
  const { token: themeToken } = theme.useToken();

  const selectedKey = menuItems
    .filter(m => m.key !== '/console')
    .find(m => location.pathname.startsWith(m.key))?.key || '/console';

  return (
    <Layout style={{ minHeight: '100vh' }}>
      <Sider
        collapsible collapsed={collapsed} onCollapse={setCollapsed} trigger={null}
        style={{ background: themeToken.colorBgContainer }}
      >
        <div style={{ height: 48, margin: 16, display: 'flex', alignItems: 'center', justifyContent: 'center' }}>
          <Typography.Title level={4} style={{ margin: 0, whiteSpace: 'nowrap' }}>
            {collapsed ? 'OS' : 'OneSystem'}
          </Typography.Title>
        </div>
        <Menu mode="inline" selectedKeys={[selectedKey]} items={menuItems} onClick={({ key }) => navigate(key)} />
      </Sider>
      <Layout>
        <Header style={{
          padding: '0 24px', background: themeToken.colorBgContainer,
          display: 'flex', alignItems: 'center', justifyContent: 'space-between',
          borderBottom: `1px solid ${themeToken.colorBorderSecondary}`,
        }}>
          <div style={{ cursor: 'pointer' }} onClick={() => setCollapsed(!collapsed)}>
            {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
          </div>
          <Dropdown menu={{
            items: [
              { key: 'email', label: user.email, disabled: true },
              { type: 'divider' },
              ...(user.role === 'admin' || user.role === 'superadmin'
                ? [{ key: 'admin', icon: <SettingOutlined />, label: '管理后台', onClick: () => { window.location.href = '/admin'; } }]
                : []),
              { key: 'logout', icon: <LogoutOutlined />, label: '退出登录', onClick: onLogout },
            ],
          }}>
            <div style={{ cursor: 'pointer', display: 'flex', alignItems: 'center', gap: 8 }}>
              <Avatar size="small" icon={<UserOutlined />} />
              <span>{user.username}</span>
            </div>
          </Dropdown>
        </Header>
        <Content style={{ margin: 24 }}>
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
};

export default ConsoleLayout;
