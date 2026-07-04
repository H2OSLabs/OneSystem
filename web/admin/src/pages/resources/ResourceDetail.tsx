import React from 'react';
import { Drawer, Descriptions, Tag, Typography } from 'antd';
import type { Resource } from '../../services/api';

interface Props {
  resource: Resource | null;
  onClose: () => void;
}

const ResourceDetail: React.FC<Props> = ({ resource, onClose }) => {
  if (!resource) return null;

  const meta = resource.metadata || {};
  const spec = resource.spec || {};
  const status = resource.status || {};

  return (
    <Drawer
      title={`${resource.kind} / ${meta.name as string}`}
      open={!!resource}
      onClose={onClose}
      width={640}
    >
      <Descriptions column={1} bordered size="small">
        <Descriptions.Item label="Kind">{resource.kind}</Descriptions.Item>
        <Descriptions.Item label="Name">{meta.name as string}</Descriptions.Item>
        <Descriptions.Item label="Namespace">{(meta.namespace as string) || 'default'}</Descriptions.Item>
        <Descriptions.Item label="Owner">{meta.owner as string}</Descriptions.Item>
        <Descriptions.Item label="Created">{meta.created_at ? new Date(meta.created_at as string).toLocaleString() : '-'}</Descriptions.Item>
        <Descriptions.Item label="Updated">{meta.updated_at ? new Date(meta.updated_at as string).toLocaleString() : '-'}</Descriptions.Item>
        {meta.labels ? (
          <Descriptions.Item label="Labels">
            {Object.entries(meta.labels as Record<string, string>).map(([k, v]) => (
              <Tag key={k}>{k}={v}</Tag>
            ))}
          </Descriptions.Item>
        ) : null}
      </Descriptions>

      <Typography.Title level={5} style={{ marginTop: 16 }}>Spec</Typography.Title>
      <pre style={{ background: '#f5f5f5', padding: 12, borderRadius: 4, fontSize: 12, overflow: 'auto', maxHeight: 300 }}>
        {JSON.stringify(spec, null, 2)}
      </pre>

      {Object.keys(status).length > 0 && (
        <>
          <Typography.Title level={5} style={{ marginTop: 16 }}>Status</Typography.Title>
          <pre style={{ background: '#f0f9ff', padding: 12, borderRadius: 4, fontSize: 12, overflow: 'auto', maxHeight: 200 }}>
            {JSON.stringify(status, null, 2)}
          </pre>
        </>
      )}
    </Drawer>
  );
};

export default ResourceDetail;
