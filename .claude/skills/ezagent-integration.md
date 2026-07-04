---
name: OneSystem for EZAgent42
description: OneSystem 迭代开发完整指南。包含平台现状、ResPool v2 集成需求、Allocation Kind 实现、容量管理、EventBus 扩展、CLI 扩展、Agent 认证、MCP Server 规划。OneSystem 开发团队的唯一参考。
---

# OneSystem for EZAgent42 — 迭代开发 Skill

> **适用对象**：OneSystem 开发团队
> **上下文**：ResPool v2 将 OneSystem 作为资源管理后端，EZAgent42 的 @creator/@monitor/@cleaner Agent 通过 `one` CLI 操作 OneSystem。本 Skill 包含 OneSystem 迭代开发需要关注的所有信息。
> **相关文档**：`docs/tldr/TLDR-respool-onesystem-impl.md`（实施需求）· `docs/tldr/TLDR-respool-v2.md`（ResPool v2 架构）· `docs/tldr/TLDR-respool-onesystem-v2.md`（集成架构）

---

## 一、OneSystem 平台现状

### 1.1 核心职能

OneSystem 是**混合基础设施统一管理平台**：

| 职能 | 说明 |
|------|------|
| 资源声明式管理 | KRM 风格 YAML 声明物理机、虚拟机、容器、密钥等 |
| 多租户隔离 | Namespace + RBAC（viewer/editor/admin/owner） |
| 密钥管理 | SOPS（Age/AWS KMS/GCP KMS）加密存储 |
| SSH 远程访问 | 密码/Teleport 证书双模式 |
| EventBus | 资源生命周期事件驱动外部系统同步 |
| 统一 CLI | `one` CLI 工具覆盖所有操作 |

### 1.2 技术栈

| 层 | 技术 |
|----|------|
| 语言 | Go 1.22+ |
| Web 框架 | Gin |
| 数据库 | PostgreSQL + GORM |
| 认证 | OneAuth (ORY Hydra + Kratos) → OAuth2/OIDC |
| 密钥 | SOPS (Age/AWS KMS/GCP KMS) |
| SSH | crypto/ssh + Teleport Certificate Bridge |
| 事件总线 | 内存 EventBus（可扩展至 NATS/Redis） |
| 容器 | Docker API |
| VM/LXC | Incus REST API |

### 1.3 环境变量

| 变量 | 必需 | 说明 |
|------|------|------|
| `SERVER_PORT` | 否 | 监听端口（默认 8080） |
| `SERVER_HOST` | 否 | 监听地址（默认 0.0.0.0） |
| `DB_HOST` / `DB_PORT` / `DB_USER` / `DB_PASSWORD` / `DB_NAME` | 是 | PostgreSQL 连接 |
| `ONEAUTH_BASE_URL` | 是 | OneAuth 认证服务地址 |
| `ONEAUTH_CLIENT_ID` / `ONEAUTH_CLIENT_SECRET` | 是 | OAuth2 客户端凭证 |
| `SOPS_AGE_KEY` / `SOPS_AGE_KEY_FILE` | 否 | SOPS 加密密钥 |
| `TELEPORT_AUTH_SERVER` / `TELEPORT_BOT_IDENTITY_FILE` / `TELEPORT_PROXY_ADDR` | 否 | Teleport 配置 |

---

## 二、当前资源模型

### 2.1 KRM 通用结构

```yaml
apiVersion: v1
kind: <PascalCase Kind>
metadata:
  name: <string>           # 同 kind+namespace 下唯一
  namespace: <string>      # 所属 namespace
  owner: <string>          # 自动设为创建者
  labels:                  # 可选标签
    key: value
spec: { ... }              # 资源规格（因 Kind 而异）
status: { ... }            # 运行时状态（可选）
data: { ... }              # 仅 Secret 使用，SOPS 加密
```

**唯一键**：`kind + metadata.name + metadata.namespace`

### 2.2 已注册资源类型

