import React, { useState } from 'react';
import { Table, Button, Tag, Space, Modal, Form, Input, InputNumber, Select, message, Popconfirm, Tooltip } from 'antd';
import { PlusOutlined, DeleteOutlined, ReloadOutlined, EditOutlined } from '@ant-design/icons';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { resources, type Resource, type ResourceList } from '../../services/api';

const CHANNEL_TYPES: Record<number, string> = {
  1: 'OpenAI',
  2: 'API2D',
  3: 'Azure',
  4: 'CloseAI',
  5: 'OpenAI-SB',
  8: '自定义',
  14: 'Anthropic',
  15: 'Baidu',
  17: 'Ali',
  18: 'Xunfei',
  19: 'AI360',
  23: 'Tencent',
  24: 'Gemini',
  25: 'Moonshot',
  26: 'Baichuan',
  27: 'Minimax',
  28: 'Mistral',
  29: 'Groq',
  31: 'Lingyi',
  33: 'SiliconFlow',
  40: 'DeepSeek',
};

const phaseColor = (phase: string) => {
  switch (phase) {
    case 'Ready': return 'green';
    case 'Degraded': return 'orange';
    case 'Disabled': return 'default';
    case 'Error': return 'red';
    default: return 'default';
  }
};

interface ChannelFormValues {
  name: string;
  type: number;
  key: string;
  baseURL: string;
  models: string;
  groups: string;
  weight: number;
  priority: number;
  balance: number;
  namespace: string;
}

