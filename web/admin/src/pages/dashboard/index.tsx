import React from 'react';
import { Card, Col, Row, Statistic, Table, Tag, Progress, Spin, Badge, Tooltip } from 'antd';
import {
  DatabaseOutlined,
  TeamOutlined,
  UserOutlined,
  CloudServerOutlined,
  DesktopOutlined,
} from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { admin, agents } from '../../services/api';
import type { AuditLog, DriverStatus, Resource } from '../../services/api';

const Dashboard: React.FC = () => {
  const { data: stats, isLoading: statsLoading } = useQuery({
    queryKey: ['admin-stats'],
    queryFn: admin.stats,
    refetchInterval: 30000,
  });

  const { data: capacityData } = useQuery({
    queryKey: ['admin-capacity'],
    queryFn: admin.capacityStats,
    refetchInterval: 30000,
  });

  const { data: auditData } = useQuery({
    queryKey: ['admin-audit-recent'],
    queryFn: () => admin.auditLogs(1, 10),
    refetchInterval: 15000,
  });

  const { data: driverData } = useQuery({
    queryKey: ['admin-drivers'],
    queryFn: admin.drivers,
    refetchInterval: 60000,
  });

  const { data: agentData } = useQuery({
    queryKey: ['agent-nodes'],
    queryFn: agents.list,
    refetchInterval: 30000,
  });

  if (statsLoading) return <Spin size="large" style={{ display: 'block', margin: '100px auto' }} />;

  const kindEntries = stats ? Object.entries(stats.by_kind).sort((a, b) => b[1] - a[1]) : [];

  return (
    <div>
      {/* Stat cards */}
      <Row gutter={[16, 16]}>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title="资源总数" value={stats?.total_resources} prefix={<DatabaseOutlined />} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title="用户数" value={stats?.total_users} prefix={<UserOutlined />} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title="命名空间" value={stats?.total_namespaces} prefix={<TeamOutlined />} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title="活跃租约" value={stats?.active_allocations} prefix={<CloudServerOutlined />} />
          </Card>
        </Col>
      </Row>

      <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
        {/* Resource distribution */}
        <Col xs={24} lg={12}>
          <Card title="资源分布">
            <Table
              dataSource={kindEntries.map(([kind, count]) => ({ kind, count, key: kind }))}
              columns={[
                { title: 'Kind', dataIndex: 'kind', key: 'kind' },
                { title: '数量', dataIndex: 'count', key: 'count', sorter: (a, b) => a.count - b.count },
              ]}
              pagination={false}
              size="small"
            />
          </Card>
        </Col>

        {/* Capacity overview */}
        <Col xs={24} lg={12}>
          <Card title="容量概览 (Active Allocations)">
            {capacityData?.capacity?.length ? capacityData.capacity.map((cap) => (
              <div key={cap.namespace} style={{ marginBottom: 16 }}>
                <strong>{cap.namespace}</strong>
                <div style={{ display: 'flex', gap: 16, marginTop: 4 }}>
                  <div style={{ flex: 1 }}>
                    <span>CPU: {cap.cpu_used} cores</span>
                    <Progress percent={Math.min(cap.cpu_used * 2, 100)} size="small" />
                  </div>
                  <div style={{ flex: 1 }}>
                    <span>Memory: {cap.memory_used} GB</span>
                    <Progress percent={Math.min(cap.memory_used, 100)} size="small" />
                  </div>
                  <div style={{ flex: 1 }}>
                    <span>GPU: {cap.gpu_used}</span>
                    <Progress percent={Math.min(cap.gpu_used * 10, 100)} size="small" />
                  </div>
                </div>
              </div>
            )) : <div style={{ color: '#999' }}>暂无活跃 Allocation</div>}
          </Card>
        </Col>
      </Row>

      <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
        {/* Recent audit logs */}
        <Col xs={24} lg={16}>
          <Card title="最近操作">
            <Table<AuditLog>
              dataSource={auditData?.items || []}
              rowKey="id"
              columns={[
                { title: '时间', dataIndex: 'timestamp', key: 'ts', width: 180, render: (v: string) => new Date(v).toLocaleString() },
                { title: '操作', dataIndex: 'action', key: 'action', render: (v: string) => <Tag>{v}</Tag> },
                { title: '资源', key: 'resource', render: (_, r) => `${r.kind}/${r.name}` },
                { title: '用户', dataIndex: 'user_email', key: 'user' },
              ]}
              pagination={false}
              size="small"
            />
          </Card>
        </Col>

        {/* Driver status */}
        <Col xs={24} lg={8}>
          <Card title="驱动状态">
            {driverData?.drivers?.map((d: DriverStatus) => (
              <div key={d.kind} style={{ display: 'flex', justifyContent: 'space-between', marginBottom: 8 }}>
                <span>{d.kind}</span>
                <span>
                  <Tag color={d.status === 'available' ? 'green' : 'red'}>{d.status}</Tag>
                  <span style={{ marginLeft: 8 }}>{d.resource_count} 台</span>
                </span>
              </div>
            ))}
          </Card>
        </Col>
      </Row>

      {/* Agent Nodes */}
      <Row gutter={[16, 16]} style={{ marginTop: 16 }}>
        <Col xs={24}>
          <Card title={<><DesktopOutlined /> Agent 节点 ({agentData?.items?.length || 0})</>}>
            <Table<Resource>
              dataSource={agentData?.items || []}
              rowKey={(r) => String(r.metadata?.name || r.metadata?.id)}
              columns={[
                {
                  title: '节点', dataIndex: ['metadata', 'name'], key: 'name',
                  render: (name: string) => <strong>{name}</strong>,
                },
                {
                  title: 'IP', key: 'ip',
                  render: (_, r) => String(r.spec?.hostname || '-'),
                },
                {
                  title: '状态', key: 'status',
                  render: (_, r) => {
                    const phase = String(r.status?.phase || 'unknown');
                    return <Badge status={phase === 'running' ? 'success' : phase === 'unreachable' ? 'error' : 'default'} text={phase} />;
                  },
                },
                {
                  title: 'CPU', key: 'cpu',
                  render: (_, r) => {
                    const pct = Number(r.status?.cpu_percent || 0);
                    return <Tooltip title={String((r.status?.hardware as Record<string, unknown>)?.cpu || '')}><Progress percent={pct} size="small" style={{ width: 80 }} /></Tooltip>;
                  },
                },
                {
                  title: '内存', key: 'mem',
                  render: (_, r) => {
                    const total = Number(r.status?.memory_total_mb || 0);
                    const used = Number(r.status?.memory_used_mb || 0);
                    const pct = total > 0 ? Math.round((used / total) * 100) : 0;
                    return <Tooltip title={`${used}/${total} MB`}><Progress percent={pct} size="small" style={{ width: 80 }} /></Tooltip>;
                  },
                },
                {
                  title: '磁盘', key: 'disk',
                  render: (_, r) => {
                    const total = Number(r.status?.disk_total_gb || 0);
                    const used = Number(r.status?.disk_used_gb || 0);
                    const pct = total > 0 ? Math.round((used / total) * 100) : 0;
                    return <Tooltip title={`${used}/${total} GB`}><Progress percent={pct} size="small" style={{ width: 80 }} /></Tooltip>;
                  },
                },
                {
                  title: '负载', key: 'load',
                  render: (_, r) => {
                    const load = r.status?.load_avg as number[] | undefined;
                    return load ? `${load[0]?.toFixed(2)} / ${load[1]?.toFixed(2)} / ${load[2]?.toFixed(2)}` : '-';
                  },
                },
                {
                  title: '最近心跳', key: 'heartbeat',
                  render: (_, r) => {
                    const hb = String(r.status?.lastHeartbeat || '');
                    if (!hb) return '-';
                    const ago = Math.round((Date.now() - new Date(hb).getTime()) / 1000);
                    if (ago < 60) return `${ago}s ago`;
                    if (ago < 3600) return `${Math.round(ago / 60)}m ago`;
                    return `${Math.round(ago / 3600)}h ago`;
                  },
                },
                {
                  title: 'Agent', key: 'version',
                  render: (_, r) => <Tag>{String(r.status?.agent_version || '-')}</Tag>,
                },
              ]}
              pagination={false}
              size="small"
            />
          </Card>
        </Col>
      </Row>
    </div>
  );
};

export default Dashboard;
