import React from 'react';
import { Card, Tabs } from 'antd';
import { ApiOutlined, KeyOutlined, DashboardOutlined } from '@ant-design/icons';
import ChannelTab from './ChannelTab';
import TokenTab from './TokenTab';
import QuotaTab from './QuotaTab';

const AIResources: React.FC = () => {
  return (
    <Card>
      <Tabs
        defaultActiveKey="tokens"
        items={[
          {
            key: 'tokens',
            label: <span><KeyOutlined /> Token 分配</span>,
            children: <TokenTab />,
          },
          {
            key: 'channels',
            label: <span><ApiOutlined /> 通道管理</span>,
            children: <ChannelTab />,
          },
          {
            key: 'quota',
            label: <span><DashboardOutlined /> 容量概览</span>,
            children: <QuotaTab />,
          },
        ]}
      />
    </Card>
  );
};

export default AIResources;