const ChannelTab: React.FC = () => {
  const [page, setPage] = useState(1);
  const [showCreate, setShowCreate] = useState(false);
  const [form] = Form.useForm<ChannelFormValues>();
  const queryClient = useQueryClient();

  const { data, isLoading } = useQuery<ResourceList>({
    queryKey: ['aichannels', page],
    queryFn: () => resources.list('AIChannel', page, 20),
  });

  const createMutation = useMutation({
    mutationFn: (body: unknown) => resources.create('AIChannel', body),
    onSuccess: () => {
      message.success('通道创建成功');
      setShowCreate(false);
      form.resetFields();
      queryClient.invalidateQueries({ queryKey: ['aichannels'] });
    },
    onError: (err: Error) => message.error(err.message),
  });

  const deleteMutation = useMutation({
    mutationFn: (name: string) => resources.delete('AIChannel', name),
    onSuccess: () => {
      message.success('已删除');
      queryClient.invalidateQueries({ queryKey: ['aichannels'] });
    },
  });

  const handleCreate = () => {
    form.validateFields().then(values => {
      const body = {
        apiVersion: 'v1',
        kind: 'AIChannel',
        metadata: {
          name: values.name,
          namespace: values.namespace || 'default',
          labels: { 'oneapi.provider': 'oneapi' },
        },
        spec: {
          provider: 'oneapi',
          type: values.type,
          name: values.name,
          key: values.key,
          baseURL: values.baseURL,
          models: values.models.split(',').map(s => s.trim()).filter(Boolean),
          groups: values.groups ? values.groups.split(',').map(s => s.trim()).filter(Boolean) : ['default'],
          weight: values.weight || 10,
          priority: values.priority || 100,
          balance: values.balance || 0,
        },
      };
      createMutation.mutate(body);
    });
  };

  const columns = [
    {
      title: '名称',
      dataIndex: ['metadata', 'name'],
      key: 'name',
      width: 160,
      ellipsis: true,
    },
    {
      title: '类型',
      key: 'type',
      width: 100,
      render: (_: unknown, r: Resource) => {
        const t = r.spec?.type as number;
        return <Tag>{CHANNEL_TYPES[t] || `Type ${t}`}</Tag>;
      },
    },
    {
      title: '模型',
      key: 'models',
      width: 200,
      ellipsis: true,
      render: (_: unknown, r: Resource) => {
        const models = r.spec?.models as string[];
        if (!models || !Array.isArray(models)) return '-';
        return (
          <Tooltip title={models.join(', ')}>
            <span>{models.slice(0, 3).join(', ')}{models.length > 3 ? ` +${models.length - 3}` : ''}</span>
          </Tooltip>
        );
      },
    },
    {
      title: '余额 (USD)',
      key: 'balance',
      width: 110,
      render: (_: unknown, r: Resource) => {
        const balance = (r.status?.balance as number) ?? (r.spec?.balance as number) ?? 0;
        const color = balance <= 0 ? 'red' : balance < 50 ? 'orange' : 'green';
        return <Tag color={color}>${typeof balance === 'number' ? balance.toFixed(2) : balance}</Tag>;
      },
    },
    {
      title: '组',
      key: 'groups',
      width: 120,
      render: (_: unknown, r: Resource) => {
        const groups = r.spec?.groups as string[];
        return groups && Array.isArray(groups) ? groups.join(', ') : '-';
      },
    },
    {
      title: '状态',
      key: 'phase',
      width: 90,
      render: (_: unknown, r: Resource) => {
        const phase = (r.status?.phase as string) || 'Pending';
        return <Tag color={phaseColor(phase)}>{phase}</Tag>;
      },
    },
    {
      title: '命名空间',
      key: 'ns',
      width: 100,
      render: (_: unknown, r: Resource) => (r.metadata?.namespace as string) || 'default',
    },
    {
      title: '操作',
      key: 'actions',
      width: 80,
      render: (_: unknown, r: Resource) => (
        <Popconfirm title="确认删除此通道?" onConfirm={() => deleteMutation.mutate(r.metadata?.name as string)}>
          <Button type="link" danger size="small" icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  return (
    <>
      <Space style={{ marginBottom: 16 }}>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setShowCreate(true)}>上架通道</Button>
        <Button icon={<ReloadOutlined />} onClick={() => queryClient.invalidateQueries({ queryKey: ['aichannels'] })}>刷新</Button>
      </Space>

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
          showTotal: (total) => `共 ${total} 个通道`,
        }}
        size="middle"
        scroll={{ x: 960 }}
      />

      <Modal
        title="上架 AI 通道"
        open={showCreate}
        onCancel={() => { setShowCreate(false); form.resetFields(); }}
        onOk={handleCreate}
        confirmLoading={createMutation.isPending}
        width={640}
      >
        <Form form={form} layout="vertical" initialValues={{ type: 1, weight: 10, priority: 100, namespace: 'default' }}>
          <Form.Item name="name" label="通道名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input placeholder="如 openai-gpt4" />
          </Form.Item>
          <Form.Item name="type" label="通道类型" rules={[{ required: true }]}>
            <Select>
              {Object.entries(CHANNEL_TYPES).map(([k, v]) => (
                <Select.Option key={k} value={Number(k)}>{v}</Select.Option>
              ))}
            </Select>
          </Form.Item>
          <Form.Item name="key" label="API Key" rules={[{ required: true, message: '请输入 API Key' }]}>
            <Input.Password placeholder="sk-..." />
          </Form.Item>
          <Form.Item
            name="baseURL"
            label="Base URL"
            rules={[{ required: true, message: '请输入 API 地址' }]}
            extra="OpenAI 类型不要带 /v1（系统会自动剥离）；其它类型按上游文档填"
          >
            <Input placeholder="https://api.openai.com" />
          </Form.Item>
          <Form.Item name="models" label="模型列表" rules={[{ required: true, message: '请输入支持的模型' }]}
            extra="多个模型用英文逗号分隔">
            <Input placeholder="gpt-4,gpt-4-turbo,gpt-3.5-turbo" />
          </Form.Item>
          <Form.Item name="groups" label="通道组" extra="多个组用逗号分隔，留空默认 default">
            <Input placeholder="production,testing" />
          </Form.Item>
          <Space>
            <Form.Item name="weight" label="权重">
              <InputNumber min={1} max={100} />
            </Form.Item>
            <Form.Item name="priority" label="优先级">
              <InputNumber min={0} />
            </Form.Item>
            <Form.Item name="balance" label="初始余额 (USD)">
              <InputNumber min={0} precision={2} />
            </Form.Item>
          </Space>
          <Form.Item name="namespace" label="命名空间">
            <Input placeholder="default" />
          </Form.Item>
        </Form>
      </Modal>
    </>
  );
};

export default ChannelTab;
