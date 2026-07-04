import React, { useState } from 'react';
import { Card, Table, Select, Input, Button, Space, Modal, Drawer, Descriptions, Tag, Popconfirm, Typography, message } from 'antd';
import { PlusOutlined, DeleteOutlined, SearchOutlined } from '@ant-design/icons';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { resources, type Resource, type ResourceList } from '../../services/api';

const KINDS = [
  'VM', 'Container', 'ECS', 'Machine', 'IncusInstance',
  'Config', 'Allocation',
  'Document', 'Image', 'Dataset', 'Artifact', 'License',
  'AIChannel', 'AIToken', 'AIQuota',
];

const TEMPLATE = (kind: string) => JSON.stringify({
  apiVersion: 'v1', kind, metadata: { name: '', namespace: '' }, spec: {},
}, null, 2);

const Resources: React.FC = () => {
  const [kind, setKind] = useState('VM');
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const [detail, setDetail] = useState<Resource | null>(null);
  const [showCreate, setShowCreate] = useState(false);
  const [yaml, setYaml] = useState('');
  const queryClient = useQueryClient();

  const { data, isLoading } = useQuery<ResourceList>({
    queryKey: ['resources', kind, page, search],
    queryFn: () => resources.list(kind, page, 20, search ? { name: search } : undefined),
  });

  const deleteMut = useMutation({
    mutationFn: (name: string) => resources.delete(kind, name),
    onSuccess: () => { message.success('已删除'); queryClient.invalidateQueries({ queryKey: ['resources', kind] }); },
  });

  const createMut = useMutation({
    mutationFn: (body: unknown) => resources.create(kind, body),
    onSuccess: () => { message.success('创建成功'); setShowCreate(false); queryClient.invalidateQueries({ queryKey: ['resources', kind] }); },
    onError: (err: Error) => message.error(err.message),
  });

  return (
    <div>
      <Card>
        <Space style={{ marginBottom: 16 }} wrap>
          <Select value={kind} onChange={v => { setKind(v); setPage(1); }} style={{ width: 160 }}>
            {KINDS.map(k => <Select.Option key={k} value={k}>{k}</Select.Option>)}
          </Select>
          <Input placeholder="按名称搜索" prefix={<SearchOutlined />} value={search}
            onChange={e => setSearch(e.target.value)} onPressEnter={() => setPage(1)}
            style={{ width: 200 }} allowClear />
          <Button type="primary" icon={<PlusOutlined />} onClick={() => { setYaml(TEMPLATE(kind)); setShowCreate(true); }}>创建</Button>
        </Space>

        <Table<Resource>
          loading={isLoading}
          dataSource={data?.items || []}
          rowKey={r => (r.metadata?.id as string) || (r.metadata?.name as string)}
          columns={[
            { title: '名称', key: 'name', render: (_, r) => <a onClick={() => setDetail(r)}>{r.metadata?.name as string}</a> },
            { title: '命名空间', key: 'ns', render: (_, r) => (r.metadata?.namespace as string) || 'default' },
            { title: '状态', key: 'status', render: (_, r) => {
              const p = r.status?.phase as string;
              return p ? <Tag color={p === 'active' ? 'green' : p === 'pending' ? 'orange' : 'default'}>{p}</Tag> : '-';
            }},
            { title: '创建时间', key: 'created', render: (_, r) => {
              const t = r.metadata?.created_at as string;
              return t ? new Date(t).toLocaleDateString() : '-';
            }},
            { title: '操作', key: 'actions', width: 80, render: (_, r) => (
              <Popconfirm title="确认删除?" onConfirm={() => deleteMut.mutate(r.metadata?.name as string)}>
                <Button type="link" danger size="small" icon={<DeleteOutlined />} />
              </Popconfirm>
            )},
          ]}
          pagination={{ current: page, pageSize: 20, total: data?.total || 0, onChange: setPage, showTotal: t => `共 ${t} 项` }}
          size="middle"
        />
      </Card>

      {/* Detail drawer */}
      <Drawer title={detail ? `${detail.kind} / ${detail.metadata?.name}` : ''} open={!!detail} onClose={() => setDetail(null)} width={560}>
        {detail && <>
          <Descriptions column={1} bordered size="small">
            <Descriptions.Item label="Kind">{detail.kind}</Descriptions.Item>
            <Descriptions.Item label="Name">{detail.metadata?.name as string}</Descriptions.Item>
            <Descriptions.Item label="Namespace">{(detail.metadata?.namespace as string) || 'default'}</Descriptions.Item>
            <Descriptions.Item label="Created">{detail.metadata?.created_at ? new Date(detail.metadata.created_at as string).toLocaleString() : '-'}</Descriptions.Item>
          </Descriptions>
          <Typography.Title level={5} style={{ marginTop: 16 }}>Spec</Typography.Title>
          <pre style={{ background: '#f5f5f5', padding: 12, borderRadius: 4, fontSize: 12, overflow: 'auto', maxHeight: 300 }}>
            {JSON.stringify(detail.spec, null, 2)}
          </pre>
          {detail.status && Object.keys(detail.status).length > 0 && <>
            <Typography.Title level={5} style={{ marginTop: 16 }}>Status</Typography.Title>
            <pre style={{ background: '#f0f9ff', padding: 12, borderRadius: 4, fontSize: 12, overflow: 'auto', maxHeight: 200 }}>
              {JSON.stringify(detail.status, null, 2)}
            </pre>
          </>}
        </>}
      </Drawer>

      {/* Create modal */}
      <Modal title={`创建 ${kind}`} open={showCreate} onCancel={() => setShowCreate(false)}
        onOk={() => { try { createMut.mutate(JSON.parse(yaml)); } catch { message.error('JSON 格式错误'); } }}
        confirmLoading={createMut.isPending} width={600}>
        <Input.TextArea rows={14} value={yaml} onChange={e => setYaml(e.target.value)}
          style={{ fontFamily: 'monospace', fontSize: 12 }} />
      </Modal>
    </div>
  );
};

export default Resources;
