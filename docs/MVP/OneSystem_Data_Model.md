

# OneSystem Data Model Specification

## 文档信息
- **基线版本**: OneSystem v1.6.3 MVP (DocumentDB)
- **目标**: 定义系统中核心资源的 JSON 数据模型 (Schema)，重点描述 **Secret 引用** 与 **安全接入** 的数据结构。

---

## 一、通用模型 (Common Model)

所有资源存储在 DocumentDB 中，遵循 Kubernetes Resource Model 风格的 JSON 结构。

### 1.1 根结构 (Root Structure)
```json
{
  "apiVersion": "v1",
  "kind": "<ResourceType>",
  "metadata": {
    "id": "uuid-v4",          // DB 主键 (_id)
    "name": "string",         // 业务唯一标识 (索引: GIN)
    "owner": "string",        // 所有者 (索引: GIN)
    "created_at": "timestamp",
    "updated_at": "timestamp",
    "content_hash": "sha256", // Git Blob SHA 用于同步检查
    "labels": {               // 索引: GIN
      "group": "group A",     
      "env": "prod"
    }
  },
  "spec": { ... },            // 期望状态 (用户定义, GIN Path索引)
  "status": {  ... }           // 实际状态 (运行时生成)
}
```

**设计决策: Metadata、Labels、Spec**

*   **Metadata (GIN Index)**: 采用 PostgreSQL JSONB GIN 索引策略。
    *   **Core Fields**: `metadata` 列整体建立 GIN 索引 (`metadata @> ...`)，支持对 `labels`、`owner` 等任意子字段的高效组合查询。
    *   **Performance**: GIN (Generalized Inverted Index) 对稀疏键值对（如 Labels）查询性能极佳，无需预先定义 Schema。
*   **Spec (GIN Path Index)**: 
    *   **策略**: 对 `spec` 列建立 GIN 索引，支持对特定路径的查询 (e.g. `spec->configuration->cpu`).
    *   **差异**: 为了支持 `cpu>4` 等比较查询，关键字段（数值型）可能需要建立 B-Tree 表达式索引。
*   **PostgreSQL vs MongoDB**: 
    *   选用 PostgreSQL JSONB 使得我们能同时获得关系型数据库的事务/Join 能力和文档数据库的灵活性。
    *   OneSystem 选择遵循 **Kubernetes Resource Model (KRM)** 标准，将所有元数据收敛在 `metadata` 中，利用 GIN 索引解决查询问题。

### 1.2 密钥引用标准 (Secret Reference Pattern)
在资源中引用 Secret 时，统一使用以下两种模式之一：

**模式 A: 完整引用 (SecretKeyRef)**
用于引用 Secret 中的特定 Key（如环境变量注入）。
```json
{
  "secretKeyRef": {
    "name": "my-secret",  // Secret 资源名称
    "key": "password"     // Secret data 中的键名
  }
}
```

**模式 B: 资源引用 (SecretRef)**
用于引用整个 Secret（如证书、SSH Key）。
```json
{
  "secretRef": {
    "name": "my-ssh-key"
  }
}
```

---

## 二、IAM 资源 (Identity & Access)

### 2.1 User (用户)
```json
{
  "apiVersion": "v1",
  "kind": "User",
  "metadata": { "name": "john-doe" },
  "spec": {
    "email": "john@example.com",
    "oneauth_id": "oauth2-sub-uuid",  // 关联 OneAuth
    "role": "admin",                  // admin | user
    "status": "active"
  }
}
```

### 2.2 Secret (机密)
核心安全资源，`data` 字段存储 SOPS 加密后的字符串。
```json
{
  "apiVersion": "v1",
  "kind": "Secret",
  "metadata": { "name": "db-prod-pass" },
  "spec": {
    "type": "Opaque",                 // Opaque | SSHAuth | TLS | RegistryAuth
    "rotation": { "interval": "90d" } // 轮转策略
  },
  "data": {
    // 值为 SOPS 加密后的字符串: "ENC[AES256_GCM,data:...]"
    "username": "ENC[...]",
    "password": "ENC[...]",
    "private_key": "ENC[...]"
  },
  // [便捷功能] 明文写入字段 (Write-Only)
  // 上传时可填此字段，API Server 会自动加密并移入 `data`，随后清空 `stringData`。
  "stringData": {
    "password": "my-plain-password"
  }
}
```

---

## 三、基础设施资源 (Infrastructure)

此类资源通常需要 SSH Key 或 密码进行纳管。

### 3.1 ECS (云服务器)
```json
{
  "apiVersion": "v1",
  "kind": "ECS",
  "metadata": { "name": "web-01" },
  "spec": {
    "provider": "aws",
    "region": "us-west-2",
    "instance_id": "i-0xxxx",
    "public_ip": "1.2.3.4",
    "private_ip": "10.0.0.1",
    "access": {
      "ssh_port": 22,
      "ssh_user": "ubuntu",
      // 引用 Secret 进行 SSH 登录
      "auth_secret_ref": { "name": "prod-ssh-key" }
    }
  }
}
```