| Kind (body) | Resource (URL) | CLI 别名 | 用途 |
|-------------|---------------|----------|------|
| `Secret` | `secrets` | `secret`, `sec` | SSH 密码、凭证，SOPS 加密 |
| `VM` | `vms` | `vm` | 虚拟机 |
| `Container` | `containers` | `container` | Docker 容器 |
| `Machine` | `machines` | `machine`, `mach` | 通用节点 |
| `BareMetalServer` | `baremetalservers` | `bms` | 物理服务器 |
| `Config` | `configs` | `config`, `cfg` | 配置项 |
| `IncusInstance` | `incusinstances` | `incusinstance` | Incus LXC/VM |
| `ECS` | `ecs` | — | 云主机 |
| `Allocation` | `allocations` | `alloc` | 资源分配（ResPool v2） |
| `User` | `users` | `user` | 用户 |

### 2.3 各 Kind 的 YAML 格式

#### Secret

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: db-credentials
  labels: { env: production }
stringData:
  username: admin
  password: super-secret-password
  database_url: postgresql://...
```

#### BareMetalServer / Machine

```yaml
apiVersion: v1
kind: BareMetalServer
metadata:
  name: server-01
  labels: { zone: dmz }
spec:
  hostname: 192.168.1.100
  sshPort: 22
  user: root
  auth:
    secretRef: my-ssh-secret    # 引用 Secret
```

#### ECS

```yaml
apiVersion: v1
kind: ECS
metadata:
  name: web-server-01
  labels: { env: prod, role: web }
spec:
  provider: aliyun      # aliyun | aws | volcengine | ctyun
  region: cn-hangzhou
  instance_id: i-xxxxx
  public_ip: 1.2.3.4
  private_ip: 10.0.0.5
  access:
    ssh_port: 22
    ssh_user: root
    auth_secret_ref: { name: my-ssh-key }
```

#### Container

```yaml
apiVersion: v1
kind: Container
metadata:
  name: my-container
  labels: { node: server-01 }
spec:
  image: ubuntu:22.04
  cpu: 2
  memory: 4096
status:
  sshPort: "2222"    # SSH 端口（one ssh 使用）
```

#### User

```yaml
apiVersion: v1
kind: User
metadata:
  name: alice
  labels: { department: engineering }
spec:
  email: alice@example.com
  oneauth_id: <uuid>
  role: user          # user | admin
  status: active      # active | disabled
```

---

## 三、当前 REST API

**Base URL**: `https://api.h2os.cloud/api/v1`

### 3.1 认证

```
Authorization: Bearer <access_token>
```

Token 通过 OneAuth OAuth2 流程获取。

### 3.2 Auth 接口（公开）

| Method | Path | 说明 |
|--------|------|------|
| `POST` | `/api/v1/auth/login-native` | 原生登录 |
| `POST` | `/api/v1/auth/refresh` | 刷新 Token |
| `POST` | `/api/v1/auth/logout` | 登出 |
| `GET` | `/api/v1/auth/me` | 当前用户信息 |

### 3.3 Resource CRUD（需认证）

| Method | Path | 说明 |
|--------|------|------|
| `POST` | `/api/v1/{resource}` | 创建资源 |
| `GET` | `/api/v1/{resource}` | 列出资源（`?page=&size=&fields=`） |
| `GET` | `/api/v1/{resource}/{name}` | 获取单个 |
| `PUT` | `/api/v1/{resource}/{name}` | 更新资源 |
| `DELETE` | `/api/v1/{resource}/{name}` | 删除资源 |
| `POST` | `/api/v1/{resource}/{name}/move` | 跨 NS 转移 |
| `POST` | `/api/v1/resources/search` | OneQL 搜索 |

### 3.4 Namespace 接口（需认证）

| Method | Path | 说明 |
|--------|------|------|
| `POST` | `/api/v1/namespaces` | 创建 NS |
| `GET` | `/api/v1/namespaces` | 列出可见 NS |
| `GET` | `/api/v1/namespaces/{name}` | NS 详情 |
| `POST` | `/api/v1/namespaces/{name}/members` | 添加成员 |
| `DELETE` | `/api/v1/namespaces/{name}/members/{userId}` | 移除成员 |
| `DELETE` | `/api/v1/namespaces/{name}` | 删除 NS |

### 3.5 SSH 证书（需认证，Teleport）

| Method | Path | 说明 |
|--------|------|------|
| `POST` | `/api/v1/ssh/cert` | 请求 SSH 证书 |
| `GET` | `/api/v1/ssh/health` | 证书服务健康检查 |

请求体：`{"node": "my-server", "logins": ["root"], "ttl": "8h"}`
返回：`{"cert": "<base64>", "private_key": "<base64>", "username": "...", "expires_at": "..."}`

