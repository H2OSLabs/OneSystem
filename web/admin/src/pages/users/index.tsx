import React, { useState } from 'react';
import { Card, Table, Tag, Select, message } from 'antd';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { resources, type Resource, type ResourceList } from '../../services/api';

const Users: React.FC = () => {
  const [page, setPage] = useState(1);
  const queryClient = useQueryClient();

  const { data, isLoading } = useQuery<ResourceList>({
    queryKey: ['users', page],
    queryFn: () => resources.list('User', page, 20),
  });

  const updateRoleMutation = useMutation({
    mutationFn: ({ name, resource }: { name: string; resource: unknown }) => resources.update('User', name, resource),
    onSuccess: () => { message.success('角色已更新'); queryClient.invalidateQueries({ queryKey: ['users'] }); },
    onError: (err: Error) => message.error(err.message),
  });

  const handleRoleChange = (record: Resource, newRole: string) => {
    const updated = {
      ...record,
      spec: { ...record.spec, role: newRole },
    };
    updateRoleMutation.mutate({ name: record.metadata?.name as string, resource: updated });
  };

  const columns = [
    { title: '用户名', key: 'name', render: (_: unknown, r: Resource) => r.metadata?.name as string },
    { title: '邮箱', key: 'email', render: (_: unknown, r: Resource) => r.spec?.email as string || '-' },
    { title: '手机', key: 'phone', render: (_: unknown, r: Resource) => r.spec?.phone as string || '-' },
    {
      title: '角色',
      key: 'role',
      render: (_: unknown, r: Resource) => {
        const role = r.spec?.role as string || 'user';
        return (
          <Select
            value={role}
            onChange={(v) => handleRoleChange(r, v)}
            size="small"
            style={{ width: 120 }}
            options={[
              { value: 'user', label: 'User' },
              { value: 'admin', label: 'Admin' },
              { value: 'superadmin', label: 'SuperAdmin' },
            ]}
          />
        );
      },
    },
    {
      title: '状态',
      key: 'status',
      render: (_: unknown, r: Resource) => {
        const status = r.spec?.status as string || 'active';
        return <Tag color={status === 'active' ? 'green' : 'red'}>{status}</Tag>;
      },
    },
    {
      title: '创建时间', key: 'created',
      render: (_: unknown, r: Resource) => {
        const t = r.metadata?.created_at as string;
        return t ? new Date(t).toLocaleDateString() : '-';
      },
    },
  ];

  return (
    <Card title="用户管理">
      <Table<Resource>
        loading={isLoading}
        dataSource={data?.items || []}
        columns={columns}
        rowKey={(r) => (r.metadata?.id as string) || (r.metadata?.name as string)}
        pagination={{
          current: page,
          pageSize: 20,
          total: data?.total || 0,
          onChange: setPage,
          showTotal: (total) => `共 ${total} 用户`,
        }}
        size="middle"
      />
    </Card>
  );
};

export default Users;