### 3.2 PhysicalMachine (物理机)
```json
{
  "apiVersion": "v1",
  "kind": "PhysicalMachine",
  "metadata": { "name": "baremetal-01" },
  "spec": {
    "idc": "bj-dc1",
    "rack": "A01",
    "ip": "192.168.1.100",
    "bmc_ip": "192.168.1.200", // 带外管理 IP
    "access": {
      "ssh_port": 22,
      "ssh_user": "root",
      "auth_secret_ref": { "name": "idc-root-key" }
    },
    // 带外管理凭证
    "bmc_auth_secret_ref": { "name": "idc-bmc-pass" }
  }
}
```

---

## 四、平台资源 (Platform)

此类资源作为服务运行的依赖，通常需要认证凭证。

### 4.1 Database (数据库)
```json
{
  "apiVersion": "v1",
  "kind": "Database",
  "metadata": { "name": "user-db-primary" },
  "spec": {
    "engine": "postgres",
    "version": "15",
    "host": "db.prod.local",
    "port": 5432,
    "database_name": "users",
    // 数据库管理员凭证
    "admin_secret_ref": { "name": "user-db-admin-creds" }
  }
}
```

### 4.2 Restistry (镜像仓库)
```json
{
  "apiVersion": "v1",
  "kind": "Registry",
  "metadata": { "name": "harbor-internal" },
  "spec": {
    "type": "harbor", // or ecr, dockerhub
    "url": "registry.corp.com",
    // 仓库访问凭证 (Username/Password)
    "auth_secret_ref": { "name": "harbor-pull-secret" }
  }
}
```

### 4.3 DockerHost (远程 Docker)
```json
{
  "apiVersion": "v1",
  "kind": "DockerHost",
  "metadata": { "name": "docker-node-01" },
  "spec": {
    "host": "192.168.1.50",
    "port": 2376,
    "protocol": "tcp", // or "ssh"
    // 远程连接凭证 (TLS Certs 或 SSH Key)
    "auth_secret_ref": { "name": "docker-tls-certs" }
  }
}
```

### 4.4 K8sCluster (Kubernetes 集群)

```json
{
  "apiVersion": "v1",
  "kind": "K8sCluster",
  "metadata": { "name": "k8s-prod-us" },
  "spec": {
    "api_server": "https://k8s-api.prod.com:6443",
    "version": "1.28",
    // Kubeconfig 内容通常作为 Secret 存储
    "kubeconfig_secret_ref": { "name": "k8s-prod-kubeconfig" }
  }
}

```

---

## 五、业务资源 (Business)

### 5.1 Service (微服务)
采用 **多态 Spec** 设计。根据 `spec.type` 的不同，使用不同的配置子集。

#### Typology (类型定义)
*   **type**: `Host` | `DockerCompose` | `Kubernetes`

#### A. 宿主机部署 (Legacy Host App)
直接在裸金属或虚拟机上运行进程。
```json
{
  "apiVersion": "v1",
  "kind": "Service",
  "metadata": { "name": "legacy-payment-worker" },
  "spec": {
    "type": "Host",
    // 绑定具体的计算节点
    "host_spec": {
      "target_node_ref": { "name": "web-01" }, // Ref -> ECS or PhysicalMachine
      "deploy_path": "/opt/apps/payment",
      "command": "./start_worker.sh",
      "artifact_url": "s3://builds/payment-v1.tgz"
    },
    // 通用环境变量
    "env": [
      { "name": "ENV", "value": "prod" }
    ]
  }
}
```

#### B. Docker Compose 部署 (Simple Web Stack)
在单机 DockerHost 上拉起简单的容器编排。
```json
{
  "apiVersion": "v1",
  "kind": "Service",
  "metadata": { "name": "blog-stack" },
  "spec": {
    "type": "DockerCompose",
    "compose_spec": {
      "target_host_ref": { "name": "docker-node-01" }, // Ref -> DockerHost
      "project_name": "my-blog",
      // 直接内嵌 compose 文件内容
      "compose_content": "version: '3'\nservices:\n  wordpress: ..." 
    }
  }
}
```

#### C. Kubernetes 部署 (Cloud Native Microservice)
在 K8s 集群中调度，利用其自愈和扩展能力。
```json
{
  "apiVersion": "v1",
  "kind": "Service",
  "metadata": { "name": "user-center-api" },
  "spec": {
    "type": "Kubernetes",
    // 副本数等通用容器属性
    "replicas": 3,
    "image": "registry.corp/user-center:v2.0",
    "k8s_spec": {
      "cluster_ref": { "name": "k8s-prod-us" }, // Ref -> K8sCluster
      "namespace": "default",
      "workload_type": "Deployment", // Deployment / StatefulSet
      "service_type": "ClusterIP"
    },
    "env": [
      { 
        "name": "DB_PASSWORD", 
        "valueFrom": { "secretKeyRef": { "name": "db-pass", "key": "pwd" } } 
      }
    ]
  }
}
```
