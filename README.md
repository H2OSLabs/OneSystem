# OneSystem

**统一资源管理与服务编排平台**

OneSystem 是一个现代化的资源管理平台，提供统一接口管理各类基础设施资源、平台服务和业务应用。采用 Kubernetes Resource Model (KRM) 风格的 API 设计，支持声明式资源管理与多云编排。

---

## 功能阶段

### Phase 1 (MVP) ✅

- **DocumentDB** — PostgreSQL JSONB 灵活资源存储
- **RESTful API** — 完整资源 CRUD + OneQL 查询
- **Secret Manager** — SOPS/Age 加密敏感数据管理
- **OneAuth 集成** — OAuth2/OIDC 统一认证（UUID 身份体系）
- **CLI (`one`)** — 功能完整的命令行工具
- **Event Bus** — 内存事件总线（可扩展至 NATS）

### Phase 2 ✅

- **Namespace RBAC** — 资源隔离 + 三级权限（viewer/editor/admin）
- **Cloud Drivers** — 阿里云、火山引擎、Incus 私有云、天翼云（Stub）
- **Teleport 兼容线路** — Certificate Bridge + 角色自动同步（历史方案，可与新 SSH CA 线路共存）
- **AccessBinding** — 细粒度 SSH 访问规则（跨 namespace label 匹配）
- **TUI** — Bubbletea 终端界面（`one ui`）
- **SSHFS** — 反向隧道本地文件系统映射

### Phase 3 ✅

- **step-ca SSH CA** — 基于开源 step-ca 的用户证书、Host 证书签发与标准 SSH 22 端口直连
- **OneSystem Agent** — 节点注册、心跳、任务轮询、远程命令、自动创建 OS 用户与会话上传
- **SSHCA Adapter** — 通过 `sshca=true` 标签接入节点，使用 AuthorizedPrincipalsCommand 动态校验 RBAC
- **会话审计** — 采集并上传 SSH 会话记录，为远程操作提供审计闭环
- **OneAPI Driver** — AIUser / AIToken / AIConfig 资源化管理、渠道发现、配额同步和批量 token 分配
- **Console / Admin Dashboard** — 管理后台、资源视图、AI 资源运营能力

---

## 目录结构

