# OneSystem Demo Day 测试指南

本目录包含用于 Demo Day 演示的测试资源和命令示例。

## 前置条件

```bash
# 确保服务运行
./bin/api-server

# 登录
./bin/one login -u <手机号> -p '<密码>'
```

---

## 1. 资源 CRUD 测试

### 1.1 创建资源 (Create)

```bash
# 创建 Secret（必须先创建，因为 Node 依赖它）
./bin/one apply -f demo/resources/secret-demo.yaml
./bin/one apply -f demo/resources/secret-ecs.yaml
./bin/one apply -f demo/resources/secret-db.yaml

# 创建 BareMetalServer
./bin/one apply -f demo/resources/node-demo.yaml

# 创建 ECS
./bin/one apply -f demo/resources/ecs-demo.yaml

# 创建 Database
./bin/one apply -f demo/resources/database-demo.yaml

# 批量创建（应用整个目录）
./bin/one apply -f demo/resources/
```

### 1.2 查询资源 (Read)

```bash
# 列出所有 Secret
./bin/one get secrets

# 列出所有 BareMetalServer
./bin/one get baremetalservers

# 列出所有 ECS
./bin/one get ecs

# 获取特定资源详情
./bin/one get secret demo-node-secret -o yaml
./bin/one get baremetalserver demo-node-01 -o yaml
./bin/one get ecs demo-ecs-web -o json
```

### 1.3 更新资源 (Update)

```bash
# 修改 YAML 文件后重新 apply
# 例如：修改 node-demo.yaml 中的 labels
./bin/one apply -f demo/resources/node-demo.yaml

# 使用 patch 更新特定字段
./bin/one patch baremetalserver demo-node-01 --patch '{"metadata":{"labels":{"status":"active"}}}'
```

### 1.4 删除资源 (Delete)

```bash
# 删除单个资源
./bin/one delete baremetalserver demo-node-01
./bin/one delete ecs demo-ecs-web
./bin/one delete secret demo-node-secret

# 删除多个资源
./bin/one delete secrets demo-node-secret demo-ecs-secret demo-db-secret
```

---

## 2. OneQL 查询测试

### 2.1 基础查询

```bash
# 查询所有 demo 环境的资源
./bin/one get "*" -q 'label.env:demo'

# 查询所有 Secret
./bin/one get Secret

# 查询特定名称
./bin/one get BareMetalServer demo-node-01
```

### 2.2 Label 过滤

```bash
# 按 label 过滤
./bin/one get "*" -q 'label.env:demo'
./bin/one get Secret -q 'label.type:ssh-password'
./bin/one get ECS -q 'label.provider:aliyun'

# 多条件查询
./bin/one get BareMetalServer -q 'label.env:demo label.role:compute'
```

### 2.3 复杂查询示例

```bash
# 查询所有数据库类型的 Secret
./bin/one get Secret -q 'label.type:database'

# 查询所有 web 角色的资源
./bin/one get "*" -q 'label.role:web'
```

---

## 3. Secret CRUD 测试

### 3.1 创建 Secret

```bash
# 从 YAML 创建
./bin/one apply -f demo/resources/secret-demo.yaml

# 直接创建（如果支持）
./bin/one create secret test-secret --from-literal=password=mypassword123
```

### 3.2 查看 Secret

```bash
# 列出所有 Secret
./bin/one get secret

# 查看特定 Secret（不显示敏感数据）
./bin/one get secret demo-node-secret

# 查看 Secret 详细信息（YAML 格式）
./bin/one get secret demo-node-secret -o yaml
```

### 3.3 Secret 安全验证

```bash
# 验证 Secret 数据是否正确加密存储
./bin/one get secret demo-node-secret -o json | jq '.data'
```

### 3.4 删除 Secret

```bash
./bin/one delete secret demo-node-secret
```

---

## 4. SSH 连接测试

> **测试节点**: `nvidia-arm64-node` (180.152.69.206)
> - 用户: nvidia
> - 密码: Secret `nvidia-node-secret`

### 4.1 前置准备

```bash
# 创建 Secret（先创建，Node 依赖它）
./bin/one apply -f demo/resources/nvidia-node-secret.yaml

# 创建 BareMetalServer 节点
./bin/one apply -f demo/resources/nvidia-arm64-node.yaml

# 验证资源创建成功
./bin/one get secret nvidia-node-secret
./bin/one get baremetalserver nvidia-arm64-node -o yaml
```

### 4.2 SSH 到 BareMetalServer（直连节点）

```bash
# SSH 到节点（自动从 Secret 获取密码）
./bin/one ssh BareMetalServer nvidia-arm64-node

# 进入后可执行任意命令，如：
# $ hostname
# $ uname -a
# $ docker ps
```

### 4.3 SSH + SSHFS 挂载本地目录到远程