### 3.6 Secret 工具（需认证）

| Method | Path | 说明 |
|--------|------|------|
| `POST` | `/api/v1/secrets/encrypt` | SOPS 加密 |
| `POST` | `/api/v1/secrets/decrypt` | SOPS 解密 |
| `POST` | `/api/v1/secrets/generate-password` | 生成随机密码 |
| `POST` | `/api/v1/secrets/generate-keypair` | 生成 SSH 密钥对 |

### 3.7 Namespace RBAC

| 角色 | 读 | 写 | 删除 | 管理成员 | 删除 NS |
|------|----|----|------|----------|---------|
| `viewer` | OK | - | - | - | - |
| `editor` | OK | OK | - | - | - |
| `admin` | OK | OK | OK | OK | - |
| `owner` | OK | OK | OK | OK | OK |

每个用户默认有个人 Namespace：`user-<username>`。

---

## 四、当前 EventBus

| 事件 | 触发时机 | Payload |
|------|----------|---------|
| `resource.created` | 资源创建后 | `*models.Resource` |
| `resource.updated` | 资源更新后 | `*models.Resource` |
| `resource.deleted` | 资源删除后 | `*models.Resource` |
| `namespace.member_added` | 成员加入 NS | `{namespace, user_id, role}` |
| `namespace.member_removed` | 成员移除 NS | `{namespace, user_id}` |

已注册适配器：

| 适配器 | 订阅事件 | 动作 |
|--------|----------|------|
| `TeleportAdapter` | `namespace.member_added/removed` | 同步 Teleport Role |
| `IncusAdapter` | `resource.created/updated/deleted` | 同步 Incus Project |

---

## 五、当前 `one` CLI 完整参考

### 5.1 认证

```bash
one login                              # OAuth2 浏览器流
one login -u user -p pass              # Native 登录（CI/自动化）
one login -u admin -p pass \
  --oneauth-url https://one-auth.h2os.cloud \
  --server https://api.onesystem.example.com
one logout                             # 登出
one whoami [-v]                        # 查看身份
```

Token 写入 `~/.one/config`，后续命令自动使用。

### 5.2 上下文管理

```bash
one config view                        # 查看配置（token 已脱敏）
one config get-contexts                # 列出所有上下文
one config use-context <name>          # 切换上下文
one config set-context [name] \
  --server <url> --oneauth-url <url> --user <name>
```

### 5.3 资源 CRUD

```bash
one apply -f <file|glob|dir> [-n <ns>]        # 创建/更新
one get <type> [name] [-o json|yaml] [-q query] # 查询
one delete <type> <name>                        # 删除
one delete -f <file>                            # 从文件删除
one edit <type> <name>                          # 交互编辑
one edit -f <file>                              # 编辑本地文件
one patch <type> <name> --set k=v               # 更新字段
one patch -f <file> --set k=v                   # 本地文件模式
one label <type> <name> k=v [--overwrite]       # 设置标签
one label <type> <name> k-                      # 删除标签
one move <type> <name> --to <ns> [--from <ns>]  # 跨 NS 移动
```

`-n` flag 优先级：`-n` > YAML `metadata.namespace` > config active namespace

### 5.4 OneQL 查询语法

空格分隔的过滤条件：

| 类型 | 语法 |
|------|------|
| 元数据 | `owner:alice`, `name:my-secret` |
| 标签 | `label.env:prod`, `label.respool.phase:active` |
| Spec 字段 | `spec.cpu:4`, `spec.memory>=8` |
| Spec 嵌套字段 | `spec.pricing.unit_price<=10`, `spec.capacity.available>=4` |

操作符：`:` (等于) `!=` `>` `>=` `<` `<=` `~` (包含)

嵌套字段支持任意深度（如 `spec.pricing.unit_price` → PostgreSQL `spec->'pricing'->>'unit_price'`），数值自动 `::numeric` 转换。

```bash
one get bms -q "label.env:demo"
one get secret -q "type:ssh-password owner:me"
one get ecs -q "spec.cpu>=2 spec.memory>4"
one get bms -q "spec.pricing.unit_price<=10 spec.capacity.available>=4"
one get alloc -q "label.respool.consumer:alice label.respool.phase:active"
one get "*" -q "label.role:worker"
```

