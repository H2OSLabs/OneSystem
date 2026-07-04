import React, { useState } from 'react';
import { Card, Table, Button, Modal, Form, Input, Select, Space, Tag, message, Popconfirm } from 'antd';
import { PlusOutlined, DeleteOutlined, UserAddOutlined } from '@ant-design/icons';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { namespaces, type Namespace, type NamespaceMember } from '../../services/api';

const Namespaces: React.FC = () => {
  const [showCreate, setShowCreate] = useState(false);
  const [memberModal, setMemberModal] = useState<string | null>(null);
  const [createForm] = Form.useForm();
  const [memberForm] = Form.useForm();
  const queryClient = useQueryClient();

  const { data: nsList, isLoading } = useQuery({
    queryKey: ['namespaces'],
    queryFn: namespaces.list,
  });

  const createMutation = useMutation({
    mutationFn: namespaces.create,
    onSuccess: () => { message.success('创建成功'); setShowCreate(false); createForm.resetFields(); queryClient.invalidateQueries({ queryKey: ['namespaces'] }); },
    onError: (err: Error) => message.error(err.message),
  });

  const deleteMutation = useMutation({
    mutationFn: namespaces.delete,
    onSuccess: () => { message.success('已删除'); queryClient.invalidateQueries({ queryKey: ['namespaces'] }); },
  });

  const addMemberMutation = useMutation({
    mutationFn: ({ ns, body }: { ns: string; body: { user_id: string; role: string } }) => namespaces.addMember(ns, body),
    onSuccess: () => { message.success('成员已添加'); setMemberModal(null); memberForm.resetFields(); queryClient.invalidateQueries({ queryKey: ['namespaces'] }); },
    onError: (err: Error) => message.error(err.message),
  });

  const removeMemberMutation = useMutation({
    mutationFn: ({ ns, userId }: { ns: string; userId: string }) => namespaces.removeMember(ns, userId),
    onSuccess: () => { message.success('成员已移除'); queryClient.invalidateQueries({ queryKey: ['namespaces'] }); },
  });

  const columns = [
    { title: '名称', dataIndex: 'name', key: 'name' },
    { title: 'Owner', dataIndex: 'owner', key: 'owner', render: (v: string) => v?.slice(0, 8) + '...' },
    { title: '成员数', key: 'members', render: (_: unknown, r: Namespace) => r.members?.length || 0 },
    { title: '创建时间', dataIndex: 'created_at', key: 'created', render: (v: string) => new Date(v).toLocaleDateString() },
    {
      title: '操作',
      key: 'actions',
      render: (_: unknown, r: Namespace) => (
        <Space>
          <Button size="small" icon={<UserAddOutlined />} onClick={() => setMemberModal(r.name)}>成员</Button>
          <Popconfirm title="确认删除?" onConfirm={() => deleteMutation.mutate(r.name)}>
            <Button size="small" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        </Space>
      ),
    },
  ];

  // Expanded row: show members
  const expandedRowRender = (record: Namespace) => {
    const members = record.members || [];
    return (
      <Table<NamespaceMember>
        dataSource={members}
        rowKey={(m) => `${m.namespace}-${m.user_id}`}
        columns={[
          { title: 'User ID', dataIndex: 'user_id', key: 'uid' },
          { title: '角色', dataIndex: 'role', key: 'role', render: (v: string) => <Tag color={v === 'admin' ? 'blue' : v === 'editor' ? 'green' : 'default'}>{v}</Tag> },
          {
            title: '操作', key: 'actions',
            render: (_: unknown, m: NamespaceMember) => (
              <Popconfirm title="移除此成员?" onConfirm={() => removeMemberMutation.mutate({ ns: record.name, userId: m.user_id })}>
                <Button size="small" danger type="link">移除</Button>
              </Popconfirm>
            ),
          },
        ]}
        pagination={false}
        size="small"
      />
    );
  };

  return (
    <Card>
      <Button type="primary" icon={<PlusOutlined />} onClick={() => setShowCreate(true)} style={{ marginBottom: 16 }}>
        创建命名空间
      </Button>

      <Table<Namespace>
        loading={isLoading}
        dataSource={nsList || []}
        columns={columns}
        rowKey="name"
        expandable={{ expandedRowRender }}
        size="middle"
      />

      {/* Create NS Modal */}
      <Modal
        title="创建命名空间"
        open={showCreate}
        onCancel={() => setShowCreate(false)}
        onOk={() => createForm.validateFields().then(v => createMutation.mutate(v))}
        confirmLoading={createMutation.isPending}
      >
        <Form form={createForm} layout="vertical">
          <Form.Item name="name" label="名称" rules={[{ required: true }]}>
            <Input placeholder="my-namespace" />
          </Form.Item>
        </Form>
      </Modal>

      {/* Add Member Modal */}
      <Modal
        title={`添加成员到 ${memberModal}`}
        open={!!memberModal}
        onCancel={() => setMemberModal(null)}
        onOk={() => memberForm.validateFields().then(v => addMemberMutation.mutate({ ns: memberModal!, body: v }))}
        confirmLoading={addMemberMutation.isPending}
      >
        <Form form={memberForm} layout="vertical">
          <Form.Item name="user_id" label="User ID (OneAuth UUID)" rules={[{ required: true }]}>
            <Input />
          </Form.Item>
          <Form.Item name="role" label="角色" initialValue="viewer">
            <Select options={[
              { value: 'viewer', label: 'Viewer' },
              { value: 'editor', label: 'Editor' },
              { value: 'admin', label: 'Admin' },
            ]} />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  );
};

export default Namespaces;