```
OneSystem/
├── cmd/
│   ├── api-server/
│   │   └── main.go                  # API Server 入口：初始化 DB、驱动、EventBus、路由
│   ├── agent/
│   │   └── main.go                  # OneSystem Agent 入口：节点注册、心跳、任务、会话上传
│   └── one/
│       ├── main.go                  # CLI 入口：注册所有子命令
│       └── commands/
│           ├── helpers.go           # resolveResource()：统一 kind 别名解析
│           ├── apply.go             # one apply -f <file> [-n <ns>]
│           ├── get.go               # one get <type> [name] [-q OneQL] [-o yaml]
│           ├── delete.go            # one delete <type> <name>
│           ├── edit.go              # one edit <type> <name>（编辑器内编辑）
│           ├── patch.go             # one patch <type> <name> <json>
│           ├── label.go             # one label <type> <name> key=val
│           ├── move.go              # one move <type> <name> --to <ns>
│           ├── namespace.go         # one ns create/list/get/delete/add-member/...
│           ├── ssh.go               # one ssh [type] <name> [--cert|--teleport] [--expose-fs]
│           ├── agent.go             # one agent token/exec/list
│           ├── secret.go            # one secret create/encrypt/decrypt
│           ├── login.go             # one login（OAuth2 浏览器 / native）
│           ├── logout.go            # one logout
│           ├── whoami.go            # one whoami
│           ├── config.go            # one config view/set-context/use-context
│           └── ui.go                # one ui（TUI 入口）
│
├── pkg/
│   ├── auth/
│   │   ├── client.go                # OneAuth HTTP 客户端：VerifyToken、NativeLogin、Refresh
│   │   └── pkce.go                  # OAuth2 PKCE 工具函数
│   │
│   ├── middleware/
│   │   └── auth.go                  # RequireAuth：验证 Token → 注入 user(username) /
│   │                                #   user_id(OneAuth UUID) / user_role 到 gin.Context
│   │                                # ensureUserExists：JIT 创建 User 资源（存 UUID、email、phone）
│   │
│   ├── models/
│   │   ├── resource.go              # Resource 通用模型（JSONB Kind/Metadata/Spec/Status）
│   │   ├── kind_registry.go         # KindInfo 注册表（唯一 Kind 配置入口）
│   │   │                            #   Kind(PascalCase) ↔ Resource(lowercase) ↔ Aliases(CLI)
│   │   ├── namespace.go             # Namespace / NamespaceMember 模型（RBAC 层 1）
│   │   └── access_binding.go        # AccessBinding 模型（RBAC 层 2，SSH 访问规则）
│   │                                #   Subject.Name 必须是 OneAuth UUID
│   │
│   ├── db/
│   │   ├── database.go              # GORM 初始化、AutoMigrate
│   │   ├── repository.go            # ResourceRepository：CRUD + OneQL + FindUserByIdentifier
│   │   └── namespace_repo.go        # NamespaceRepository：IsMember/CanWrite/CanDelete
│   │
│   ├── handlers/
│   │   ├── resource.go              # 资源 CRUD + Move + Search handler
│   │   │                            #   CreateResource → 写 metadata.owner = OneAuth UUID
│   │   │                            #   resolveKind() → kind_registry 校验 URL resource 参数
│   │   │                            #   applyOwnerFilter() → 默认过滤到个人 namespace(user-<UUID>)
│   │   ├── namespace.go             # Namespace CRUD + AddMember/RemoveMember handler
│   │   │                            #   resolveUserUUID()：UUID/用户名/邮箱/手机号 → OneAuth UUID
│   │   │                            #   NamespaceMember.UserID 严格存储 OneAuth UUID
│   │   ├── auth.go                  # NativeLogin / RefreshToken / Logout / GetCurrentUser
│   │   ├── secret.go                # Secret 加密/解密/生成工具接口
│   │   ├── ssh.go                   # Teleport Certificate Bridge（兼容线路）
│   │   ├── sshca.go                 # step-ca SSH CA 用户/Host 证书签发
│   │   ├── sshca_session.go         # SSH 会话记录查询与回放
│   │   ├── agent.go                 # Agent 注册、心跳、任务、Host 证书、会话上传
│   │   └── policy.go                # POST /api/internal/policy/evaluate
│   │                                #   EvaluateRequest.UserUUID 必须是 UUID 格式
│   │
│   ├── cli/
│   │   ├── config.go                # CLI 配置结构（~/.one/config.json）及多 Context 管理
│   │   ├── client.go                # HTTP 客户端（GetResource/CreateResource/SearchResources…）
│   │   ├── interfaces.go            # ClientInterface 接口定义
│   │   ├── mock_client.go           # 测试用 MockClient
│   │   └── oauth.go                 # OAuth2 浏览器回调本地服务器
│   │
│   ├── oneql/
│   │   └── parser.go                # OneQL 解析器：key:val / label.x:y / spec.x>=n
│   │
│   ├── secret/
│   │   └── manager.go               # SOPS Secret Manager（Age/AWS KMS/GCP KMS）
│   │                                # NoOpManager：未配置 SOPS 时的占位实现
│   │
│   ├── eventbus/
│   │   ├── interfaces.go            # Bus 接口：Publish / Subscribe / Close
│   │   └── memory.go                # 内存 EventBus 实现（goroutine fan-out）
│   │
│   ├── extension/
│   │   ├── teleport_adapter.go      # 订阅 namespace.member_added/removed → tctl 同步角色
│   │   ├── sshca_adapter.go         # 订阅 resource.created/deleted → step-ca 节点接入状态
│   │   ├── agent_adapter.go         # 订阅 namespace 事件 → 下发 ensure_user/delete_user 任务
│   │   ├── oneapi_adapter.go        # OneAPI 渠道/用户/token/配额同步
│   │   └── incus_adapter.go         # 订阅 resource.created/updated → Incus project 同步
│   │
│   ├── drivers/
│   │   ├── interfaces.go            # Driver 接口：Name / Reconcile / Delete
│   │   ├── provider.go              # Provider 接口（IaaS：CreateInstance / ListInstances…）
│   │   ├── generic_driver.go        # GenericDriver：将 Provider 包装为 Driver
│   │   ├── types.go                 # InstanceSpec / InstanceStatus 等共享类型
│   │   ├── aliyun/aliyun.go         # 阿里云 ECS Provider
│   │   ├── volcengine/volcengine.go  # 火山引擎 Provider
│   │   ├── incus/incus.go           # Incus Provider（VM/LXC，REST API）
│   │   ├── ctyun/ctyun.go           # 天翼云 Provider（Stub）
│   │   ├── docker/driver.go         # Docker Driver（容器生命周期管理）
│   │   └── cloudinit/cloudinit.go   # Cloud-Init 配置生成工具
│   │
│   ├── controller/
│   │   ├── manager.go               # ControllerManager：注册 Driver、订阅事件、启动 Reconcile
│   │   └── teleport/
│   │       └── controller.go        # Teleport 控制器：tctl 命令封装（创建/删除 role、label）
│   │
│   ├── policy/
│   │   └── engine.go                # Policy Engine：EvaluateRoles(userUUID) → SSH 访问角色列表
│   │                                #   查询 kind=AccessBinding 资源，匹配 subject.name = UUID
│   │
│   ├── teleport/
│   │   └── client.go                # Teleport gRPC 客户端（Certificate Bridge）
│   │
│   ├── sshca/
│   │   ├── interfaces.go            # SSH CA 统一接口
│   │   └── stepca.go                # step-ca SDK 集成
│   │
│   ├── agent/
│   │   ├── agent.go                 # Agent 主循环（heartbeat + task polling）
│   │   ├── client.go                # Agent API 客户端
│   │   ├── hostcert.go              # Host 证书申请与续期
│   │   ├── session.go               # SSH 会话上传
│   │   ├── sshd.go                  # sshd CA trust 配置
│   │   └── user.go                  # ensure_user / delete_user
│   │
│   ├── tui/
│   │   └── app.go                   # Bubbletea TUI：资源列表 + SSH 快速入口
│   │
│   ├── sftp/
│   │   └── server.go                # 嵌入式 SFTP 服务器（反向隧道文件系统暴露）
│   │
│   └── krm/
│       └── yaml.go                  # KRM YAML 工具函数
│
├── internal/
│   └── config/                      # API Server 启动配置（环境变量解析）
│
├── deploy/
│   ├── prod/                        # 生产环境 Docker Compose + Traefik 配置
│   ├── step-ca/                     # step-ca SSH CA 部署脚本与 systemd 配置
│   └── oneauth/                     # OneAuth 服务部署配置
│
├── demo/
│   ├── phase1/README.md             # Phase 1 演示流程
│   └── phase2/
│       ├── README.md                # Phase 2 完整演示流程（Namespace / SSH / RBAC）
│       └── resources/               # 演示用 YAML 资源文件
│
├── docs/
│   ├── Phase1_Implementation/       # Phase 1 实施文档
│   ├── Phase2/                      # Phase 2 设计与实施文档
│   │   ├── RBAC_Design_Detail.md    # RBAC 双体系设计说明
│   │   ├── namespace_implementation.md
│   │   └── Teleport_*.md            # Teleport 历史兼容线路文档
│   └── Phase3/                      # Phase 3 设计与实施文档
│       ├── teleport-replacement-analysis.md
│       ├── step-ca-design.md
│       ├── onesystem-agent-design.md
│       ├── oneapi-integration-design.md
│       └── Implementation_Report.md
│
├── examples/                        # 各 Kind 的资源示例 YAML
├── .claude/skills/                  # 开发规范（扩展架构、OneAuth 集成等）
├── docker-compose.yml
├── Makefile
└── README.md                        # 本文件
```