### 5.5 Namespace

```bash
one ns create <name>
one ns list
one ns get <name>
one ns delete <name>
one ns add-member <ns> <user-id> [--role viewer|editor|admin]
one ns remove-member <ns> <user-id>
one ns use <name>                      # 切换活跃 NS
```

### 5.6 SSH

```bash
one ssh [type] <name>                  # 密码认证（自动探测类型）
one ssh --teleport <name>             # Teleport 证书
one ssh --expose-fs <name>            # 反向 SSHFS 隧道
one ssh --expose-fs --local-dir /data --remote-port 22033 <name>
```

认证模式：默认从 `spec.auth.secretRef` 读密码；`--teleport` 通过 OneAuth 获取 SSH 证书。

### 5.7 Secret 工具

```bash
one secret gen-key [-o file]           # 生成 Age 密钥对（默认 ~/.sops/age/keys.txt）
one secret encrypt <plaintext>         # 加密字符串
one secret decrypt <ciphertext>        # 解密字符串
one secret encrypt-file <file> [-i]    # 加密 YAML 文件
one secret decrypt-file <file> [-i]    # 解密 YAML 文件
```

### 5.8 Allocation 管理 (`one alloc`)

```bash
# 创建分配（自动复制资源 pricing、原子扣减 capacity）
one alloc create \
  --resource bms/gpu-farm-01 \      # kind/name（别名自动解析为 PascalCase Kind）
  --amount 4 --unit A100-hour \
  --duration 2h \
  --consumer alice \
  --purpose "LLM training"

# 列表
one alloc list                              # 全部
one alloc list --phase active               # 按阶段
one alloc list --consumer alice             # 按消费者

# 详情
one alloc get alloc-xxx

# 更新用量（Agent 定期调用）
one alloc usage alloc-xxx --amount 2.5

# 释放（服务端自动恢复 capacity + 计算 invoice）
one alloc release alloc-xxx --reason completed

# 审批（pending → active，同时扣减 capacity）
one alloc approve alloc-xxx

# 结算
one alloc settle alloc-xxx

# 争议
one alloc dispute alloc-xxx --reason "overcharged"
```

**状态机**：`pending → active → released → settled ⇌ disputed`（不可跳跃/回退）

**结算公式**：
- `per_unit`: `invoice_amount = usage_reported × unit_price`
- `fixed`: `invoice_amount = unit_price`

**配额检查**：创建 Allocation 时服务端自动查询 `Config/respool-quota-{consumer}`，超过 `max_active_allocations` 返回 403。

---

## 六、ResPool v2 集成背景

### 6.1 ResPool v2 是什么

ResPool v2 不再是 Socialware 服务，而是一个**对话式 Skill 模板 + Agent 孵化器**。用户执行 `install /respool`，系统创建一个 Room 并孵化三个专职 Agent：

| Agent | 职责 | 加载工具 |
|-------|------|---------|
| @creator | 理解用户意图 → 翻译为 one CLI → 执行 → 回报 | onesystem cli + AWS MCP + ubuntu skill |
| @monitor | 持续监控资源状态，响应查询，触发告警 | onesystem cli |
| @cleaner | 释放资源、清理过期分配、执行清理策略 | onesystem cli |

### 6.2 三层用户体系

```
Tier 1: Socialware Developer — 定义 /respool 模板，声明 Role/Arena/Commitment/Flow
Tier 2: Socialware User — 执行 install /respool，对话配置，完成 OAuth2 认证
Tier 3: End User — 直接对话 @creator 请求资源，完全不感知底层基础设施
```

### 6.3 核心洞察

**Agent 本身就是 Adapter**。Agent 加载 onesystem cli skill 后，自然知道如何操作 OneSystem。不需要额外的中间层。

### 6.4 Agent 与 OneSystem 的交互映射

#### @creator

| 用户意图 | one CLI 命令 |
|---------|-------------|
| 创建 ECS | `one apply -f ecs.yaml -n {ns}` |
| 查询可用机器 | `one get machines` / `one search bms "spec.cpu>=4"` |
| 申请 SSH | `one ssh {name} --teleport` |
| 查看详情 | `one get ecs {name} -o json` |
| 打标签 | `one label ecs {name} env=prod` |
| 跨 NS 转移 | `one move ecs {name} --to {ns}` |
| 创建 Allocation | `one alloc create --resource bms/gpu-01 --amount 4 --unit A100-hour` |

