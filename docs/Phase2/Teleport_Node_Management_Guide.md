# Teleport Node 管理指南

> 本文档描述如何在生产环境中添加、管理和自动注册 Teleport Node。

---

## 一、手动添加 Node

### 1.1 生成 Join Token

📍 **Teleport Hub**

```bash
# 一次性 Token (默认 30 分钟有效)
sudo tctl tokens add --type=node

# 自定义有效期
sudo tctl tokens add --type=node --ttl=24h

# 查看当前 Token
sudo tctl tokens ls
```

### 1.2 部署 Node Agent

📍 **新服务器**

```bash
# 安装
curl https://goteleport.com/static/install.sh | bash -s 16.4.10

# 配置
cat <<'EOF' | sudo tee /etc/teleport.yaml
version: v3
teleport:
  nodename: <节点名称>
  data_dir: /var/lib/teleport
  proxy_server: teleport.h2os.cloud:13443
  auth_token: <Token>
  log:
    output: stderr
    severity: INFO

auth_service:
  enabled: false

proxy_service:
  enabled: false

ssh_service:
  enabled: true
  listen_addr: 0.0.0.0:3022
  labels:
    env: production
    location: <位置>
    os: <操作系统>
    role: <角色>
EOF

sudo systemctl enable teleport
sudo systemctl start teleport
```

### 1.3 验证

📍 **Teleport Hub**

```bash
sudo tctl nodes ls
```

---

## 二、自动注册方案

### 方案 A: 一键部署脚本

将以上步骤封装为脚本，由 OneSystem 在创建 Node 资源时自动执行。

📍 **OneSystem 自动化流程**

```
one apply -f node.yaml
    ↓
OneSystem Controller 检测到新 Node
    ↓
1. 调用 tctl tokens add --type=node (通过 tbot identity)
2. SSH 到目标服务器执行部署脚本
3. 更新 Node 资源 status.teleportRegistered = true
```

**部署脚本** (`scripts/teleport-node-setup.sh`):

```bash
#!/bin/bash
# Usage: ./teleport-node-setup.sh <nodename> <token> <proxy_server> <labels>
set -e

NODENAME="${1:?nodename required}"
TOKEN="${2:?token required}"
PROXY="${3:-teleport.h2os.cloud:13443}"
LABELS="${4:-env=production}"

# 安装 Teleport
if ! command -v teleport &> /dev/null; then
    curl -s https://goteleport.com/static/install.sh | bash -s 16.4.10
fi

# 生成 labels YAML
IFS=',' read -ra LABEL_ARRAY <<< "$LABELS"
LABELS_YAML=""
for label in "${LABEL_ARRAY[@]}"; do
    key="${label%%=*}"
    value="${label#*=}"
    LABELS_YAML+="    ${key}: ${value}\n"
done

# 写入配置
cat <<EOF | sudo tee /etc/teleport.yaml
version: v3
teleport:
  nodename: ${NODENAME}
  data_dir: /var/lib/teleport
  proxy_server: ${PROXY}
  auth_token: ${TOKEN}
  log:
    output: stderr
    severity: INFO

auth_service:
  enabled: false

proxy_service:
  enabled: false

ssh_service:
  enabled: true
  listen_addr: 0.0.0.0:3022
  labels:
$(echo -e "${LABELS_YAML}")
EOF

# 启动
sudo systemctl enable teleport
sudo systemctl restart teleport
echo "Teleport Node '${NODENAME}' deployed successfully."
```

**使用方式**:
```bash
# 手动执行
./teleport-node-setup.sh node-206 <token> teleport.h2os.cloud:13443 "env=test,location=shanghai"

# 由 OneSystem 远程执行 (通过现有 SSH 连接)
ssh root@180.152.69.206 'bash -s' < scripts/teleport-node-setup.sh node-206 <token>
```

### 方案 B: OneSystem Controller 自动注册

在 OneSystem 中，当用户创建 `Node` 资源时，Controller 自动完成 Teleport 注册：

```yaml
# one apply 示例
apiVersion: v1
kind: Node
metadata:
  name: node-206
  labels:
    env: test
    location: shanghai
spec:
  hostname: 180.152.69.206
  sshPort: 22
  user: root
  auth:
    secretRef: node-206-secret
  teleport:
    enabled: true          # 启用自动注册
    labels:
      role: compute
      gpu: true
```

Controller 工作流程：
```
Node 资源创建 (teleport.enabled: true)
    ↓
TeleportController.Reconcile()
    ↓
1. 通过 tbot identity 调用 tctl tokens add
2. 通过 SSH 连接到目标服务器 (使用 spec.auth)
3. 上传并执行 teleport-node-setup.sh
4. 更新 Node status:
   status:
     teleport:
       registered: true
       nodeName: node-206
       joinedAt: "2026-02-10T14:00:00Z"
```

---

## 三、Node 管理操作

### 查看所有节点

```bash
# CLI
sudo tctl nodes ls

# Web UI
# https://teleport.h2os.cloud:13443 → Servers
```

### 移除节点

```bash
# 在 Hub 上移除注册
sudo tctl nodes rm <node-id>

# 在目标服务器上停止 Agent
sudo systemctl stop teleport
sudo systemctl disable teleport
sudo rm -rf /var/lib/teleport
```

### 更新节点标签

📍 **目标服务器**

修改 `/etc/teleport.yaml` 中的 `labels` 部分，然后：
```bash
sudo systemctl restart teleport
```

### 查看节点详情

```bash
sudo tctl get nodes/<nodename> --format=yaml
```

---

## 四、基于标签的访问控制

### 创建 Role (限制访问范围)

📍 **Teleport Hub**

```bash
cat <<'EOF' | sudo tctl create -f
kind: role
version: v7
metadata:
  name: developer
spec:
  allow:
    logins: [ubuntu, developer]
    node_labels:
      env: ["test", "staging"]
      role: ["compute"]
  deny:
    node_labels:
      env: ["production"]
EOF
```

### 分配 Role 给用户

```bash
sudo tctl users update <username> --set-roles=developer,access
```

---

## 五、端口使用说明

### Hub 侧端口 (需入站开放)

| 端口 | 用途 | 必需 |
|------|------|------|
| 13443 | Web UI + Proxy (替代 443) | ✅ |
| 3024 | Reverse Tunnel (Node 反连) | ✅ |
| 3025 | Auth gRPC API | 内部 |
| 3022 | SSH (Hub 自身作为 Node) | 可选 |

### Node 侧端口 (无需入站开放)

Node Agent 通过 **outbound** 连接到 Hub 的 3024 端口建立反向隧道。
所有 SSH 流量通过该隧道传输，Node 不需要开放任何入站端口。

```
Node Agent → (outbound TCP) → Hub:13443 → 反向隧道建立
Client → Hub:13443 → 反向隧道 → Node Agent → Node SSH
```

这对于**电信宽带封锁入站端口**的场景非常适合。
