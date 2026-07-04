import React, { useState } from 'react';
import { Modal, Input, message } from 'antd';
import { useMutation } from '@tanstack/react-query';
import { resources } from '../../services/api';

interface Props {
  kind: string;
  open: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

const TEMPLATE = (kind: string) => JSON.stringify({
  apiVersion: 'v1',
  kind,
  metadata: { name: '', namespace: '' },
  spec: {},
}, null, 2);

const ResourceForm: React.FC<Props> = ({ kind, open, onClose, onSuccess }) => {
  const [yaml, setYaml] = useState(() => TEMPLATE(kind));

  React.useEffect(() => { if (open) setYaml(TEMPLATE(kind)); }, [kind, open]);

  const createMutation = useMutation({
    mutationFn: (body: unknown) => resources.create(kind, body),
    onSuccess: () => { message.success('创建成功'); onSuccess(); },
    onError: (err: Error) => message.error(err.message),
  });

  const handleOk = () => {
    try {
      const parsed = JSON.parse(yaml);
      createMutation.mutate(parsed);
    } catch {
      message.error('JSON 格式错误');
    }
  };

  return (
    <Modal
      title={`创建 ${kind}`}
      open={open}
      onCancel={onClose}
      onOk={handleOk}
      confirmLoading={createMutation.isPending}
      width={640}
    >
      <Input.TextArea
        rows={16}
        value={yaml}
        onChange={e => setYaml(e.target.value)}
        style={{ fontFamily: 'monospace', fontSize: 12 }}
      />
    </Modal>
  );
};

export default ResourceForm;