#### @monitor

| 任务 | one CLI 命令 |
|------|-------------|
| 启动盘点 | `one get machines` / `one get ecs` / `one get vms` |
| 状态刷新 | `one get {kind} {name}` |
| 容量检查 | `one get bms` + spec.capacity 字段 |
| 活跃分配查询 | `one alloc list --phase active` |
| 异常检测 | `one get {kind} -o json` → 解析 status.phase |

#### @cleaner

| 任务 | one CLI 命令 |
|------|-------------|
| 删除资源 | `one delete ecs {name}` |
| 释放 Allocation | `one alloc release alloc-xxx --reason completed` |
| 过期检测 | `one alloc list --phase active` → 检查 lease.end |
| 批量清理 | `one delete ecs --label env=temp` |

### 6.5 Token 管理

@creator 复用 `one` CLI 本地 Token 机制（`~/.one/token`），避免循环依赖：

- **同机场景**：Tier 2 用户 `one login` → @creator 共享 `~/.one/token`
- **远程场景**：/respool 提供 `login_url` → Tier 2 一次性认证 → Token 注入远程节点

不依赖 Room CRDT 存 Token、不依赖 OneSystem Secret、不依赖 SOPS。

---

## 七、新增实施项（10 项变更）

### 优先级定义

```
P0 = 必须（阻塞 ResPool v2 核心流程）
P1 = 重要（阻塞完整体验）
P2 = 增强（提升效率，可延后）
```

| 编号 | 变更项 | 优先级 | 类型 | 状态 |
|------|--------|--------|------|------|
| OS-01 | 新增 `Allocation` Kind | P0 | 数据模型 | ✅ 完成 |
| OS-02 | 资源 spec 扩展（pricing + capacity） | P0 | 数据模型 | ✅ 完成 |
| OS-03 | Allocation EventBus 事件 | P1 | EventBus | ✅ 完成 |
| OS-04 | 配额策略 Config + 服务端强制检查 | P1 | 数据模型 | ✅ 完成 |
| OS-05 | OneQL 嵌套字段查询支持 | P1 | 查询引擎 | ✅ 完成 |
| OS-06 | CLI `one alloc` 子命令（8 个子命令） | P1 | CLI | ✅ 完成 |
| OS-07 | 容量自动更新（事务原子操作） | P0 | 业务逻辑 | ✅ 完成 |
| OS-08 | 结算计算（release 时自动计算） | P2 | API | ✅ 完成 |
| OS-09 | Agent 专用认证流程 | P2 | 认证 | ⏳ 延后 |
| OS-10 | MCP Server | P2 | 新组件 | ⏳ 延后 |

---

### OS-01: 新增 Allocation Kind（P0）

追踪"谁在使用什么资源、多少量、多长时间、什么价格"。

#### Schema

```yaml
apiVersion: v1
kind: Allocation
metadata:
  name: alloc-{UUIDv7-short}
  namespace: string               # Consumer 的 namespace
  owner: string                   # 创建者
  labels:
    respool.resource-kind: string  # BareMetalServer/VM/ECS/...
    respool.resource-name: string
    respool.provider: string
    respool.consumer: string
    respool.phase: string          # 快速 OneQL 过滤
spec:
  resource_ref:
    kind: string                  # [MUST]
    name: string                  # [MUST]
    namespace: string             # [MUST]
  amount:
    value: number                 # [MUST] > 0
    unit: string                  # [MUST] A100-hour, person-hour, GB, ...
  lease:
    start: string                 # [MUST] RFC 3339
    end: string | null            # [MAY] null = 手动释放
  pricing:
    model: string                 # [MUST] fixed | per_unit | tiered | negotiated
    unit_price: number            # [MUST] >= 0，创建时锁定
    currency: string              # [MUST] USDT | CNY | USD
    unit: string                  # [MUST]
  purpose: string                 # [MAY]
  require_manual_confirm: boolean # [MAY] 默认 false
status:
  phase: string                   # [MUST] 见状态机
  usage_reported: number          # [MAY] 累计用量
  usage_unit: string              # [MAY]
  invoice_amount: number | null   # [MAY] 结算金额
  invoice_currency: string | null # [MAY]
  released_at: string | null      # [MAY]
  settled_at: string | null       # [MAY]
  release_reason: string | null   # [MAY] completed | cancelled | timeout | exhausted
```