---

## 用户身份体系

OneSystem 以 **OneAuth UUID**（OIDC `sub` claim）作为用户的唯一身份标识。

| 场景 | 使用的标识 |
|------|-----------|
| `resource.metadata.owner` | OneAuth UUID |
| `Namespace.Owner` | OneAuth UUID |
| `NamespaceMember.UserID` | OneAuth UUID |
| `AccessBinding.Subject.Name` | OneAuth UUID |
| 个人 namespace 名称 | `user-<OneAuth UUID>` |
| `gin.Context "user"` | 用户名（显示用） |
| `gin.Context "user_id"` | OneAuth UUID（权限校验用） |

### add-member 多种标识符支持

`one ns add-member <ns> <标识符>` 接受以下格式，服务端自动解析为 UUID：

```bash
one ns add-member team-ops bob                      # 用户名
one ns add-member team-ops alice@example.com        # 邮箱
one ns add-member team-ops +8613800138000           # 手机号
one ns add-member team-ops 550e8400-e29b-...        # UUID（直接使用）
```

**前提**：被添加的用户必须已登录过系统至少一次（JIT 自动创建 User 资源）。

---

## Kind 注册表

所有资源类型统一在 [`pkg/models/kind_registry.go`](pkg/models/kind_registry.go) 中定义，**新增 Kind 只需修改这一处**：

