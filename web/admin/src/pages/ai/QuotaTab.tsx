import React from 'react';
import { Card, Row, Col, Progress, Statistic, Tag, Table, Empty, Space } from 'antd';
import { DollarOutlined, AlertOutlined, CheckCircleOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { resources, type Resource, type ResourceList } from '../../services/api';

const phaseColor = (phase: string) => {
  switch (phase) {
    case 'Normal': return 'green';
    case 'Low': return 'orange';
    case 'Exhausted': return 'red';
    default: return 'default';
  }
};

const phaseIcon = (phase: string) => {
  switch (phase) {
    case 'Normal': return <CheckCircleOutlined style={{ color: '#52c41a' }} />;
    case 'Low': return <AlertOutlined style={{ color: '#faad14' }} />;
    case 'Exhausted': return <AlertOutlined style={{ color: '#ff4d4f' }} />;
    default: return null;
  }
};

const QuotaTab: React.FC = () => {
  // Fetch AIChannels for overview
  const { data: channelData, isLoading: channelsLoading } = useQuery<ResourceList>({
    queryKey: ['aichannels-quota'],
    queryFn: () => resources.list('AIChannel', 1, 100),
  });

  // Fetch AITokens for stats
  const { data: tokenData, isLoading: tokensLoading } = useQuery<ResourceList>({
    queryKey: ['aitokens-quota'],
    queryFn: () => resources.list('AIToken', 1, 100),
  });

  const channels = channelData?.items || [];
  const tokens = tokenData?.items || [];

  // Compute stats
  const totalChannels = channels.length;
  const activeTokens = tokens.filter(t => (t.status?.phase as string) === 'Active').length;
  const expiredTokens = tokens.filter(t => ['Expired', 'Refunded'].includes(t.status?.phase as string)).length;
  const totalBalance = channels.reduce((sum, ch) => {
    const b = (ch.status?.balance as number) ?? (ch.spec?.balance as number) ?? 0;
    return sum + b;
  }, 0);
  const lowBalanceChannels = channels.filter(ch => {
    const b = (ch.status?.balance as number) ?? (ch.spec?.balance as number) ?? 0;
    return b < 50 && b > 0;
  });
  const exhaustedChannels = channels.filter(ch => {
    const b = (ch.status?.balance as number) ?? (ch.spec?.balance as number) ?? 0;
    return b <= 0;
  });

  // Channel balance table
  const balanceColumns = [
    {
      title: '通道',
      dataIndex: ['metadata', 'name'],
      key: 'name',
      width: 180,
    },
    {
      title: '类型',
      key: 'type',
      width: 100,
      render: (_: unknown, r: Resource) => {
        const t = r.spec?.type as number;
        return <Tag>{t === 1 ? 'OpenAI' : t === 14 ? 'Anthropic' : t === 40 ? 'DeepSeek' : `Type ${t}`}</Tag>;
      },
    },
    {
      title: '余额 (USD)',
      key: 'balance',
      width: 120,
      render: (_: unknown, r: Resource) => {
        const balance = (r.status?.balance as number) ?? (r.spec?.balance as number) ?? 0;
        return <Statistic value={balance} precision={2} prefix="$" valueStyle={{ fontSize: 14 }} />;
      },
      sorter: (a: Resource, b: Resource) => {
        const ba = (a.status?.balance as number) ?? (a.spec?.balance as number) ?? 0;
        const bb = (b.status?.balance as number) ?? (b.spec?.balance as number) ?? 0;
        return ba - bb;
      },
    },
    {
      title: '容量',
      key: 'capacity',
      width: 200,
      render: (_: unknown, r: Resource) => {
        const balance = (r.status?.balance as number) ?? (r.spec?.balance as number) ?? 0;
        const initial = (r.spec?.balance as number) || balance || 100;
        const pct = initial > 0 ? Math.min(100, Math.round((balance / initial) * 100)) : 0;
        return <Progress percent={pct} size="small" status={pct <= 10 ? 'exception' : pct <= 30 ? 'normal' : 'success'} />;
      },
    },
    {
      title: '状态',
      key: 'phase',
      width: 100,
      render: (_: unknown, r: Resource) => {
        const balance = (r.status?.balance as number) ?? (r.spec?.balance as number) ?? 0;
        const phase = balance <= 0 ? 'Exhausted' : balance < 50 ? 'Low' : 'Normal';
        return (
          <>
            {phaseIcon(phase)}{' '}
            <Tag color={phaseColor(phase)}>{phase}</Tag>
          </>
        );
      },
    },
    {
      title: 'Token 数',
      key: 'tokens',
      width: 90,
      render: (_: unknown, r: Resource) => {
        const chName = r.metadata?.name as string;
        const count = tokens.filter(t => (t.spec?.channelRef as string) === chName).length;
        return count;
      },
    },
  ];

  return (
    <>
      {/* Summary Cards */}
      <Row gutter={[16, 16]} style={{ marginBottom: 24 }}>
        <Col xs={24} sm={12} md={6}>
          <Card size="small">
            <Statistic title="通道总数" value={totalChannels} loading={channelsLoading} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card size="small">
            <Statistic
              title="总余额"
              value={totalBalance}
              precision={2}
              prefix={<DollarOutlined />}
              loading={channelsLoading}
              valueStyle={{ color: totalBalance < 100 ? '#cf1322' : '#3f8600' }}
            />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card size="small">
            <Statistic title="活跃 Token" value={activeTokens} loading={tokensLoading} valueStyle={{ color: '#3f8600' }} />
          </Card>
        </Col>
        <Col xs={24} sm={12} md={6}>
          <Card size="small">
            <Statistic title="已过期/已回收" value={expiredTokens} loading={tokensLoading} valueStyle={{ color: '#faad14' }} />
          </Card>
        </Col>
      </Row>

      {/* Alerts */}
      {(lowBalanceChannels.length > 0 || exhaustedChannels.length > 0) && (
        <Card size="small" style={{ marginBottom: 16, borderColor: '#faad14' }}>
          <Space direction="vertical" size={4}>
            {exhaustedChannels.map(ch => (
              <div key={ch.metadata?.name as string}>
                <AlertOutlined style={{ color: '#ff4d4f' }} />{' '}
                <strong>{ch.metadata?.name as string}</strong> 余额已耗尽
              </div>
            ))}
            {lowBalanceChannels.map(ch => (
              <div key={ch.metadata?.name as string}>
                <AlertOutlined style={{ color: '#faad14' }} />{' '}
                <strong>{ch.metadata?.name as string}</strong> 余额不足 $50
                (当前 ${((ch.status?.balance as number) ?? (ch.spec?.balance as number) ?? 0).toFixed(2)})
              </div>
            ))}
          </Space>
        </Card>
      )}

      {/* Channel Balance Table */}
      <Card title="通道余额详情" size="small">
        {channels.length > 0 ? (
          <Table<Resource>
            loading={channelsLoading}
            dataSource={channels}
            columns={balanceColumns}
            rowKey={(r) => (r.metadata?.id as string) || (r.metadata?.name as string)}
            pagination={false}
            size="small"
            scroll={{ x: 800 }}
          />
        ) : (
          <Empty description="暂无通道数据" />
        )}
      </Card>
    </>
  );
};

export default QuotaTab;