#### 状态机

```
pending ──[确认]──► active
active ──[释放/耗尽/到期]──► released
released ──[结算完成]──► settled
settled ──[争议]──► disputed
disputed ──[解决]──► settled
```

**不可回退**。

#### 注册

| Kind | Resource | CLI 别名 |
|------|----------|----------|
| `Allocation` | `allocations` | `alloc` |

#### 验证规则

- `spec.resource_ref` 引用的资源必须存在
- `spec.amount.value` > 0
- `spec.pricing.unit_price` >= 0
- `spec.lease.start` 不早于 now - 5min
- 如果 `spec.lease.end` 存在，`end` > `start`
- `status.phase` 只能按状态机方向转换
- 创建时自动 `status.phase = active`（或 `pending` 如果 `require_manual_confirm = true`）

---

### OS-02: 资源 spec 扩展（P0）

在 BareMetalServer / VM / ECS / Container / IncusInstance 的 spec 中新增：

```yaml
spec:
  # ... 现有字段不变 ...
  pricing:                          # [MAY] 不填 = 不参与 ResPool
    model: string                   # fixed | per_unit | tiered | negotiated
    unit_price: number
    currency: string
    unit: string                    # A100-hour, vCPU-hour, ...
    negotiable: boolean             # 默认 false
  capacity:                         # [MAY] 不填 = 不追踪容量
    total: number
    available: number               # 初始 = total，随 Allocation 自动更新
    unit: string
  availability:                     # [MAY]
    schedule: string | null         # "24/7" | "weekdays-9-18" | cron | null
    lead_time: string | null        # "0" | "30m" | "2h" | null
  require_manual_confirm: boolean   # [MAY] 默认 false
```

**兼容性**：所有新字段可选，不影响现有资源。没有 `pricing` 的资源不出现在 ResPool 搜索中。

---

### OS-03: Allocation EventBus 事件（P1）

| 事件 | 触发时机 | Payload |
|------|---------|---------|
| `allocation.created` | 创建后 | `*models.Resource` |
| `allocation.activated` | pending → active | + `previous_phase` |
| `allocation.released` | active → released | + `release_reason` |
| `allocation.settled` | released → settled | + `invoice_amount` |
| `allocation.disputed` | settled → disputed | `*models.Resource` |
| `allocation.usage_updated` | usage_reported 变化 | + `previous_usage` + `current_usage` |

实现：复用现有 EventBus，在 Allocation CRUD handler 中按 phase 变化发事件。

---

### OS-04: 配额策略 Config 模板（P1）

```yaml
apiVersion: v1
kind: Config
metadata:
  name: respool-quota-{entity}
  namespace: {target-namespace}
  labels:
    respool.type: quota
    respool.entity: {entity-id}
spec:
  max_active_allocations: number
  max_total_amount:
    compute: { value: number, unit: string }
    storage: { value: number, unit: string }
  max_budget_per_day:
    amount: number
    currency: string
  allowed_resource_kinds:
    - BareMetalServer
    - ECS
    - VM
```

查询：`one get configs -n {ns} --label respool.type=quota,respool.entity={user}`

---

### OS-05: OneQL 嵌套字段查询（P1）

需要支持：

```bash
one search bms "spec.pricing.model:per_unit spec.capacity.available>=4"
one search alloc "label.respool.consumer:alice label.respool.phase:active"
one search alloc "spec.lease.end<=2026-03-06T11:00:00Z label.respool.phase:active"
```

最小要求：
- [MUST] `spec.pricing.*` 和 `spec.capacity.*` 嵌套字段的 `:`, `>=`, `<=` 操作
- [MUST] `label.respool.*` 前缀查询
- [SHOULD] `spec.lease.end` 时间比较
- [MAY] `--sort` 参数

---

### OS-06: CLI `one alloc` 子命令（P1）✅ 已实现

8 个子命令，详见上方 §5.8。

实现文件：`cmd/one/commands/alloc.go`

