import React, { useState } from 'react';
import { Card, Table, Tag, Input, Select, Space, DatePicker } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { admin, type AuditLog } from '../../services/api';
import dayjs from 'dayjs';

const { RangePicker } = DatePicker;

const ACTION_COLORS: Record<string, string> = {
  create: 'green',
  update: 'blue',
  delete: 'red',
  login: 'cyan',
  logout: 'default',
  bulk_delete: 'magenta',
  bulk_move: 'purple',
  member_add: 'lime',
  member_remove: 'orange',
};

const AuditLogs: React.FC = () => {
  const [page, setPage] = useState(1);
  const [filters, setFilters] = useState<Record<string, string>>({});

  const { data, isLoading } = useQuery({
    queryKey: ['audit-logs', page, filters],
    queryFn: () => admin.auditLogs(page, 20, filters),
  });

  const updateFilter = (key: string, value: string) => {
    setFilters(prev => {
      const next = { ...prev };
      if (value) next[key] = value; else delete next[key];
      return next;
    });
    setPage(1);
  };

  const columns = [
    {
      title: '时间', dataIndex: 'timestamp', key: 'ts', width: 180,
      render: (v: string) => dayjs(v).format('YYYY-MM-DD HH:mm:ss'),
    },
    {
      title: '操作', dataIndex: 'action', key: 'action', width: 120,
      render: (v: string) => <Tag color={ACTION_COLORS[v] || 'default'}>{v}</Tag>,
    },
    { title: 'Kind', dataIndex: 'kind', key: 'kind', width: 120 },
    { title: '资源名', dataIndex: 'name', key: 'name' },
    { title: '命名空间', dataIndex: 'namespace', key: 'ns', width: 140 },
    { title: '操作者', dataIndex: 'user_email', key: 'email' },
    { title: 'IP', dataIndex: 'ip', key: 'ip', width: 130 },
    {
      title: '详情', dataIndex: 'detail', key: 'detail', width: 200, ellipsis: true,
      render: (v: Record<string, unknown>) => v ? JSON.stringify(v) : '-',
    },
  ];

  return (
    <Card title="审计日志">
      <Space style={{ marginBottom: 16 }} wrap>
        <Select
          placeholder="操作类型"
          allowClear
          style={{ width: 140 }}
          onChange={(v) => updateFilter('action', v || '')}
          options={['create', 'update', 'delete', 'login', 'logout', 'bulk_delete', 'member_add', 'member_remove'].map(a => ({ value: a, label: a }))}
        />
        <Input
          placeholder="Kind"
          allowClear
          style={{ width: 120 }}
          onChange={e => updateFilter('kind', e.target.value)}
        />
        <Input
          placeholder="命名空间"
          allowClear
          style={{ width: 140 }}
          onChange={e => updateFilter('namespace', e.target.value)}
        />
        <RangePicker
          onChange={(dates) => {
            if (dates && dates[0] && dates[1]) {
              updateFilter('from', dates[0].toISOString());
              updateFilter('to', dates[1].toISOString());
            } else {
              setFilters(prev => { const n = { ...prev }; delete n.from; delete n.to; return n; });
            }
          }}
        />
      </Space>

      <Table<AuditLog>
        loading={isLoading}
        dataSource={data?.items || []}
        columns={columns}
        rowKey="id"
        pagination={{
          current: page,
          pageSize: 20,
          total: data?.total || 0,
          onChange: setPage,
          showTotal: (total) => `共 ${total} 条`,
        }}
        size="middle"
        scroll={{ x: 1200 }}
      />
    </Card>
  );
};

export default AuditLogs;