| Kind（PascalCase） | REST Resource | CLI 别名 |
|-------------------|---------------|---------|
| `Secret` | `secrets` | `secret`, `sec` |
| `VM` | `vms` | `vm` |
| `Container` | `containers` | `container` |
| `Machine` | `machines` | `machine`, `mach` |
| `BareMetalServer` | `baremetalservers` | `baremetalserver`, `bms` |
| `Config` | `configs` | `config`, `cfg` |
| `IncusInstance` | `incusinstances` | `incusinstance` |
| `ECS` | `ecs` | — |
| `User` | `users` | `user` |

> `AccessBinding`（kind=AccessBinding）是内部平台资源，**不在注册表中**，不支持 CLI 操作，只能通过 REST API 直接管理。

---

## RBAC 双体系

OneSystem 同时运行两套 RBAC，各自职责不同：

### 层 1：Namespace RBAC（资源访问控制）

文件：`pkg/models/namespace.go` · `pkg/db/namespace_repo.go` · `pkg/handlers/namespace.go`

- **生效范围**：每一次资源 CRUD（apply/get/delete/move）
- **角色**：`viewer`（只读）/ `editor`（读写）/ `admin`（读写 + 管理成员）
- **身份键**：`NamespaceMember.UserID` = OneAuth UUID
- **个人 namespace**：`user-<UUID>`，对 owner 自动可写

```
alice (UUID: aaa-111) → team-ops → editor
bob   (UUID: bbb-222) → team-ops → viewer
```

### 层 2：AccessBinding + Policy Engine（SSH 访问规则）

文件：`pkg/models/access_binding.go` · `pkg/policy/engine.go` · `pkg/handlers/policy.go`

- **生效范围**：SSH 访问授权与证书 principal / role 计算（不影响资源 CRUD）
- **能力**：label 匹配（如"所有 env=gpu 的机器对 alice 开放 admin"），Namespace RBAC 无法表达此类跨 namespace 细粒度规则
- **身份键**：`AccessBinding.Subject.Name` = OneAuth UUID（**不接受用户名/邮箱/手机号**）
- **内部接口**：`POST /api/internal/policy/evaluate`（请求体 `{"user_uuid": "<UUID>"}`）

```json
// AccessBinding 资源示例（直接 POST 到 /api/v1/accessbindings）
{
  "kind": "AccessBinding",
  "metadata": { "name": "alice-gpu-admin" },
  "spec": {
    "subject": { "kind": "User", "name": "aaa-111-uuid" },
    "resource": { "kind": "Machine", "matchLabels": { "env": "gpu" } },
    "role": { "name": "ssh-gpu-admin" }
  }
}
```

---

## 快速开始

### 前置要求

- Go 1.21+
- PostgreSQL 14+
- Docker & Docker Compose（可选）

### 使用 Docker Compose（推荐）

```bash
git clone https://github.com/h2os/onesystem.git
cd onesystem
docker-compose up -d
curl http://localhost:8090/health
```

### 本地开发

```bash
cp .env.example .env
docker-compose up -d postgres
make run
```

---

## CLI 速查

### 认证

```bash
one login                          # OAuth2 浏览器登录
one login -u admin@example.com -p password   # 用户名密码登录
one whoami                         # 查看当前身份
one logout
```

### Namespace 管理

```bash
one ns create team-ops
one ns list
one ns get team-ops
one ns add-member team-ops bob --role editor       # 支持用户名/邮箱/手机/UUID
one ns add-member team-ops alice@corp.com --role viewer
one ns remove-member team-ops bob
one ns use team-ops                                # 切换活跃 namespace（影响 apply/move）
one ns delete team-ops
```

### 资源管理