关键实现细节：
- `create` 调用 `resolveResource` + `models.ResourceToKind` 将 CLI 别名（如 `bms`）解析为 PascalCase Kind（如 `BareMetalServer`）
- `create` 自动 GET 目标资源的 `spec.pricing` 并复制到 Allocation body
- `list` 通过 `SearchResources` + OneQL 标签过滤实现 `--phase` 和 `--consumer`
- `usage/release/approve/settle/dispute` 底层都是 GET + merge + PUT 操作
- 所有子命令使用 `loadAllocCtx()` 统一加载 config + token + active namespace

---

### OS-07: 容量自动更新（P0）

```
Allocation 激活（phase → active）:
  resource.spec.capacity.available -= allocation.spec.amount.value
  如果 available < 0 → 拒绝，返回 409 Conflict

Allocation 释放（phase → released）:
  resource.spec.capacity.available += allocation.spec.amount.value
  如果 available > total → 修正为 total
```

实现要点：
- [MUST] Create handler 先检查 `capacity.available >= amount`
- [MUST] **数据库事务**保证 Allocation 创建与 capacity 扣减原子性
- [MUST] PATCH handler 中 phase → released 时恢复 capacity
- [SHOULD] 发出 `resource.updated` EventBus 事件

---

### OS-08: 结算计算（P2）

Allocation release 时自动计算：

```go
func calculateInvoice(alloc *models.Resource) float64 {
    pricing := alloc.Spec["pricing"]
    usage := alloc.Status["usage_reported"]
    switch pricing["model"] {
    case "per_unit":
        return usage * pricing["unit_price"]
    case "fixed":
        return pricing["unit_price"]
    default:
        return 0
    }
}
```

- [MUST] release 时自动写入 `status.invoice_amount` + `status.invoice_currency`
- [MAY] 预览 API: `POST /api/v1/allocations/{name}/calculate`

---

### OS-09: Agent 专用认证（P2）

三个方案按优先级实施：

| 阶段 | 方案 | 描述 |
|------|------|------|
| P0 | 方案 C: 共享 Token | @creator 同机运行，共享 `~/.one/token` |
| P1 | 方案 A: Device Auth Grant | RFC 8628，@creator 请求 device_code，用户在任意设备验证 |
| P2 | 方案 B: Service Account | 长期 API Token，scope 受限，适合自动化 |

Device Auth Grant 流程：
```
@creator → POST /oauth2/device/authorize → {device_code, user_code, verification_uri}
@creator → Room Message: "请访问 {url} 输入 {code}"
Tier 2 → 浏览器验证
@creator → 轮询 POST /oauth2/token → access_token
@creator → 存入 ~/.one/token
```

---

### OS-10: MCP Server（P2，远期）

为 AI Agent 提供结构化工具调用接口：

```yaml
tools:
  - onesystem_list_resources      # 列出资源
  - onesystem_get_resource        # 获取单个
  - onesystem_create_resource     # 创建资源
  - onesystem_create_allocation   # 创建分配
  - onesystem_update_usage        # 更新用量
  - onesystem_release_allocation  # 释放分配
  - onesystem_request_ssh_cert    # 申请 SSH 证书
  - onesystem_search              # OneQL 搜索
```

技术：Go 实现，stdio 或 HTTP+SSE 传输，内部调用 REST API。

---

## 八、实施路线图与状态

```
Phase 1（P0 — 核心流程）✅ 已完成:
  OS-01  Allocation Kind                    ✅
  OS-02  资源 spec 扩展                      ✅
  OS-07  容量自动更新（事务原子操作）            ✅

Phase 2（P1 — 完整体验）✅ 已完成:
  OS-03  Allocation EventBus（6 种事件）      ✅
  OS-04  配额策略 Config + 服务端强制检查       ✅
  OS-05  OneQL 嵌套查询（buildJSONBAccessor）  ✅
  OS-06  CLI one alloc（8 个子命令）           ✅
  OS-08  结算计算（release 时自动计算 invoice） ✅

Phase 3（P2 — 增强）⏳ 待实施:
  OS-09  Agent 认证（当前使用方案 C 共享 Token）
  OS-10  MCP Server
```

### 已验证的 E2E 测试

