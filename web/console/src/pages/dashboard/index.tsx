import React from 'react';
import { Card, Col, Row, Statistic, Table, Tag, Empty } from 'antd';
import { DatabaseOutlined, TeamOutlined, LockOutlined, CloudServerOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { resources, namespaces, type Resource } from '../../services/api';

const INFRA_KINDS = ['VM', 'Machine', 'ECS', 'Container', 'IncusInstance'];

const Dashboard: React.FC = () => {
  // Count user's resources across key kinds
  const kindQueries = INFRA_KINDS.map(kind => ({
    kind,
    ...useQuery({ queryKey: ['my-resources', kind], queryFn: () => resources.list(kind, 1, 1), retry: false }),
  }));

  const { data: secretData } = useQuery({ queryKey: ['my-secrets'], queryFn: () => resources.list('Secret', 1, 1), retry: false });
  const { data: allocData } = useQuery({ queryKey: ['my-allocations'], queryFn: () => resources.list('Allocation', 1, 1), retry: false });
  const { data: nsList } = useQuery({ queryKey: ['my-namespaces'], queryFn: namespaces.list, retry: false });

  // Recent resources (VMs)
  const { data: recentVMs } = useQuery({ queryKey: ['my-recent-vms'], queryFn: () => resources.list('VM', 1, 5), retry: false });

  const totalInfra = kindQueries.reduce((sum, q) => sum + (q.data?.total || 0), 0);

  return (
    <div>
      <Row gutter={[16, 16]}>
        <Col xs={24} sm={12} lg={6}>
          <Card><Statistic title="基础设施资源" value={totalInfra} prefix={<CloudServerOutlined />} /></Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card><Statistic title="命名空间" value={nsList?.length || 0} prefix={<TeamOutlined />} /></Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card><Statistic title="密钥" value={secretData?.total || 0} prefix={<LockOutlined />} /></Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card><Statistic title="活跃租约" value={allocData?.total || 0} prefix={<DatabaseOutlined />} /></Card>
        </Col>
      </Row>

      <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
        <Col xs={24} lg={12}>
          <Card title="我的资源分布">
            <Table
              dataSource={kindQueries.filter(q => (q.data?.total || 0) > 0).map(q => ({ kind: q.kind, count: q.data?.total || 0, key: q.kind }))}
              columns={[
                { title: 'Kind', dataIndex: 'kind' },
                { title: '数量', dataIndex: 'count', sorter: (a, b) => a.count - b.count },
              ]}
              pagination={false} size="small"
              locale={{ emptyText: <Empty description="暂无资源" /> }}
            />
          </Card>
        </Col>
        <Col xs={24} lg={12}>
          <Card title="最近 VM">
            <Table<Resource>
              dataSource={recentVMs?.items || []}
              rowKey={(r) => (r.metadata?.id as string) || (r.metadata?.name as string)}
              columns={[
                { title: '名称', key: 'name', render: (_, r) => r.metadata?.name as string },
                { title: '命名空间', key: 'ns', render: (_, r) => (r.metadata?.namespace as string) || 'default' },
                { title: '状态', key: 'status', render: (_, r) => {
                  const phase = r.status?.phase as string;
                  return phase ? <Tag color={phase === 'active' ? 'green' : 'default'}>{phase}</Tag> : '-';
                }},
              ]}
              pagination={false} size="small"
              locale={{ emptyText: <Empty description="暂无 VM" /> }}
            />
          </Card>
        </Col>
      </Row>
    </div>
  );
};

export default Dashboard;
