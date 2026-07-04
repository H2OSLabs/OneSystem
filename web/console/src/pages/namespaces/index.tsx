import React from 'react';
import { Card, Table, Tag } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { namespaces, type Namespace, type NamespaceMember } from '../../services/api';

const Namespaces: React.FC = () => {
  const { data: nsList, isLoading } = useQuery({ queryKey: ['my-namespaces'], queryFn: namespaces.list });

  const expandedRowRender = (record: Namespace) => (
    <Table<NamespaceMember>
      dataSource={record.members || []}
      rowKey={m => `${m.namespace}-${m.user_id}`}
      columns={[
        { title: 'User ID', dataIndex: 'user_id' },
        { title: '角色', dataIndex: 'role', render: (v: string) => (
          <Tag color={v === 'admin' ? 'blue' : v === 'editor' ? 'green' : 'default'}>{v}</Tag>
        )},
      ]}
      pagination={false} size="small"
    />
  );

  return (
    <Card title="我的命名空间">
      <Table<Namespace>
        loading={isLoading}
        dataSource={nsList || []}
        rowKey="name"
        expandable={{ expandedRowRender }}
        columns={[
          { title: '名称', dataIndex: 'name' },
          { title: '成员数', key: 'members', render: (_, r) => r.members?.length || 0 },
          { title: '创建时间', dataIndex: 'created_at', render: (v: string) => new Date(v).toLocaleDateString() },
        ]}
        size="middle"
      />
    </Card>
  );
};

export default Namespaces;