| 用例 | 结果 |
|------|------|
| 创建带 pricing/capacity 的 BMS → 查询 unit_price=8, available=8 | ✅ PASSED |
| 创建 Allocation amount=4 → capacity 扣减到 4 | ✅ PASSED |
| 容量不足时拒绝 (available=4, requested=8) → 409 | ✅ PASSED |
| 释放 Allocation → capacity 恢复到 8 | ✅ PASSED |
| Phase 状态机约束 (released → active) → 400 | ✅ PASSED |
| `one alloc create --resource bms/gpu-farm-01` → pricing 自动复制 | ✅ PASSED |
| OneQL `spec.pricing.unit_price<=10 spec.capacity.available>=4` | ✅ PASSED |
| EventBus allocation.created/released/settled 事件触发 | ✅ PASSED |
| 配额检查 max_active_allocations=1 → 403 | ✅ PASSED |
| 完整生命周期 create → usage → release → settle → dispute → settle | ✅ PASSED |
| Invoice 计算 3.0 × 8 = 24 USDT | ✅ PASSED |

---

## 九、验收测试用例

### P0 验收

```
TC-OS-001: 创建带 pricing 的 BareMetalServer
  GIVEN  one login 成功
  WHEN   one apply -f bms-with-pricing.yaml（含 spec.pricing + spec.capacity）
  THEN   one get bms gpu-farm-01 → spec.pricing.unit_price == 8
         one get bms gpu-farm-01 → spec.capacity.available == 8

TC-OS-002: 创建 Allocation 并自动扣减容量
  GIVEN  bms gpu-farm-01: capacity.available == 8
  WHEN   one apply -f allocation.yaml（resource_ref=bms/gpu-farm-01, amount=4）
  THEN   one get alloc alloc-001 → status.phase == active
         one get bms gpu-farm-01 → spec.capacity.available == 4

TC-OS-003: 容量不足时拒绝
  GIVEN  bms gpu-farm-01: capacity.available == 4
  WHEN   one apply -f allocation-8.yaml（amount=8）
  THEN   返回 409: "insufficient capacity: available=4, requested=8"

TC-OS-004: 释放 Allocation 恢复容量
  GIVEN  alloc-001: active, amount=4
  WHEN   PATCH status.phase=released
  THEN   alloc-001 → phase == released
         bms gpu-farm-01 → capacity.available == 8

TC-OS-005: 状态机约束
  GIVEN  alloc-001: phase == released
  WHEN   PATCH phase=active
  THEN   返回 400: "invalid phase transition: released → active"
```

### P1 验收

```
TC-OS-010: one alloc create 子命令
  WHEN   one alloc create --resource bms/gpu-farm-01 --amount 4 --unit A100-hour --duration 2h
  THEN   Allocation 创建成功，pricing 自动从资源 spec 复制

TC-OS-011: OneQL 嵌套查询
  WHEN   one search bms "spec.pricing.unit_price<=10 spec.capacity.available>=4"
  THEN   返回匹配 BMS

TC-OS-012: EventBus 事件
  GIVEN  注册 allocation.created 监听
  WHEN   one alloc create ...
  THEN   收到事件，payload 含完整 Allocation

TC-OS-013: 配额检查
  GIVEN  respool-quota-alice: max_active_allocations=2, alice 已有 2 个 active
  WHEN   one alloc create --consumer alice
  THEN   返回 403: "quota exceeded"
```

---

## 十、开发注意事项

### 向后兼容

- 所有新增字段（pricing, capacity, availability）均为可选
- `Allocation` 是全新 Kind，不影响已有 Kind
- `one alloc` 是新增子命令，不修改现有命令

### 数据库

- [MUST] Allocation Kind 在 PostgreSQL 资源表中注册
- [MUST] 现有 spec JSON schema 支持新字段（JSON 列，无需 DDL）
- [SHOULD] 添加索引：`label.respool.phase`, `label.respool.consumer`

### 安全

- [MUST] Allocation RBAC 继承 Namespace 级别
- [MUST] capacity 更新在数据库事务内完成（防并发超卖）
- [MUST] phase 转换验证合法性（不可跳跃/回退）

### 接入模式演进

| 阶段 | 模式 | Agent 使用方式 |
|------|------|---------------|
| 现在 | `one` CLI | Agent 通过 Bash 运行 `one` 命令 |
| 近期 | REST API | Agent 直接构造 HTTP 请求 |
| 远期 | MCP Server | Agent 通过 MCP 工具调用 |

当前推荐 `one` CLI：skill 已完整覆盖，人类可读，方便审计，无需额外开发。
