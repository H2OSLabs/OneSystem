 # Phase 2: 多用户访问控制系统设计

## 目标
实现安全的多用户共享资源访问（如 ECS、物理服务器等）。允许不同用户使用各自独立的凭据访问同一个资源，且配置互不干扰。

## 当前局限
- **单一所有者**: 资源只有唯一的 `metadata.owner`。
- **共享 Secret**: 凭据直接嵌入在 `spec.auth.secretRef` 中，强制所有用户共享同一个 Secret（不安全）。
- **竞争条件**: `one apply` 会覆盖全局资源状态，导致多人尝试设置各自凭据时发生冲突。

## 提议方案：AccessBinding（访问绑定）模型

核心思想是将 **资源定义**（是什么）与 **访问凭据**（我如何连接）解耦。

### 1. 新增资源类型：`AccessBinding`

引入一种新的资源类型 `AccessBinding`，用于关联 用户、目标资源 和 Secret。

```yaml
apiVersion: v1
kind: AccessBinding
metadata:
  name: user-a-access-node-01
  owner: user-a-id       # 归属于该用户
spec:
  # 目标资源
  resource:
    kind: BareMetalServer
    name: demo-node-01   # 共享的资源名称
  
  # 连接凭据（用户私有）
  auth:
    user: ubuntu         # OS 登录用户名（可选覆盖）
    secretRef: user-a-ssh-key  # 用户私有的 Secret
```

### 2. 逻辑变更

#### 资源定义（共享层）
共享资源（如 BareMetalServer）的 `spec` 仅定义基础设施属性，**省略** `auth` 部分（或将其作为管理员默认/后备凭据）。

```yaml
kind: BareMetalServer
metadata:
  name: demo-node-01
  owner: admin
spec:
  hostname: 192.168.1.10
  sshPort: 22
  # auth: (可选 - 作为管理员默认值)
```

#### CLI (`one ssh`) 逻辑升级
执行 `one ssh <resource>` 命令时，将执行以下查找层级：

1. **解析资源**: 找到目标资源 `demo-node-01`。
2. **查找绑定**: 查询满足以下条件的 `AccessBinding`：
   - `spec.resource.name` == `demo-node-01`
   - `metadata.owner` == `current_user_id` (当前用户)
3. **确定凭据**:
   - **如果找到 Binding**: 使用 Binding 中的 `spec.auth`。
   - **如果未找到**: 回退使用 `resource.spec.auth` (如果用户有权读取)。
4. **连接**: 使用确定的凭据建立 SSH/Database 连接。

### 3. CLI 辅助命令

为了简化创建流程，引入 `bind` 命令：

```bash
# 将我的 Secret 绑定到一个共享资源
one bind ssh <resource-name> --secret <my-secret> --user <os-user>
```

## 数据库 Schema 变更

如果使用通用的 DocumentDB 模型，则不需要核心 Schema 变更。`AccessBinding` 只是另一种 `kind` 的资源。
建议在 `spec.resource.name` 上建立索引，并增加 Validation Webhook 以确保数据完整性。

## 实施路线图 (Roadmap)

1. **定义 AccessBinding 模型**: 创建 Go 结构体和 API Handler。
2. **更新 SSH/Connect Drivers**: 修改 `pkg/drivers/*`，使其支持接受注入的凭据，而不是直接读取资源 Spec。
3. **更新 CLI 逻辑**: 在 `cmd/one/commands/ssh.go` 中实现 Binding 查找策略。
4. **实现 `one bind`**: 添加便捷命令。
