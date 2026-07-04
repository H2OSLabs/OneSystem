import React, { useState } from 'react';
import {
  Table, Button, Tag, Space, Modal, Form, Input, InputNumber, Select,
  Radio, DatePicker, message, Popconfirm, Tooltip, Typography, Progress,
} from 'antd';
import { PlusOutlined, DeleteOutlined, ReloadOutlined, CopyOutlined, ThunderboltOutlined } from '@ant-design/icons';
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { resources, type Resource, type ResourceList } from '../../services/api';

const { Text } = Typography;

const phaseColor = (phase: string) => {
  switch (phase) {
    case 'Active': return 'green';
    case 'Expired': return 'orange';
    case 'Exhausted': return 'red';
    case 'Refunded': return 'blue';
    case 'Disabled': return 'default';
    case 'Error': return 'red';
    default: return 'default';
  }
};

const copyToClipboard = (text: string) => {
  navigator.clipboard.writeText(text).then(() => message.success('已复制'));
};

interface AllocateFormValues {
  userRef: string;
  mode: 'single' | 'multi';
  channelRef: string;
  group: string;
  models: string;
  quota: number;
  unlimitedQuota: boolean;
  expiredAt: unknown;
  namespace: string;
}

const TokenTab: React.FC = () => {
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');
  const [showAllocate, setShowAllocate] = useState(false);
  const [showBatch, setShowBatch] = useState(false);
  const [batchText, setBatchText] = useState('');
  const [form] = Form.useForm<AllocateFormValues>();
  const queryClient = useQueryClient();
  const mode = Form.useWatch('mode', form);

  // Fetch AITokens
  const { data, isLoading } = useQuery<ResourceList>({
    queryKey: ['aitokens', page, search],
    queryFn: () => resources.list('AIToken', page, 20, search ? { name: search } : undefined),
  });

  // Fetch AIChannels for dropdown
  const { data: channelData } = useQuery<ResourceList>({
    queryKey: ['aichannels-for-select'],
    queryFn: () => resources.list('AIChannel', 1, 100),
  });

  const channels = channelData?.items || [];

  const createMutation = useMutation({
    mutationFn: (body: unknown) => resources.create('AIToken', body),
    onSuccess: () => {
      message.success('Token 分配成功');
      setShowAllocate(false);
      form.resetFields();
      queryClient.invalidateQueries({ queryKey: ['aitokens'] });
    },
    onError: (err: Error) => message.error(err.message),
  });

  const deleteMutation = useMutation({
    mutationFn: (name: string) => resources.delete('AIToken', name),
    onSuccess: () => {
      message.success('已删除');
      queryClient.invalidateQueries({ queryKey: ['aitokens'] });
    },
  });

  const batchMutation = useMutation({
    mutationFn: async (lines: string[]) => {
      const results = [];
      for (const line of lines) {
        const parts = line.split(',').map(s => s.trim());
        if (parts.length < 4) continue;
        const [userRef, channelRef, quota, models] = parts;
        const body = {
          apiVersion: 'v1',
          kind: 'AIToken',
          metadata: {
            name: `${userRef}-${channelRef}`.toLowerCase().replace(/[^a-z0-9-]/g, '-'),
            namespace: 'default',
            labels: { 'oneapi.provider': 'oneapi', 'oneapi.userRef': userRef },
          },
          spec: {
            provider: 'oneapi',
            mode: 'single',
            userRef,
            channelRef,
            models: models.split('|').map(s => s.trim()),
            quota: Number(quota),
          },
        };
        try {
          const res = await resources.create('AIToken', body);
          results.push({ user: userRef, success: true, key: (res.status?.tokenKey as string) || '' });
        } catch (e) {
          results.push({ user: userRef, success: false, error: (e as Error).message });
        }
      }
      return results;
    },
    onSuccess: (results) => {
      const ok = results.filter(r => r.success).length;
      const fail = results.filter(r => !r.success).length;
      message.success(`批量分配完成: ${ok} 成功, ${fail} 失败`);
      setShowBatch(false);
      setBatchText('');
      queryClient.invalidateQueries({ queryKey: ['aitokens'] });
    },
  });

  const handleAllocate = () => {
    form.validateFields().then(values => {
      const expiredAt = values.expiredAt
        ? (values.expiredAt as { toISOString: () => string }).toISOString()
        : undefined;

      const name = `${values.userRef}-${values.mode === 'single' ? values.channelRef : values.group}`
        .toLowerCase().replace(/[^a-z0-9-]/g, '-');

      const body = {
        apiVersion: 'v1',
        kind: 'AIToken',
        metadata: {
          name,
          namespace: values.namespace || 'default',
          labels: { 'oneapi.provider': 'oneapi', 'oneapi.userRef': values.userRef },
        },
        spec: {
          provider: 'oneapi',
          mode: values.mode,
          userRef: values.userRef,
          ...(values.mode === 'single' ? { channelRef: values.channelRef } : { group: values.group }),
          models: values.models ? values.models.split(',').map(s => s.trim()).filter(Boolean) : [],
          quota: values.quota,
          unlimitedQuota: values.unlimitedQuota || false,
          ...(expiredAt ? { expiredAt } : {}),
        },
      };
      createMutation.mutate(body);
    });
  };

  const handleBatch = () => {
    const lines = batchText.split('\n').map(l => l.trim()).filter(l => l && !l.startsWith('#'));
    if (lines.length === 0) {
      message.warning('没有有效的数据行');
      return;
    }
    batchMutation.mutate(lines);
  };

  const columns = [
    {
      title: '用户',
      key: 'user',
      width: 100,
      render: (_: unknown, r: Resource) => r.spec?.userRef as string || '-',
    },
    {
      title: '模式',
      key: 'mode',
      width: 80,
      render: (_: unknown, r: Resource) => {
        const m = r.spec?.mode as string;
        return <Tag color={m === 'single' ? 'blue' : 'purple'}>{m === 'single' ? '单通道' : '多通道'}</Tag>;
      },
    },
    {
      title: '通道/组',
      key: 'channel',
      width: 130,
      ellipsis: true,
      render: (_: unknown, r: Resource) => r.spec?.channelRef as string || r.spec?.group as string || '-',
    },
    {
      title: '模型',
      key: 'models',
      width: 140,
      ellipsis: true,
      render: (_: unknown, r: Resource) => {
        const models = r.spec?.models as string[];
        return models && Array.isArray(models) ? models.join(', ') : '-';
      },
    },
    {
      title: '配额用量',
      key: 'quota',
      width: 180,
      render: (_: unknown, r: Resource) => {
        const total = (r.spec?.quota as number) || 0;
        const used = (r.status?.usedQuota as number) || 0;
        const remain = (r.status?.remainQuota as number) || total;
        const unlimited = r.spec?.unlimitedQuota || r.status?.unlimitedQuota;
        if (unlimited) return <Tag color="blue">无限</Tag>;
        if (total <= 0) return '-';
        const pct = Math.round((used / total) * 100);
        return (
          <Tooltip title={`已用 ${used.toLocaleString()} / 总计 ${total.toLocaleString()} (剩余 ${remain.toLocaleString()})`}>
            <Progress percent={pct} size="small" status={pct >= 90 ? 'exception' : 'normal'} style={{ width: 140 }} />
          </Tooltip>
        );
      },
    },
    {
      title: '过期时间',
      key: 'expired',
      width: 110,
      render: (_: unknown, r: Resource) => {
        const exp = r.spec?.expiredAt as string;
        if (!exp) return <Text type="secondary">永久</Text>;
        const d = new Date(exp);
        const isExpired = d < new Date();
        return <Text type={isExpired ? 'danger' : undefined}>{d.toLocaleDateString()}</Text>;
      },
    },
    {
      title: '状态',
      key: 'phase',
      width: 80,
      render: (_: unknown, r: Resource) => {
        const phase = (r.status?.phase as string) || 'Pending';
        return <Tag color={phaseColor(phase)}>{phase}</Tag>;
      },
    },
    {
      title: 'Token Key',
      key: 'tokenKey',
      width: 150,
      render: (_: unknown, r: Resource) => {
        const key = r.status?.tokenKey as string;
        if (!key) return <Text type="secondary">-</Text>;
        return (
          <Space size={4}>
            <Text code style={{ fontSize: 11 }}>{key.slice(0, 12)}...</Text>
            <Button type="link" size="small" icon={<CopyOutlined />} onClick={() => copyToClipboard(key)} />
          </Space>
        );
      },
    },
    {
      title: '操作',
      key: 'actions',
      width: 60,
      render: (_: unknown, r: Resource) => (
        <Popconfirm title="确认删除?" onConfirm={() => deleteMutation.mutate(r.metadata?.name as string)}>
          <Button type="link" danger size="small" icon={<DeleteOutlined />} />
        </Popconfirm>
      ),
    },
  ];

  return (
    <>
      <Space style={{ marginBottom: 16 }} wrap>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => setShowAllocate(true)}>分配 Token</Button>
        <Button icon={<ThunderboltOutlined />} onClick={() => setShowBatch(true)}>批量分配</Button>
        <Button icon={<ReloadOutlined />} onClick={() => queryClient.invalidateQueries({ queryKey: ['aitokens'] })}>刷新</Button>
        <Input.Search
          placeholder="按名称搜索"
          value={search}
          onChange={e => setSearch(e.target.value)}
          onSearch={() => setPage(1)}
          style={{ width: 200 }}
          allowClear
        />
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
          showTotal: (total) => `共 ${total} 个 Token`,
        }}
        size="middle"
        scroll={{ x: 1100 }}
      />

      {/* 快速分配 Modal */}
      <Modal
        title="分配 AI Token"
        open={showAllocate}
        onCancel={() => { setShowAllocate(false); form.resetFields(); }}
        onOk={handleAllocate}
        confirmLoading={createMutation.isPending}
        width={560}
      >
        <Form form={form} layout="vertical" initialValues={{ mode: 'single', quota: 100000, namespace: 'default' }}>
          <Form.Item name="userRef" label="用户名" rules={[{ required: true, message: '请输入用户名' }]}>
            <Input placeholder="alice" />
          </Form.Item>

          <Form.Item name="mode" label="分配模式">
            <Radio.Group>
              <Radio.Button value="single">单通道</Radio.Button>
              <Radio.Button value="multi">多通道</Radio.Button>
            </Radio.Group>
          </Form.Item>

          {mode === 'single' ? (
            <Form.Item name="channelRef" label="选择通道" rules={[{ required: true, message: '请选择通道' }]}>
              <Select placeholder="选择 AI 通道" showSearch optionFilterProp="label">
                {channels.map(ch => (
                  <Select.Option
                    key={ch.metadata?.name as string}
                    value={ch.metadata?.name as string}
                    label={ch.metadata?.name as string}
                  >
                    <Space>
                      <span>{ch.metadata?.name as string}</span>
                      <Tag size-small>{(ch.spec?.models as string[])?.slice(0, 2).join(', ')}</Tag>
                      <Text type="secondary">${((ch.status?.balance as number) ?? 0).toFixed(2)}</Text>
                    </Space>
                  </Select.Option>
                ))}
              </Select>
            </Form.Item>
          ) : (
            <Form.Item name="group" label="通道组" rules={[{ required: true, message: '请输入组名' }]}>
              <Input placeholder="production" />
            </Form.Item>
          )}

          <Form.Item name="models" label="可用模型" extra="逗号分隔，留空则继承通道模型">
            <Input placeholder="gpt-4,gpt-3.5-turbo" />
          </Form.Item>

          <Space align="start">
            <Form.Item name="quota" label="配额">
              <InputNumber min={0} step={10000} style={{ width: 140 }} />
            </Form.Item>
            <Form.Item name="unlimitedQuota" label="无限" valuePropName="checked">
              <Select style={{ width: 80 }} options={[{ value: false, label: '否' }, { value: true, label: '是' }]} />
            </Form.Item>
            <Form.Item name="expiredAt" label="过期时间">
              <DatePicker placeholder="永不过期" style={{ width: 160 }} />
            </Form.Item>
          </Space>

          <Form.Item name="namespace" label="命名空间">
            <Input placeholder="default" />
          </Form.Item>
        </Form>
      </Modal>

      {/* 批量分配 Modal */}
      <Modal
        title="批量分配 Token"
        open={showBatch}
        onCancel={() => { setShowBatch(false); setBatchText(''); }}
        onOk={handleBatch}
        confirmLoading={batchMutation.isPending}
        width={640}
      >
        <p style={{ marginBottom: 8, color: '#666' }}>
          每行一条，格式: <Text code>用户名, 通道名, 配额, 模型(用|分隔)</Text>
        </p>
        <Input.TextArea
          rows={12}
          value={batchText}
          onChange={e => setBatchText(e.target.value)}
          placeholder={`# 示例 (以#开头的行会被忽略)\nalice, openai-gpt4, 100000, gpt-4|gpt-4-turbo\nbob, openai-gpt4, 50000, gpt-4\ncharlie, deepseek, 200000, deepseek-chat|deepseek-coder`}
          style={{ fontFamily: 'monospace', fontSize: 12 }}
        />
      </Modal>
    </>
  );
};

export default TokenTab;