**使用场景**：将本地开发目录暴露给远程服务器，方便在远程执行本地代码

```bash
# 暴露本地当前目录到远程（默认端口 22022）
./bin/one ssh BareMetalServer nvidia-arm64-node --expose-fs

# 指定暴露的本地目录
./bin/one ssh BareMetalServer nvidia-arm64-node --expose-fs --local-dir ~/projects

# 自定义远程监听端口
./bin/one ssh BareMetalServer nvidia-arm64-node --expose-fs --local-dir ~/projects --remote-port 9022
```

在远程服务器上挂载：

```bash
# 在远程服务器的 SSH 会话中执行
mkdir -p /mnt/local-dev
sshfs -p 22022 root@127.0.0.1:/ /mnt/local-dev
sshfs -p 22044 -o UserKnownHostsFile=/dev/null -o StrictHostKeyChecking=no root@127.0.0.1:/ /mnt/test-sshfs

sshfs -p 22022 -o UserKnownHostsFile=/dev/null -o StrictHostKeyChecking=no root@127.0.0.1:/ /mnt/test-sshfs

# 访问本地文件
ls /mnt/local-dev
cd /mnt/local-dev && ./run.sh

# 卸载
fusermount -u /mnt/local-dev
```

### 4.4 SSH 常见问题排查

```bash
# 检查节点是否配置正确
./bin/one get baremetalserver nvidia-arm64-node -o yaml

# 检查 Secret 是否存在
./bin/one get secret nvidia-node-secret

# 手动验证 SSH 连接
ssh nvidia@180.152.69.206
```

---

## 5. 完整 Demo 流程

按顺序执行以下命令进行完整演示：

```bash
# Step 1: 登录
./bin/one login -u demo-user -p '<password>'

# Step 2: 创建测试资源
./bin/one apply -f demo/resources/

# Step 3: 验证资源创建
./bin/one get secrets
./bin/one get baremetalservers
./bin/one get ecs

# Step 4: OneQL 查询演示
./bin/one get "*" -q 'label.env:demo'
./bin/one get Secret -q 'label.type:ssh-password'

# Step 5: 更新资源
./bin/one patch baremetalserver demo-node-01 --patch '{"metadata":{"labels":{"verified":"true"}}}'
./bin/one get baremetalserver demo-node-01 -o yaml

# Step 6: SSH 演示（使用真实节点）
./bin/one ssh nvidia-arm64-node

# Step 7: 清理测试资源
./bin/one delete -f demo/resources/

# Step 8: 登出
./bin/one logout
```

---

## 资源文件说明

| 文件 | 资源类型 | 用途 |
|------|----------|------|
| **nvidia-arm64-node.yaml** | BareMetalServer | 🔥 **真实远程节点** (180.152.69.206) |
| **nvidia-node-secret.yaml** | Secret | nvidia 节点 SSH 密码 |
| **container-demo.yaml** | Container | 🔥 远程容器（自动注入 Sidecar） |
| `node-demo.yaml` | BareMetalServer | 物理服务器/虚拟机节点（模拟） |
| `secret-demo.yaml` | Secret | Node SSH 密码（模拟） |
| `ecs-demo.yaml` | ECS | 云服务器实例（模拟） |
| `secret-ecs.yaml` | Secret | ECS SSH 密码 |
| `database-demo.yaml` | Database | 数据库实例 |
| `secret-db.yaml` | Secret | 数据库凭据 |


## Secret 加密说明

### 使用 stringData（推荐）

Secret 资源使用 `stringData` 字段存放**明文**密码，系统会自动加密：

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: my-secret
stringData:           # ← 明文密码
  password: "myRealPassword123"
```

**创建时系统自动加密**：
- `stringData` 会被加密后移动到 `data` 字段
- 使用 SOPS + Age 进行加密
- `stringData` 字段会被清除

### 加密验证

```bash
# 创建 Secret
./bin/one apply -f demo/resources/secret-demo.yaml

# 查看存储的数据（已加密）
./bin/one get secret demo-node-secret -o yaml
# data:
#   password: "ENC[SOPS,...]"   ← 已加密
```

### Secret 明文参考

| Secret 名称 | 字段 | 明文值 |
|-------------|------|--------|
| nvidia-node-secret | password | CHANGE_ME |
| demo-node-secret | password | demoPassword123 |
| demo-ecs-secret | password | ecsPassword@2026 |
| demo-db-secret | username | root |
| demo-db-secret | password | MySQL@2026! |

### 加密配置（服务端）

服务端需要配置 SOPS Age 密钥：

```bash
# 生成 Age 密钥
age-keygen -o ~/.sops/age/keys.txt

# 设置环境变量
export SOPS_AGE_KEY_FILE=~/.sops/age/keys.txt

# 启动 API 服务
./bin/api-server
```