```bash
one apply -f examples/infra-physical-machine.yaml      # 写入活跃 namespace
one apply -f examples/infra-physical-machine.yaml -n team-ops  # 指定 namespace

one get bms                            # 列出个人 namespace 的 BareMetalServer
one get bms -q "namespace:team-ops"    # 列出 team-ops 的 BareMetalServer
one get bms -q "label.env:gpu namespace:team-ops"  # OneQL 组合过滤
one get secret my-secret -o yaml       # YAML 格式输出

one move bms gpu-node --to team-ml     # 转移资源到其他 namespace
one move bms gpu-node --from team-ml --to user-alice

one delete bms gpu-node
one edit bms gpu-node                  # 编辑器内修改
one patch bms gpu-node '{"spec":{"sshPort":2222}}'
one label bms gpu-node env=prod team=ml
```

### SSH 访问

```bash
one ssh bms nvidia-arm64-node          # 密码认证（自动从关联 Secret 读取）
one ssh bms nvidia-arm64-node --cert            # step-ca 证书认证（标准 SSH 22 端口）
one ssh bms nvidia-arm64-node --teleport        # Teleport 证书认证（历史兼容线路）
one ssh bms nvidia-arm64-node --expose-fs       # SSH + 反向 SSHFS 隧道
one ssh bms nvidia-arm64-node --expose-fs --local-dir ./data  # 指定本地目录
```

### Agent 管理

```bash
one agent token --node nvidia-arm64-node -n team-ops  # 创建节点 bootstrap token
onesystem-agent install --server https://api.h2os.cloud --token <token>
one agent list -n team-ops                            # 查看 Agent 节点
one agent exec nvidia-arm64-node -- uptime             # 通过 Agent 执行远程命令
```

### Secret 管理

```bash
one secret create db-creds --from-literal=password=s3cret
one get secret db-creds
one get secret db-creds --decrypt
```

### 配置管理

```bash
one config view
one config set-context demo --server https://api.h2os.cloud --oneauth-url https://one-auth.h2os.cloud
one config use-context demo
```

---

## API 速查

### 资源 CRUD

```bash
# 创建/更新
curl -X POST https://api.h2os.cloud/api/v1/baremetalservers \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d @examples/infra-physical-machine.json

# 列出（默认个人 namespace）
curl -H "Authorization: Bearer $TOKEN" \
  "https://api.h2os.cloud/api/v1/baremetalservers"

# 列出指定 namespace
curl -H "Authorization: Bearer $TOKEN" \
  "https://api.h2os.cloud/api/v1/baremetalservers?namespace=team-ops"

# OneQL 搜索
curl -X POST https://api.h2os.cloud/api/v1/resources/search \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"kind":"BareMetalServer","q":"label.env:gpu namespace:team-ops"}'

# 跨 namespace 资源转移
curl -X POST https://api.h2os.cloud/api/v1/baremetalservers/gpu-node/move \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"from_namespace":"user-alice","to_namespace":"team-ml"}'
```

### Policy 评估（内部 API）

```bash
# 查询用户的 SSH 访问角色（user_uuid 必须是 OneAuth UUID）
curl -X POST https://api.h2os.cloud/api/internal/policy/evaluate \
  -d '{"user_uuid": "550e8400-e29b-41d4-a716-446655440000"}'
# 返回: {"roles": ["ssh-gpu-admin", "ssh-viewer"]}
```

### step-ca SSH CA / Agent API

```bash
# 用户证书签发（CLI --cert 模式内部调用）
curl -X POST https://api.h2os.cloud/api/v1/sshca/cert \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"node":"nvidia-arm64-node","namespace":"team-ops","ttl":"8h"}'

# Agent bootstrap token
curl -X POST https://api.h2os.cloud/api/v1/agent/tokens \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"node":"nvidia-arm64-node","namespace":"team-ops"}'

# Agent 心跳、任务拉取、Host 证书签发和会话上传由 onesystem-agent 使用 MachineToken 调用
```

---

## OneQL 查询语法

```
namespace:team-ops                          # namespace 过滤
owner:<uuid>                                # 按 owner UUID 过滤
label.env:prod label.team:ml               # 标签过滤（AND）
spec.cpu>=4 spec.memory>8                  # Spec 字段数值比较
name:gpu-node-01                           # 精确名称匹配
label.env:prod --fields name,kind,metadata  # 指定返回字段
```

**支持运算符**: `:` `=` `!=` `>` `>=` `<` `<=`

---

## 环境变量

