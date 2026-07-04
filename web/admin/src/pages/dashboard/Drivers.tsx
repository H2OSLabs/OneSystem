import React from 'react';
import { Card, Table, Tag, Row, Col, Statistic, Descriptions } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { admin, type DriverStatus } from '../../services/api';

const Drivers: React.FC = () => {
  const { data: driverData, isLoading } = useQuery({
    queryKey: ['admin-drivers'],
    queryFn: admin.drivers,
    refetchInterval: 30000,
  });

  const { data: ebStats } = useQuery({
    queryKey: ['admin-eventbus'],
    queryFn: admin.eventbusStats,
    refetchInterval: 30000,
  });

  const columns = [
    { title: 'Kind', dataIndex: 'kind', key: 'kind' },
    { title: '资源数量', dataIndex: 'resource_count', key: 'count' },
    {
      title: '状态', dataIndex: 'status', key: 'status',
      render: (v: string) => <Tag color={v === 'available' ? 'green' : 'red'}>{v}</Tag>,
    },
  ];

  return (
    <div>
      <Row gutter={[16, 16]}>
        <Col xs={24} lg={16}>
          <Card title="驱动状态">
            <Table<DriverStatus>
              loading={isLoading}
              dataSource={driverData?.drivers || []}
              columns={columns}
              rowKey="kind"
              pagination={false}
              size="middle"
            />
          </Card>
        </Col>
        <Col xs={24} lg={8}>
          <Card title="EventBus 状态">
            {ebStats ? (
              <Descriptions column={1} size="small">
                {Object.entries(ebStats).map(([k, v]) => (
                  <Descriptions.Item key={k} label={k}>{String(v)}</Descriptions.Item>
                ))}
              </Descriptions>
            ) : <Statistic title="状态" value="加载中..." />}
          </Card>
        </Col>
      </Row>
    </div>
  );
};

export default Drivers;
