import React, { useState } from 'react';
import { Card, Table, Button, Space, Modal, Form, Input, Tag, Popconfirm, message, Tabs, Typography } from 'antd';
import { PlusOutlined, DeleteOutlined, KeyOutlined, LockOutlined, CopyOutlined } from '@ant-design/icons';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { resources, secrets, type Resource, type ResourceList } from '../../services/api';

const Secrets: React.FC = () => {
  const [page, setPage] = useState(1);
  const [showCreate, setShowCreate] = useState(false);
  const [generatedPwd, setGeneratedPwd] = useState('');
  const [generatedKey, setGeneratedKey] = useState<{ public_key: string; private_key: string } | null>(null);
  const [createForm] = Form.useForm();
  const queryClient = useQueryClient();

  const { data, isLoading } = useQuery<ResourceList>({
    queryKey: ['my-secrets', page],
    queryFn: () => resources.list('Secret', page, 20),
  });

  const deleteMut = useMutation({
    mutationFn: (name: string) => resources.delete('Secret', name),
    onSuccess: () => { message.success('已删除'); queryClient.invalidateQueries({ queryKey: ['my-secrets'] }); },
  });

  const createMut = useMutation({
    mutationFn: (body: unknown) => resources.create('Secret', body),
    onSuccess: () => { message.success('创建成功'); setShowCreate(false); createForm.resetFields(); queryClient.invalidateQueries({ queryKey: ['my-secrets'] }); },
    onError: (err: Error) => message.error(err.message),
  });

  const genPwdMut = useMutation({
    mutationFn: () => secrets.generatePassword(32),
    onSuccess: (res) => setGeneratedPwd(res.password),
  });

  const genKeyMut = useMutation({
    mutationFn: () => secrets.generateKeypair(),
    onSuccess: (res) => setGeneratedKey(res),
  });

  const copyToClipboard = (text: string) => {
    navigator.clipboard.writeText(text);
    message.success('已复制');
  };

  return (
    <div>
      <Tabs items={[
        { key: 'list', label: '我的 Secret', children: (
          <Card>
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setShowCreate(true)} style={{ marginBottom: 16 }}>
              创建 Secret
            </Button>
            <Table<Resource>
              loading={isLoading}
              dataSource={data?.items || []}
              rowKey={r => (r.metadata?.id as string) || (r.metadata?.name as string)}
              columns={[
                { title: '名称', key: 'name', render: (_, r) => r.metadata?.name as string },
                { title: '命名空间', key: 'ns', render: (_, r) => (r.metadata?.namespace as string) || 'default' },
                { title: '类型', key: 'type', render: (_, r) => <Tag>{(r.spec?.type as string) || 'opaque'}</Tag> },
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
              pagination={{ current: page, pageSize: 20, total: data?.total || 0, onChange: setPage }}
              size="middle"
            />
          </Card>
        )},
        { key: 'tools', label: '密钥工具', children: (
          <Card>
            <Space direction="vertical" style={{ width: '100%' }} size="large">
              <Card size="small" title="生成随机密码">
                <Space>
                  <Button icon={<LockOutlined />} onClick={() => genPwdMut.mutate()} loading={genPwdMut.isPending}>生成</Button>
                  {generatedPwd && <>
                    <Typography.Text code copyable>{generatedPwd}</Typography.Text>
                  </>}
                </Space>
              </Card>
              <Card size="small" title="生成 SSH 密钥对">
                <Button icon={<KeyOutlined />} onClick={() => genKeyMut.mutate()} loading={genKeyMut.isPending}>生成密钥对</Button>
                {generatedKey && (
                  <div style={{ marginTop: 12 }}>
                    <Typography.Text strong>Public Key</Typography.Text>
                    <pre style={{ background: '#f5f5f5', padding: 8, borderRadius: 4, fontSize: 11, position: 'relative' }}>
                      {generatedKey.public_key}
                      <Button size="small" icon={<CopyOutlined />} style={{ position: 'absolute', top: 4, right: 4 }}
                        onClick={() => copyToClipboard(generatedKey.public_key)} />
                    </pre>
                    <Typography.Text strong>Private Key</Typography.Text>
                    <pre style={{ background: '#fff7e6', padding: 8, borderRadius: 4, fontSize: 11, position: 'relative' }}>
                      {generatedKey.private_key}
                      <Button size="small" icon={<CopyOutlined />} style={{ position: 'absolute', top: 4, right: 4 }}
                        onClick={() => copyToClipboard(generatedKey.private_key)} />
                    </pre>
                  </div>
                )}
              </Card>
            </Space>
          </Card>
        )},
      ]} />

      <Modal title="创建 Secret" open={showCreate} onCancel={() => setShowCreate(false)}
        onOk={() => createForm.validateFields().then(v => {
          createMut.mutate({ apiVersion: 'v1', kind: 'Secret', metadata: { name: v.name }, spec: { type: 'opaque' }, data: { value: v.value } });
        })} confirmLoading={createMut.isPending}>
        <Form form={createForm} layout="vertical">
          <Form.Item name="name" label="名称" rules={[{ required: true }]}>
            <Input placeholder="my-secret" />
          </Form.Item>
          <Form.Item name="value" label="内容" rules={[{ required: true }]}>
            <Input.TextArea rows={4} placeholder="secret value..." />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
};

export default Secrets;