| 变量 | 说明 | 默认值 |
|------|------|--------|
| `DATABASE_URL` | PostgreSQL 连接字符串 | — |
| `ONEAUTH_URL` | OneAuth 服务地址 | `http://localhost:8080` |
| `SOPS_AGE_KEY` | Age 私钥（Secret 加解密） | — |
| `SOPS_AGE_KEY_FILE` | Age 私钥文件路径 | — |
| `PORT` | API Server 端口 | `8090` |
| `INCUS_HOST` | Incus 服务地址 | — |
| `INCUS_CLIENT_CERT` | Incus TLS 客户端证书 | — |
| `INCUS_CLIENT_KEY` | Incus TLS 客户端私钥 | — |
| `TELEPORT_PROXY_ADDR` | Teleport Proxy 地址（启用 Adapter） | — |
| `TELEPORT_AUTH_SERVER` | Teleport Auth Server（启用 Certificate Bridge） | — |
| `TELEPORT_BOT_IDENTITY_FILE` | Teleport Bot 身份文件路径 | — |
| `TCTL_PATH` | tctl 二进制路径 | `tctl` |
| `STEP_CA_URL` | step-ca 服务地址（启用 SSHCA） | — |
| `STEP_CA_ROOT_FILE` | step-ca Root CA 文件路径 | — |
| `STEP_CA_JWK_KEY_FILE` | step-ca JWK provisioner 私钥文件 | — |
| `STEP_CA_JWK_KEY_PASSWORD_FILE` | step-ca JWK 私钥密码文件 | — |
| `AGENT_TOKEN_TTL` | Agent bootstrap token 有效期 | `24h` |

---

## 开发

```bash
make all           # 构建 API Server + CLI
make server        # 仅构建 API Server
make cli           # 仅构建 CLI
make test          # 运行所有测试
make test-coverage # 生成覆盖率报告（coverage.html）
make fmt           # 格式化代码
make tidy          # go mod tidy
```

---

## 文档

| 文档 | 说明 |
|------|------|
| [demo/phase2/README.md](demo/phase2/README.md) | Phase 2 端到端演示流程 |
| [docs/Phase2/RBAC_Design_Detail.md](docs/Phase2/RBAC_Design_Detail.md) | RBAC 双体系详细设计 |
| [docs/Phase2/namespace_implementation.md](docs/Phase2/namespace_implementation.md) | Namespace 实现说明 |
| [docs/Phase3/teleport-replacement-analysis.md](docs/Phase3/teleport-replacement-analysis.md) | Teleport 替代方案分析 |
| [docs/Phase3/step-ca-design.md](docs/Phase3/step-ca-design.md) | step-ca SSH CA 方案 |
| [docs/Phase3/onesystem-agent-design.md](docs/Phase3/onesystem-agent-design.md) | OneSystem Agent 方案 |
| [deploy/step-ca/README.md](deploy/step-ca/README.md) | step-ca 部署指南 |
| [docs/Phase2/Teleport_Certificate_Bridge_Implementation.md](docs/Phase2/Teleport_Certificate_Bridge_Implementation.md) | Teleport Certificate Bridge（历史兼容线路） |
| [.claude/skills/oneauth-integration.md](.claude/skills/oneauth-integration.md) | OneAuth 集成规范 |
| [.claude/skills/extension-architecture.md](.claude/skills/extension-architecture.md) | 扩展架构规范 |
| [.one/README.md](.one/README.md) | CLI 配置详解 |

---

## 路线图

### ✅ Phase 1（完成）
DocumentDB · RESTful API · OneQL · Secret Manager · OneAuth · CLI · Event Bus

### ✅ Phase 2（完成）
Namespace RBAC · Cloud Drivers（Aliyun/Volcengine/Incus）· Teleport 兼容线路 · AccessBinding Policy · TUI · SSHFS

### ✅ Phase 3（完成 / 持续完善）
step-ca SSH CA · OneSystem Agent · Host 证书 · Agent 心跳/任务 · 自动建用户 · 会话上传 · OneAPI Driver · Console / Admin Dashboard

### 🚧 后续规划
- [ ] Git Syncer Extension
- [ ] Pulumi / Terraform Driver
- [ ] K8s Operator
- [ ] Web Terminal
- [ ] Observability（Metrics / Logs / Traces）
- [ ] 天翼云驱动（SDK 依赖待解决）

---

## 许可证

MIT License
