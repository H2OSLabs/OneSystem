import React, { useState } from 'react';
import { Card, Table, Select, Input, Button, Space, Modal, message, Tag, Popconfirm } from 'antd';
import { PlusOutlined, DeleteOutlined, SearchOutlined, SwapOutlined } from '@ant-design/icons';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { resources, admin, type Resource, type ResourceList } from '../../services/api';
import ResourceDetail from './ResourceDetail';
import ResourceForm from './ResourceForm';

const KINDS = [
  'VM', 'Container', 'ECS', 'Machine', 'BareMetalServer', 'HostNode', 'IncusInstance',
  'Secret', 'Config', 'User', 'Allocation',
  'Document', 'Image', 'Dataset', 'Artifact', 'License',
  'AIChannel', 'AIToken', 'AIQuota',
];

const Resources: React.FC = () => {
  const [kind, setKind] = useState('VM');
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const [selectedRowKeys, setSelectedRowKeys] = useState<string[]>([]);
  const [detailResource, setDetailResource] = useState<Resource | null>(null);
  const [showCreate, setShowCreate] = useState(false);
  const queryClient = useQueryClient();

  const { data, isLoading } = useQuery<ResourceList>({
    queryKey: ['resources', kind, page, search],
    queryFn: () => resources.list(kind, page, 20, search ? { name: search } : undefined),
  });

  const deleteMutation = useMutation({
    mutationFn: (name: string) => resources.delete(kind, name),
    onSuccess: () => { message.success('已删除'); queryClient.invalidateQueries({ queryKey: ['resources', kind] }); },
  });

  const bulkDeleteMutation = useMutation({
    mutationFn: (ids: string[]) => admin.bulkDelete(kind, ids),
    onSuccess: (res) => {
      message.success(`已删除 ${res.deleted} 项`);
      setSelectedRowKeys([]);
      queryClient.invalidateQueries({ queryKey: ['resources', kind] });
    },
  });

  const columns = [
    {
      title: '名称',
      key: 'name',
      render: (_: unknown, r: Resource) => (
        <a onClick={() => setDetailResource(r)}>{r.metadata?.name as string}</a>
      ),
    },
    { title: '命名空间', key: 'ns', render: (_: unknown, r: Resource) => r.metadata?.namespace as string || 'default' },
    { title: 'Owner', key: 'owner', render: (_: unknown, r: Resource) => (r.metadata?.owner as string || '').slice(0, 8) + '...' },
    {
      title: '状态',
      key: 'status',
      render: (_: unknown, r: Resource) => {
        const phase = r.status?.phase as string;
        return phase ? <Tag color={phase === 'active' ? 'green' : phase === 'pending' ? 'orange' : 'default'}>{phase}</Tag> : '-';
      },
    },
    { title: '创建时间', key: 'created', render: (_: unknown, r: Resource) => {
      const t = r.metadata?.created_at as string;
      return t ? new Date(t).toLocaleDateString() : '-';
    }},
    {
      title: '操作',
      key: 'actions',
      width: 100,
      render: (_: unknown, r: Resource) => (
        <Popconfirm title="确认删除?" onConfirm={() => deleteMutation.mutate(r.metadata?.name as string)}>
          <Button type="link" danger size="small" icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  return (
    <div>
      <Card>
        <Space style={{ marginBottom: 16 }} wrap>
          <Select value={kind} onChange={(v) => { setKind(v); setPage(1); }} style={{ width: 160 }}>
            {KINDS.map(k => <Select.Option key={k} value={k}>{k}</Select.Option>)}
          </Select>
          <Input
            placeholder="按名称搜索"
            prefix={<SearchOutlined />}
            value={search}
            onChange={e => setSearch(e.target.value)}
            onPressEnter={() => setPage(1)}
            style={{ width: 200 }}
            allowClear
          />
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setShowCreate(true)}>创建</Button>
          {selectedRowKeys.length > 0 && (
            <>
              <Popconfirm title={`批量删除 ${selectedRowKeys.length} 项?`} onConfirm={() => bulkDeleteMutation.mutate(selectedRowKeys)}>
                <Button danger icon={<DeleteOutlined />}>批量删除</Button>
              </Popconfirm>
              <Button icon={<SwapOutlined />} onClick={() => message.info('TODO: 批量迁移')}>批量迁移</Button>
            </>
          )}
        </Space>

        <Table<Resource>
          loading={isLoading}
          dataSource={data?.items || []}
          columns={columns}
          rowKey={(r) => (r.metadata?.id as string) || (r.metadata?.name as string)}
          rowSelection={{
            selectedRowKeys,
            onChange: (keys) => setSelectedRowKeys(keys as string[]),
          }}
          pagination={{
            current: page,
            pageSize: 20,
            total: data?.total || 0,
            onChange: setPage,
            showTotal: (total) => `共 ${total} 项`,
          }}
          size="middle"
        />
      </Card>

      {/* Detail Drawer */}
      <ResourceDetail resource={detailResource} onClose={() => setDetailResource(null)} />

      {/* Create Modal */}
      <ResourceForm
        kind={kind}
        open={showCreate}
        onClose={() => setShowCreate(false)}
        onSuccess={() => { setShowCreate(false); queryClient.invalidateQueries({ queryKey: ['resources', kind] }); }}
      />
    </div>
  );
};

export default Resources;
