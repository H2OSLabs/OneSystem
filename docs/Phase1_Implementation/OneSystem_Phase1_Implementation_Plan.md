# OneSystem Phase 1 实现方案

## 文档信息
- **版本**: v1.2
- **日期**: 2026-01-05
- **更新记录**:
  - v1.2 (2026-01-05): 优化项目架构，预留Phase 2扩展位置
  - v1.1 (2026-01-05): 基于OneAuth实际API接口更新Auth集成方案
  - v1.0 (2026-01-05): 初始版本
- **目标**: 基于MVP设计文档，制定Phase 1"高保真MVP"的详细实现方案
- **工期**: 9-11人天 (约2周，1位资深全栈工程师)
- **OneAuth集成**: 使用自研OneAuth (Kratos+Hydra) 统一认证服务
- **架构策略**: 面向接口编程，预留Phase 2扩展点，支持平滑升级

---

## 一、Phase 1 目标与范围

### 1.1 核心目标
实现OneSystem的**核心底座 (Core Foundation)**，验证以下关键技术路线：
1. **DocumentDB (PostgreSQL JSONB)** 作为统一资源存储
2. **Secret Base** 基于SOPS/Age的加解密安全底座
3. **Unified Protocol** 统一的资源CRUD与OneQL查询
4. **Event-Driven Architecture** 内存级EventBus + Driver模式
5. **Docker Provisioning** 真实资源交付（非Mock）+ Sidecar SSH安全访问

### 1.2 交付物清单
- [x] **API Server**: Go微内核 + RESTful API
- [x] **DocumentDB**: PostgreSQL + JSONB Schema
- [x] **Secret Manager**: SOPS集成 + stringData自动加密
- [x] **Auth Integration**: OneAuth OAuth2集成 + RBAC中间件
- [x] **Event Bus**: 内存级消息总线
- [x] **Docker Driver**: 容器创建 + Sidecar SSH注入
- [x] **One CLI**: 资源管理 + SSH客户端 (Direct + Sidecar模式)
- [x] **Demo场景**: 端到端展示"登录 → 创建资源 → SSH访问"

### 1.3 Non-Goals (Phase 2+)
- Git Syncer Extension (GitOps)
- Pulumi Extension (IaC)
- Web Terminal (Cloud Shell)
- K8s集成
- MQ替换内存EventBus

---

## 二、技术架构设计

### 2.1 系统架构图
```
┌─────────────────────────────────────────────────────────────┐
│                     One CLI (Client)                        │
│  ┌──────────┐  ┌──────────┐  ┌─────────────────────┐       │
│  │ one login│  │ one apply│  │ one ssh <resource>  │       │
│  └──────────┘  └──────────┘  └─────────────────────┘       │
└─────────────────────────┬───────────────────────────────────┘
                          │ HTTPS + Bearer Token
                          ▼
┌─────────────────────────────────────────────────────────────┐
│               OneSystem API Server (Go)                     │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ HTTP Router (gin-gonic)                              │  │
│  │  - /auth/*        → AuthHandler                      │  │
│  │  - /api/v1/*      → ResourceHandler                  │  │
│  │  - /resources/*   → SearchHandler (OneQL)            │  │
│  └──────────────┬───────────────────────────────────────┘  │
│                 ▼                                           │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ Middleware Chain                                     │  │
│  │  1. CORS                                             │  │
│  │  2. Auth (Token Introspection via OneAuth)           │  │
│  │  3. RBAC (Owner Check)                               │  │
│  └──────────────┬───────────────────────────────────────┘  │
│                 ▼                                           │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ Core Services                                        │  │
│  │  ┌─────────────┐  ┌──────────────┐  ┌────────────┐  │  │
│  │  │ResourceMgr  │  │SecretManager │  │ EventBus   │  │  │
│  │  │(CRUD+OneQL) │  │(SOPS Crypto) │  │(Go Channel)│  │  │
│  │  └──────┬──────┘  └──────┬───────┘  └─────┬──────┘  │  │
│  └─────────┼─────────────────┼─────────────────┼─────────┘  │
│            │                 │                 │            │
│            ▼                 ▼                 ▼            │
│  ┌─────────────────────────────────────────────────────┐   │
│  │         PostgreSQL (DocumentDB)                     │   │
│  │  - resources (JSONB + GIN Index)                    │   │
│  │  - users                                            │   │
│  └─────────────────────────────────────────────────────┘   │
└───────────────────────────┬─────────────────────────────────┘
                            │ gRPC / Event Subscribe
                            ▼
┌─────────────────────────────────────────────────────────────┐
│             Docker Driver Extension                         │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ Reconcile Loop:                                      │  │
│  │  1. Watch EventBus → "ContainerCreated"             │  │
│  │  2. Parse Spec + DockerHost                          │  │
│  │  3. Decrypt Secret (Cloud/Git Key)                   │  │
│  │  4. Docker API Call:                                 │  │
│  │     - Create Business Container                      │  │
│  │     - Create Sidecar SSHD (network_mode: service)   │  │
│  │     - Mount User Public Key                          │  │
│  │  5. Update Resource Status                           │  │
│  └──────────────────────────────────────────────────────┘  │
└───────────────────────────┬─────────────────────────────────┘
                            │ Docker API (TCP/SSH)
                            ▼
                    ┌───────────────────┐
                    │   DockerHost      │
                    │  (Remote Docker)  │
                    └───────────────────┘
```

### 2.2 关键技术选型

| 组件 | 技术栈 | 理由 |
|------|--------|------|
| **API Server** | Go 1.21+ + gin-gonic | 高性能、原生并发、成熟生态 |
| **DocumentDB** | PostgreSQL 15+ JSONB | 兼具ACID与JSON灵活性、GIN索引 |
| **ORM/DB Driver** | GORM + pgx | 类型安全、自动迁移、高性能 |
| **Encryption** | mozilla/sops + age | 业界标准、支持多KMS后端 |
| **Auth Client** | ory/hydra-client-go | 官方OAuth2 SDK |
| **Docker Client** | docker/docker SDK | 官方Go SDK |
| **CLI Framework** | spf13/cobra | K8s同款、插件友好 |
| **Config Mgmt** | viper | 环境变量+配置文件混合 |
| **Logging** | uber/zap | 高性能结构化日志 |

---

## 三、详细设计与实现

### 3.1 数据库设计 (PostgreSQL Schema)

#### 3.1.1 核心资源表 (resources)
```sql
CREATE TABLE resources (
    -- 主键
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- KRM标准字段
    api_version VARCHAR(50) NOT NULL DEFAULT 'v1',
    kind VARCHAR(50) NOT NULL,

    -- Metadata (JSONB + GIN Index)
    metadata JSONB NOT NULL,

    -- Spec & Status (JSONB)
    spec JSONB NOT NULL,
    status JSONB DEFAULT '{}'::jsonb,

    -- 时间戳
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW(),

    -- 索引优化字段 (从metadata提取)
    name VARCHAR(255) GENERATED ALWAYS AS (metadata->>'name') STORED,
    owner VARCHAR(255) GENERATED ALWAYS AS (metadata->>'owner') STORED,

    -- 唯一约束
    UNIQUE(kind, name)
);

-- GIN索引: 支持OneQL查询
CREATE INDEX idx_resources_metadata ON resources USING GIN (metadata);
CREATE INDEX idx_resources_spec ON resources USING GIN (spec);

-- B-Tree索引: 高频查询优化
CREATE INDEX idx_resources_kind ON resources(kind);
CREATE INDEX idx_resources_owner ON resources(owner);
CREATE INDEX idx_resources_name ON resources(name);
```

#### 3.1.2 用户表 (users)
```sql
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(255) UNIQUE NOT NULL,
    email VARCHAR(255) UNIQUE NOT NULL,
    oneauth_id VARCHAR(255) UNIQUE,  -- OneAuth的sub
    role VARCHAR(50) DEFAULT 'user',  -- user | admin | superadmin
    status VARCHAR(50) DEFAULT 'active',
    created_at TIMESTAMP DEFAULT NOW(),
    updated_at TIMESTAMP DEFAULT NOW()
);

CREATE INDEX idx_users_oneauth_id ON users(oneauth_id);
```

### 3.2 API Server 实现

#### 3.2.1 项目结构 (可扩展架构)

**设计原则**: 预留Phase 2扩展位置，支持插件化架构

```
onesystem/
├── cmd/
│   ├── server/          # API Server入口
│   │   └── main.go
│   ├── cli/             # One CLI入口
│   │   └── main.go
│   └── extensions/      # 【Phase 2】扩展服务入口
│       ├── git-syncer/  # 【Phase 2】Git同步服务
│       │   └── main.go
│       └── pulumi/      # 【Phase 2】Pulumi驱动服务
│           └── main.go
├── pkg/
│   ├── api/             # HTTP Handlers
│   │   ├── auth.go
│   │   ├── resource.go
│   │   └── search.go
│   ├── core/            # 核心业务逻辑
│   │   ├── resource/
│   │   │   ├── manager.go    # CRUD逻辑
│   │   │   └── validator.go  # JSON Schema校验
│   │   ├── secret/
│   │   │   ├── manager.go    # SOPS加解密
│   │   │   └── rotation.go   # 密钥轮转检查
│   │   ├── auth/
│   │   │   ├── client.go     # OneAuth集成
│   │   │   └── rbac.go       # 权限检查
│   │   └── event/
│   │       ├── bus.go        # EventBus实现 (Phase 1: 内存; Phase 2: NATS/Redis)
│   │       ├── types.go      # Event定义
│   │       └── dispatcher.go # 【预留】事件分发器接口
│   ├── extension/       # 【Phase 2】扩展框架
│   │   ├── interface.go      # Extension接口定义
│   │   ├── registry.go       # Extension注册中心
│   │   └── lifecycle.go      # Extension生命周期管理
│   ├── drivers/         # 扩展驱动 (Phase 1: Docker; Phase 2: K8s, Cloud)
│   │   ├── interface.go      # 【预留】Driver统一接口
│   │   ├── docker/           # 【Phase 1】Docker Driver
│   │   │   ├── driver.go     # Docker Driver主逻辑
│   │   │   ├── sidecar.go    # Sidecar注入
│   │   │   └── reconciler.go # 调和循环
│   │   ├── kubernetes/       # 【Phase 2】K8s Driver (预留目录)
│   │   │   └── .gitkeep
│   │   └── cloud/            # 【Phase 2】Cloud Provider Drivers (预留)
│   │       ├── aliyun/
│   │       └── tencentcloud/
│   ├── syncer/          # 【Phase 2】Git同步模块 (预留)
│   │   ├── git.go            # Git操作封装
│   │   ├── diff.go           # Diff检测
│   │   └── webhook.go        # Webhook处理
│   ├── iac/             # 【Phase 2】IaC模块 (预留)
│   │   ├── pulumi/           # Pulumi集成
│   │   └── terraform/        # Terraform集成 (可选)
│   ├── db/              # 数据库层
│   │   ├── postgres.go
│   │   └── models.go
│   ├── oneql/           # OneQL解析器
│   │   ├── parser.go
│   │   └── builder.go   # SQL生成器
│   └── util/
│       ├── kms.go       # Age Key管理
│       └── ssh.go       # SSH客户端工具
├── cli/                 # CLI命令实现
│   ├── cmd/
│   │   ├── root.go
│   │   ├── login.go
│   │   ├── get.go
│   │   ├── apply.go
│   │   ├── ssh.go
│   │   └── logs.go      # 【Phase 2】日志查看
│   ├── config/
│   │   └── config.go    # ~/.one/config管理
│   └── plugins/         # 【Phase 2】CLI插件机制 (预留)
│       └── interface.go
├── extensions/          # 【Phase 2】独立扩展服务 (独立进程)
│   ├── git-syncer/      # Git Syncer Extension
│   │   ├── syncer.go
│   │   └── webhook.go
│   └── pulumi-driver/   # Pulumi Driver Extension
│       ├── executor.go
│       └── stack.go
├── deploy/              # 部署配置
│   ├── docker-compose.yml         # Phase 1部署
│   ├── docker-compose.phase2.yml  # 【Phase 2】完整部署
│   └── init.sql
├── go.mod
└── README.md
```

**架构扩展点说明**:

| 扩展点 | Phase 1实现 | Phase 2扩展 | 接口位置 |
|--------|------------|------------|---------|
| **Event Bus** | 内存Channel | NATS/Redis MQ | `pkg/core/event/bus.go` |
| **Driver接口** | Docker Driver | K8s/Cloud Drivers | `pkg/drivers/interface.go` |
| **Extension框架** | 预留目录 | Git Syncer, Pulumi | `pkg/extension/` |
| **CLI插件** | 核心命令 | Runme, TUI插件 | `cli/plugins/` |
| **IaC引擎** | 预留 | Pulumi/Terraform | `pkg/iac/` |

#### 3.2.2 核心代码模块

##### A. Resource Manager (pkg/core/resource/manager.go)
```go
package resource

import (
    "context"
    "encoding/json"
    "fmt"
    "github.com/google/uuid"
    "gorm.io/gorm"
)

type Manager struct {
    db          *gorm.DB
    secretMgr   *secret.Manager
    eventBus    *event.Bus
}

// Resource 通用资源模型
type Resource struct {
    ID         uuid.UUID      `gorm:"type:uuid;primary_key;default:gen_random_uuid()" json:"-"`
    APIVersion string         `gorm:"column:api_version" json:"apiVersion"`
    Kind       string         `json:"kind"`
    Metadata   JSON           `gorm:"type:jsonb" json:"metadata"`
    Spec       JSON           `gorm:"type:jsonb" json:"spec"`
    Status     JSON           `gorm:"type:jsonb" json:"status,omitempty"`
    CreatedAt  time.Time      `json:"-"`
    UpdatedAt  time.Time      `json:"-"`
}

// Create 创建资源
func (m *Manager) Create(ctx context.Context, res *Resource) error {
    // 1. 提取name/owner用于权限检查
    name, _ := res.Metadata.Get("name")
    owner := ctx.Value("user_id").(string)
    res.Metadata.Set("owner", owner)

    // 2. Secret特殊处理: stringData加密
    if res.Kind == "Secret" {
        if err := m.handleSecretEncryption(res); err != nil {
            return err
        }
    }

    // 3. 写入DB
    if err := m.db.Create(res).Error; err != nil {
        return err
    }

    // 4. 发布事件 (触发Driver)
    m.eventBus.Publish("ResourceCreated", EventPayload{
        Kind: res.Kind,
        Name: name,
        Spec: res.Spec,
    })

    return nil
}

// handleSecretEncryption 处理stringData自动加密
func (m *Manager) handleSecretEncryption(res *Resource) error {
    stringData, ok := res.Spec["stringData"].(map[string]interface{})
    if !ok || len(stringData) == 0 {
        return nil
    }

    // 初始化data字段
    if res.Spec["data"] == nil {
        res.Spec["data"] = make(map[string]interface{})
    }
    data := res.Spec["data"].(map[string]interface{})

    // 加密每个key
    for key, value := range stringData {
        plaintext := fmt.Sprintf("%v", value)
        encrypted, err := m.secretMgr.Encrypt(plaintext)
        if err != nil {
            return err
        }
        data[key] = encrypted
    }

    // 清空stringData
    delete(res.Spec, "stringData")

    return nil
}

// Get 获取单资源 (支持decrypt参数)
func (m *Manager) Get(ctx context.Context, kind, name string, decrypt bool) (*Resource, error) {
    var res Resource
    err := m.db.Where("kind = ? AND metadata->>'name' = ?", kind, name).First(&res).Error
    if err != nil {
        return nil, err
    }

    // 权限检查
    owner := res.Metadata.Get("owner")
    currentUser := ctx.Value("user_id").(string)
    if owner != currentUser && !isAdmin(ctx) {
        return nil, ErrForbidden
    }

    // Secret解密
    if decrypt && res.Kind == "Secret" {
        if err := m.decryptSecretData(&res); err != nil {
            return nil, err
        }
    }

    return &res, nil
}

// Search OneQL查询实现
func (m *Manager) Search(ctx context.Context, query *oneql.Query) ([]Resource, error) {
    sql, args := oneql.BuildSQL(query)

    var resources []Resource
    err := m.db.Raw(sql, args...).Scan(&resources).Error

    return resources, err
}
```

##### B. Secret Manager (pkg/core/secret/manager.go)
```go
package secret

import (
    "go.mozilla.org/sops/v3"
    "go.mozilla.org/sops/v3/age"
    "go.mozilla.org/sops/v3/aes"
)

type Manager struct {
    masterKey age.MasterKey  // Age主密钥
}

// Encrypt 加密明文
func (m *Manager) Encrypt(plaintext string) (string, error) {
    // 使用SOPS库进行AES256-GCM加密
    cipher := aes.NewCipher()
    encrypted, err := cipher.Encrypt([]byte(plaintext), m.masterKey, "")
    if err != nil {
        return "", err
    }

    // 返回ENC[]格式
    return fmt.Sprintf("ENC[AES256_GCM,data:%s]", base64.StdEncoding.EncodeToString(encrypted)), nil
}

// Decrypt 解密
func (m *Manager) Decrypt(ciphertext string) (string, error) {
    // 解析ENC[]格式
    if !strings.HasPrefix(ciphertext, "ENC[") {
        return ciphertext, nil  // 非加密数据直接返回
    }

    // 提取密文部分
    parts := strings.Split(ciphertext, ",")
    dataB64 := strings.TrimSuffix(strings.TrimPrefix(parts[1], "data:"), "]")
    encrypted, _ := base64.StdEncoding.DecodeString(dataB64)

    // SOPS解密
    cipher := aes.NewCipher()
    plaintext, err := cipher.Decrypt(encrypted, m.masterKey, "")

    return string(plaintext), err
}
```

##### C. Event Bus (pkg/core/event/bus.go)

**设计要点**: Phase 1使用内存Channel，Phase 2可替换为NATS/Redis而无需修改业务代码

```go
package event

import (
    "context"
    "sync"
)

// EventBus 事件总线接口 (支持Phase 2替换实现)
type EventBus interface {
    Publish(ctx context.Context, topic string, payload EventPayload) error
    Subscribe(ctx context.Context, topic string) (<-chan EventPayload, error)
    Close() error
}

type EventPayload struct {
    Kind   string
    Name   string
    Spec   map[string]interface{}
    Secret map[string]string  // 解密后的Secret
}

// MemoryBus 内存实现 (Phase 1)
type MemoryBus struct {
    subscribers map[string][]chan EventPayload
    mu          sync.RWMutex
}

func NewMemoryBus() EventBus {
    return &MemoryBus{
        subscribers: make(map[string][]chan EventPayload),
    }
}

// Publish 发布事件
func (b *MemoryBus) Publish(ctx context.Context, topic string, payload EventPayload) error {
    b.mu.RLock()
    defer b.mu.RUnlock()

    for _, ch := range b.subscribers[topic] {
        select {
        case ch <- payload:
        default:
            // 丢弃消息避免阻塞 (MVP用内存队列)
        }
    }

    return nil
}

// Subscribe 订阅事件
func (b *MemoryBus) Subscribe(ctx context.Context, topic string) (<-chan EventPayload, error) {
    b.mu.Lock()
    defer b.mu.Unlock()

    ch := make(chan EventPayload, 100)
    b.subscribers[topic] = append(b.subscribers[topic], ch)

    return ch, nil
}

func (b *MemoryBus) Close() error {
    return nil
}

// ========== Phase 2预留: NATS实现 ==========
// type NATSBus struct {
//     nc *nats.Conn
//     js nats.JetStreamContext
// }
//
// func NewNATSBus(url string) (EventBus, error) {
//     nc, _ := nats.Connect(url)
//     js, _ := nc.JetStream()
//     return &NATSBus{nc: nc, js: js}, nil
// }
```

##### D. Driver接口 (pkg/drivers/interface.go)

**设计要点**: 定义统一Driver接口，Phase 2可扩展K8s/Cloud等Driver

```go
package drivers

import (
    "context"
    "onesystem/pkg/core/event"
)

// ResourceDriver 资源驱动接口 (Phase 1: Docker; Phase 2: K8s, Cloud)
type ResourceDriver interface {
    // Name 驱动名称
    Name() string

    // SupportedKinds 支持的资源Kind列表
    SupportedKinds() []string

    // Start 启动驱动 (订阅事件)
    Start(ctx context.Context) error

    // Stop 停止驱动
    Stop(ctx context.Context) error

    // Reconcile 调和资源 (确保实际状态符合期望)
    Reconcile(ctx context.Context, kind, name string, spec map[string]interface{}) error

    // Delete 删除资源
    Delete(ctx context.Context, kind, name string) error

    // GetStatus 获取资源状态
    GetStatus(ctx context.Context, kind, name string) (map[string]interface{}, error)
}

// DriverRegistry Driver注册中心 (Phase 1简化版, Phase 2完善)
type DriverRegistry struct {
    drivers map[string]ResourceDriver
}

func NewDriverRegistry() *DriverRegistry {
    return &DriverRegistry{
        drivers: make(map[string]ResourceDriver),
    }
}

func (r *DriverRegistry) Register(driver ResourceDriver) {
    r.drivers[driver.Name()] = driver
}

func (r *DriverRegistry) Get(name string) (ResourceDriver, bool) {
    driver, ok := r.drivers[name]
    return driver, ok
}

func (r *DriverRegistry) StartAll(ctx context.Context) error {
    for _, driver := range r.drivers {
        if err := driver.Start(ctx); err != nil {
            return err
        }
    }
    return nil
}
```

##### E. Docker Driver实现 (pkg/drivers/docker/driver.go)

**设计要点**: 实现ResourceDriver接口，确保可扩展性

```go
package docker

import (
    "context"
    "fmt"
    "github.com/docker/docker/api/types"
    "github.com/docker/docker/api/types/container"
    "github.com/docker/docker/client"
    "onesystem/pkg/core/event"
    "onesystem/pkg/core/secret"
    "onesystem/pkg/drivers"
)

type DockerDriver struct {
    eventBus    event.EventBus
    secretMgr   *secret.Manager
    dockerCli   *client.Client
}

func NewDockerDriver(eventBus event.EventBus, secretMgr *secret.Manager) (drivers.ResourceDriver, error) {
    cli, err := client.NewClientWithOpts(client.FromEnv)
    if err != nil {
        return nil, err
    }

    return &DockerDriver{
        eventBus:  eventBus,
        secretMgr: secretMgr,
        dockerCli: cli,
    }, nil
}

// 实现ResourceDriver接口
func (d *DockerDriver) Name() string {
    return "docker"
}

func (d *DockerDriver) SupportedKinds() []string {
    return []string{"Container", "Service"}
}

// Start 启动驱动 (订阅事件)
func (d *DockerDriver) Start(ctx context.Context) error {
    eventCh, err := d.eventBus.Subscribe(ctx, "ResourceCreated")
    if err != nil {
        return err
    }

    go func() {
        for {
            select {
            case e := <-eventCh:
                // 仅处理支持的资源类型
                if d.supportsKind(e.Kind) {
                    go d.Reconcile(ctx, e.Kind, e.Name, e.Spec)
                }
            case <-ctx.Done():
                return
            }
        }
    }()

    return nil
}

func (d *DockerDriver) Stop(ctx context.Context) error {
    return d.dockerCli.Close()
}

func (d *DockerDriver) supportsKind(kind string) bool {
    for _, k := range d.SupportedKinds() {
        if k == kind {
            return true
        }
    }
    return false
}

// reconcileContainer 调和容器
func (d *Driver) reconcileContainer(ctx context.Context, e EventPayload) error {
    // 1. 解析Spec
    spec := e.Spec
    image := spec["image"].(string)
    dockerHostRef := spec["dockerHostRef"].(map[string]interface{})["name"].(string)

    // 2. 获取DockerHost连接信息
    hostResource, _ := d.getDockerHost(dockerHostRef)
    hostIP := hostResource.Spec["host"].(string)

    // 3. 连接远程Docker
    cli, err := client.NewClientWithOpts(
        client.WithHost(fmt.Sprintf("tcp://%s:2376", hostIP)),
        client.WithTLSClientConfig(...),  // 使用Secret中的TLS证书
    )
    if err != nil {
        return err
    }

    // 4. 创建业务容器
    containerResp, err := cli.ContainerCreate(ctx, &container.Config{
        Image: image,
        Cmd:   spec["command"].([]string),
    }, &container.HostConfig{}, nil, nil, e.Name)
    if err != nil {
        return err
    }

    // 5. 创建Sidecar SSH容器
    sidecarResp, err := d.createSidecarSSHD(ctx, cli, e.Name, containerResp.ID)
    if err != nil {
        return err
    }

    // 6. 启动容器
    cli.ContainerStart(ctx, containerResp.ID, types.ContainerStartOptions{})
    cli.ContainerStart(ctx, sidecarResp.ID, types.ContainerStartOptions{})

    // 7. 更新Status
    d.updateResourceStatus(e.Name, map[string]interface{}{
        "phase": "Running",
        "containerID": containerResp.ID,
        "sidecarID": sidecarResp.ID,
    })

    return nil
}

// createSidecarSSHD 创建Sidecar SSHD容器
func (d *Driver) createSidecarSSHD(ctx context.Context, cli *client.Client, serviceName, targetContainerID string) (*container.CreateResponse, error) {
    // 获取用户公钥
    userPubKey := d.getUserPublicKey()

    return cli.ContainerCreate(ctx, &container.Config{
        Image: "linuxserver/openssh-server:latest",
        Env: []string{
            "PUBLIC_KEY=" + userPubKey,
            "USER_NAME=onesystem",
        },
    }, &container.HostConfig{
        NetworkMode: container.NetworkMode(fmt.Sprintf("container:%s", targetContainerID)),  // 共享网络栈
    }, nil, nil, serviceName+"-sshd")
}
```

### 3.3 One CLI 实现

#### 3.3.1 核心命令

##### A. one login (cli/cmd/login.go)
```go
package cmd

import (
    "github.com/spf13/cobra"
)

var loginCmd = &cobra.Command{
    Use:   "login",
    Short: "Authenticate with OneSystem",
    RunE: func(cmd *cobra.Command, args []string) error {
        username, _ := cmd.Flags().GetString("username")
        password, _ := cmd.Flags().GetString("password")

        var token string
        var err error

        if username != "" && password != "" {
            // 原生登录模式
            token, err = nativeLogin(username, password)
        } else {
            // OAuth2浏览器模式
            token, err = browserLogin()
        }

        if err != nil {
            return err
        }

        // 保存Token到~/.one/config
        config.SaveToken(token)
        fmt.Println("✓ Login successful")

        return nil
    },
}

func nativeLogin(username, password string) (string, error) {
    resp, err := http.Post(
        apiURL+"/auth/login-native",
        "application/json",
        bytes.NewBuffer(json.Marshal(map[string]string{
            "username": username,
            "password": password,
        })),
    )

    var result map[string]interface{}
    json.NewDecoder(resp.Body).Decode(&result)

    return result["access_token"].(string), err
}
```

##### B. one apply (cli/cmd/apply.go)
```go
package cmd

import (
    "github.com/spf13/cobra"
    "gopkg.in/yaml.v3"
)

var applyCmd = &cobra.Command{
    Use:   "apply -f <file>",
    Short: "Create or update resources",
    RunE: func(cmd *cobra.Command, args []string) error {
        file, _ := cmd.Flags().GetString("file")

        // 读取YAML
        data, _ := os.ReadFile(file)

        var resource map[string]interface{}
        yaml.Unmarshal(data, &resource)

        // 转JSON发送到API
        kind := resource["kind"].(string)

        resp, err := apiClient.Post(
            fmt.Sprintf("/api/v1/%s", strings.ToLower(kind)),
            resource,
        )

        if err != nil {
            return err
        }

        fmt.Printf("✓ %s/%s created\n", kind, resource["metadata"].(map[string]interface{})["name"])
        return nil
    },
}
```

##### C. one ssh (cli/cmd/ssh.go)
```go
package cmd

import (
    "github.com/spf13/cobra"
    "golang.org/x/crypto/ssh"
)

var sshCmd = &cobra.Command{
    Use:   "ssh <user@resource>",
    Short: "SSH into a resource",
    RunE: func(cmd *cobra.Command, args []string) error {
        target := args[0]  // user@web-01

        // 1. 解析资源名
        parts := strings.Split(target, "@")
        user := parts[0]
        resourceName := parts[1]

        // 2. 查询资源详情
        resource, err := apiClient.Get(fmt.Sprintf("/api/v1/ecs/%s", resourceName))
        if err != nil {
            return err
        }

        // 3. 获取连接信息
        spec := resource["spec"].(map[string]interface{})
        host := spec["public_ip"].(string)
        port := spec["access"].(map[string]interface{})["ssh_port"].(int)
        secretRef := spec["access"].(map[string]interface{})["auth_secret_ref"].(map[string]interface{})["name"].(string)

        // 4. 获取私钥 (decrypt=true)
        secret, _ := apiClient.Get(fmt.Sprintf("/api/v1/secret/%s?decrypt=true", secretRef))
        privateKey := secret["data"].(map[string]interface{})["private_key"].(string)

        // 5. 建立SSH连接
        signer, _ := ssh.ParsePrivateKey([]byte(privateKey))

        client, err := ssh.Dial("tcp", fmt.Sprintf("%s:%d", host, port), &ssh.ClientConfig{
            User: user,
            Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
        })
        if err != nil {
            return err
        }

        // 6. 启动交互式Shell
        session, _ := client.NewSession()
        session.Stdout = os.Stdout
        session.Stdin = os.Stdin
        session.Stderr = os.Stderr

        session.RequestPty("xterm", 80, 40, ssh.TerminalModes{})
        session.Shell()
        session.Wait()

        return nil
    },
}
```

### 3.4 OneQL 实现

#### 3.4.1 查询语法解析 (pkg/oneql/parser.go)
```go
package oneql

import (
    "strings"
)

// Query OneQL查询结构
type Query struct {
    Kind    string
    Filters []Filter
}

type Filter struct {
    Key      string
    Operator string  // ":", "~", ">", "<"
    Value    string
}

// Parse 解析OneQL字符串
func Parse(kind, queryStr string) (*Query, error) {
    query := &Query{Kind: kind}

    // 分割查询条件: "owner:me env:prod cpu>4"
    tokens := strings.Fields(queryStr)

    for _, token := range tokens {
        if strings.Contains(token, ":") {
            parts := strings.SplitN(token, ":", 2)
            query.Filters = append(query.Filters, Filter{
                Key:      parts[0],
                Operator: ":",
                Value:    parts[1],
            })
        } else if strings.Contains(token, ">") {
            parts := strings.SplitN(token, ">", 2)
            query.Filters = append(query.Filters, Filter{
                Key:      parts[0],
                Operator: ">",
                Value:    parts[1],
            })
        }
        // ... 支持更多操作符
    }

    return query, nil
}

// BuildSQL 生成PostgreSQL查询
func BuildSQL(query *Query) (string, []interface{}) {
    sql := "SELECT * FROM resources WHERE kind = ?"
    args := []interface{}{query.Kind}

    for _, filter := range query.Filters {
        switch filter.Operator {
        case ":":
            // metadata->>'key' = value
            sql += fmt.Sprintf(" AND metadata->>? = ?")
            args = append(args, filter.Key, filter.Value)
        case ">":
            // spec->'key' > value (需要cast)
            sql += fmt.Sprintf(" AND (spec->>?)::int > ?")
            args = append(args, filter.Key, filter.Value)
        }
    }

    return sql, args
}
```

---

## 四、扩展策略 (Phase 2预留)

### 4.1 扩展架构设计原则

**核心思想**: **面向接口编程 + 插件化架构**

Phase 1实现时遵循以下原则，确保Phase 2平滑扩展：

1. **接口优先**: 所有核心组件定义接口，实现与接口分离
2. **依赖注入**: 通过接口注入依赖，避免硬编码
3. **事件驱动**: 使用EventBus解耦，新增Driver无需修改核心代码
4. **目录预留**: 预留Phase 2目录结构，降低后期重构成本

### 4.2 关键扩展点实现对比

#### 扩展点1: Event Bus

| 特性 | Phase 1实现 | Phase 2扩展 | 兼容性 |
|------|------------|------------|--------|
| **实现** | `MemoryBus` (内存Channel) | `NATSBus` (NATS MQ) | ✅ 实现相同接口 |
| **性能** | 单机 10K msg/s | 集群 100K msg/s | - |
| **可靠性** | 进程内，重启丢失 | 持久化，自动重连 | - |
| **代码改动** | - | 仅修改初始化代码 | 零业务逻辑改动 |

**Phase 1代码** (cmd/server/main.go):
```go
// Phase 1: 使用内存Bus
eventBus := event.NewMemoryBus()
```

**Phase 2升级**:
```go
// Phase 2: 切换到NATS (仅改一行)
eventBus, _ := event.NewNATSBus("nats://localhost:4222")
```

#### 扩展点2: Resource Driver

| 特性 | Phase 1实现 | Phase 2扩展 | 兼容性 |
|------|------------|------------|--------|
| **Driver** | Docker Driver | K8s Driver, AliCloud Driver | ✅ 实现相同接口 |
| **注册** | 手动注册 | 自动发现 (插件加载) | - |
| **部署** | 单进程 | 独立进程 (gRPC通信) | 可选 |

**Phase 1代码** (cmd/server/main.go):
```go
// Phase 1: 注册Docker Driver
registry := drivers.NewDriverRegistry()
dockerDriver, _ := docker.NewDockerDriver(eventBus, secretMgr)
registry.Register(dockerDriver)
registry.StartAll(ctx)
```

**Phase 2扩展**:
```go
// Phase 2: 新增K8s Driver (无需修改核心代码)
k8sDriver, _ := kubernetes.NewK8sDriver(eventBus, secretMgr)
registry.Register(k8sDriver)  // 自动处理K8s资源

// 可选: 独立进程部署
// 通过gRPC注册远程Driver
```

#### 扩展点3: Extension Framework

Phase 2新增独立Extension服务 (Git Syncer, Pulumi):

```go
// pkg/extension/interface.go (Phase 1预留)
type Extension interface {
    Name() string
    Start(ctx context.Context) error
    Stop(ctx context.Context) error
    HandleEvent(event EventPayload) error
}

// extensions/git-syncer/main.go (Phase 2实现)
type GitSyncerExtension struct {
    eventBus event.EventBus
}

func (e *GitSyncerExtension) Start(ctx context.Context) error {
    // 订阅ResourceUpdated事件
    // 自动同步到Git仓库
}
```

### 4.3 Phase 2扩展路线图

#### 阶段划分

**Phase 2.1: GitOps扩展** (3-4周)
- [ ] Git Syncer Extension
  - 双向同步 (Git ↔ DocumentDB)
  - Webhook处理
  - Drift检测与PR提交
- [ ] EventBus升级为NATS
- [ ] Extension生命周期管理

**Phase 2.2: IaC自动化** (4-5周)
- [ ] Pulumi Extension
  - Stack管理
  - Cloud资源调和
  - Drift检测
- [ ] K8s Driver
  - Pod/Deployment管理
  - Helm集成
- [ ] Cloud Drivers
  - 阿里云 ECS/RDS/OSS
  - 天翼云资源

**Phase 2.3: 可观测性** (2-3周)
- [ ] 审计日志 (Audit Log)
- [ ] Metrics导出 (Prometheus)
- [ ] Tracing (Jaeger)
- [ ] CLI `one logs` 命令

### 4.4 迁移检查清单

Phase 1 → Phase 2升级验证：

- [ ] **接口兼容性**: 所有实现符合接口定义
- [ ] **EventBus切换**: 内存Bus → NATS无缝切换
- [ ] **Driver注册**: 新Driver注册无需修改核心代码
- [ ] **数据库兼容**: Schema无破坏性变更
- [ ] **API兼容**: RESTful API保持向后兼容
- [ ] **CLI兼容**: 命令参数保持一致

---

## 五、实施计划 (2周冲刺)

### 5.1 Week 1: 基础设施 (Foundation)

#### Day 1-2: 数据库 + API框架
- [x] 搭建PostgreSQL + 初始化Schema
- [x] Go项目初始化 (go.mod, 目录结构)
- [x] gin-gonic HTTP Router
- [x] GORM集成 + Resource Model
- [x] 健康检查接口 (`/health`)

**验收**: `curl http://localhost:8080/health` 返回200

#### Day 3: Secret Manager
- [x] 集成mozilla/sops + age
- [x] 实现Encrypt/Decrypt方法
- [x] stringData自动加密逻辑
- [x] 单元测试

**验收**: 创建Secret资源，DB中仅存密文

#### Day 4: Auth集成
- [x] OneAuth OAuth2 Client
- [x] CLI原生登录 (调用OneAuth `/api/auth/login-native`)
- [x] Token验证中间件 (调用OneAuth `/oauth/token/verify`)
- [x] Token缓存机制 (5分钟本地缓存)
- [x] RBAC Owner检查
- [x] CLI配置文件管理 (`~/.one/config`)

**详细设计**: 参见 [OneSystem_OneAuth_Integration.md](OneSystem_OneAuth_Integration.md)

**验收**:
```bash
$ one login -u user@example.com -p pass
✓ Login successful
$ cat ~/.one/config.json | jq .access_token
"ory_at_xxx..."
```

#### Day 5: Resource CRUD
- [x] `/api/v1/{kind}` CRUD接口
- [x] JSON Schema校验
- [x] 权限检查
- [x] 基础错误处理

**验收**: `one apply -f ecs.yaml` 创建资源

### 5.2 Week 2: 扩展能力 (Extensions)

#### Day 6-7: Event Bus + Docker Driver
- [x] 内存EventBus实现
- [x] Docker Driver框架
- [x] Container创建逻辑
- [x] Sidecar SSH注入

**验收**: 创建Container资源，Docker中生成业务容器+Sidecar

#### Day 8: OneQL实现
- [x] 查询语法解析器
- [x] SQL生成器
- [x] `/resources/search` 接口

**验收**: `one get ecs -q "env:prod"` 准确返回结果

#### Day 9: CLI SSH功能
- [x] `one ssh` 命令
- [x] ECS直连SSH逻辑
- [x] Container Sidecar SSH逻辑
- [x] 私钥内存处理

**验收**: `one ssh user@web-01` 成功登录

#### Day 10: 集成测试 + Demo准备
- [x] 端到端测试脚本
- [x] Demo数据准备
- [x] 文档编写
- [x] Bug修复

**验收**: 完整演示"登录 → 创建资源 → SSH访问"

---

## 五、Demo场景设计

### 5.1 Demo Story: AI竞赛平台选手工作流

#### 场景描述
选手小李参加"AI+创新大赛"，需要在平台分配的GPU服务器上训练模型。

#### 操作流程

**Step 1: 登录平台**
```bash
# 使用平台账号登录
$ one login -u xiaoli@example.com -p Pass123
✓ Login successful
✓ Token saved to ~/.one/config
```

**Step 2: 查看分配的资源**
```bash
# 查询自己的资源
$ one get ecs
NAME        IP            CPU    STATUS
gpu-node-1  192.168.1.10  8      Running
```

**Step 3: 直接SSH登录服务器**
```bash
# 无需关心IP、私钥，系统自动处理
$ one ssh ubuntu@gpu-node-1
Welcome to Ubuntu 22.04 LTS (GNU/Linux 5.15.0-1040-aws x86_64)
ubuntu@gpu-node-1:~$ nvidia-smi
+-----------------------------------------------------------------------------+
| NVIDIA-SMI 525.60.13    Driver Version: 525.60.13    CUDA Version: 12.0   |
+-----------------------------------------------------------------------------+
```

**Step 4: 创建训练容器**
```bash
# 提交容器资源定义
$ cat > train-job.yaml <<EOF
apiVersion: v1
kind: Container
metadata:
  name: model-training
spec:
  image: pytorch/pytorch:2.0-cuda11.8
  dockerHostRef:
    name: gpu-node-1
  command: ["python", "train.py"]
  env:
    - name: DATASET_URL
      value: "s3://my-bucket/data"
EOF

$ one apply -f train-job.yaml
✓ Container/model-training created
✓ Provisioning on DockerHost gpu-node-1...
✓ Sidecar SSH injected
```

**Step 5: 访问容器调试**
```bash
# SSH进入容器 (通过Sidecar)
$ one ssh onesystem@model-training
onesystem@container:~$ ps aux | grep python
root  1234  python train.py

# 验证隔离性 (无法访问宿主机)
onesystem@container:~$ ls /
bin  boot  dev  etc  home  lib  ...  # 仅容器文件系统
```

### 5.2 演示数据准备

#### 数据库初始化SQL (deploy/init.sql)
```sql
-- 插入测试用户
INSERT INTO users (username, email, oneauth_id, role) VALUES
('xiaoli', 'xiaoli@example.com', 'oauth-sub-123', 'user');

-- 插入DockerHost
INSERT INTO resources (api_version, kind, metadata, spec) VALUES
('v1', 'DockerHost',
 '{"name": "gpu-node-1", "owner": "xiaoli"}'::jsonb,
 '{"host": "192.168.1.10", "port": 2376, "protocol": "tcp"}'::jsonb
);

-- 插入ECS
INSERT INTO resources (api_version, kind, metadata, spec) VALUES
('v1', 'ECS',
 '{"name": "gpu-node-1", "owner": "xiaoli", "labels": {"env": "prod"}}'::jsonb,
 '{"provider": "aws", "public_ip": "192.168.1.10", "access": {"ssh_port": 22, "ssh_user": "ubuntu", "auth_secret_ref": {"name": "gpu-key"}}}'::jsonb
);

-- 插入SSH Key Secret (已加密)
INSERT INTO resources (api_version, kind, metadata, spec) VALUES
('v1', 'Secret',
 '{"name": "gpu-key", "owner": "xiaoli"}'::jsonb,
 '{"type": "SSHAuth", "data": {"private_key": "ENC[AES256_GCM,data:...]"}}'::jsonb
);
```

---

## 六、风险与缓解

### 6.1 技术风险

| 风险 | 影响 | 概率 | 缓解措施 |
|------|------|------|----------|
| SOPS集成复杂度超预期 | 延期2天 | 中 | Day 3预留Buffer，使用官方Example代码 |
| Docker远程API连接问题 | 核心功能受阻 | 中 | 提前验证TLS证书配置，准备SSH隧道方案 |
| OneQL查询性能不足 | 用户体验差 | 低 | GIN索引已优化，Phase 2可引入ElasticSearch |
| EventBus内存队列丢消息 | 资源创建失败 | 低 | 添加重试机制，Phase 2替换为Redis/NATS |

### 6.2 进度风险

| 风险 | 缓解措施 |
|------|----------|
| Week 1延期影响Week 2 | Day 5进行Milestone检查，及时调整范围 |
| Docker Driver开发耗时 | 准备简化版：仅创建容器，暂不实现Sidecar |

---

## 七、验收标准 (Acceptance Criteria)

### 7.1 功能验收

- [ ] **US-1.1**: CLI OAuth2登录成功率 100%
- [ ] **US-1.2**: CLI原生登录成功率 100%
- [ ] **US-2.1**: YAML资源创建成功，DB正确存储
- [ ] **US-2.2**: OneQL查询返回准确结果
- [ ] **US-3.1**: Secret加密存储，stringData自动清除
- [ ] **US-3.2**: decrypt参数正常解密Secret
- [ ] **US-4.1**: SSH直连ECS成功
- [ ] **US-4.2**: SSH访问容器Sidecar成功，隔离性验证通过

### 7.2 非功能验收

- [ ] **性能**: 1000资源查询 < 500ms (GIN索引)
- [ ] **安全**: Secret明文不落地本地磁盘
- [ ] **可维护性**: 单元测试覆盖率 > 60%
- [ ] **文档**: API文档、CLI帮助文档完整

---

## 八、后续演进 (Phase 2+)

### Phase 2: GitOps + IaC
- Git Syncer Extension (双向同步)
- Pulumi Extension (云资源调和)
- EventBus升级为NATS/Redis

### Phase 3: 多租户 + 高可用
- Group/Team资源隔离
- API Server多副本 + LB
- PostgreSQL主从复制

### Phase 4: 可观测性
- 审计日志 (Audit Log)
- Metrics (Prometheus)
- Tracing (Jaeger)

---

## 附录: 环境搭建

### 开发环境 (本地)
```bash
# 1. 启动PostgreSQL
docker run -d --name onesystem-db \
  -e POSTGRES_PASSWORD=secret \
  -p 5432:5432 postgres:15

# 2. 初始化数据库
psql -h localhost -U postgres -f deploy/init.sql

# 3. 启动API Server
go run cmd/server/main.go

# 4. 编译CLI
go build -o one cmd/cli/main.go
sudo mv one /usr/local/bin/
```

### 生产环境 (Docker Compose)
```yaml
# deploy/docker-compose.yml
version: '3.8'
services:
  db:
    image: postgres:15
    environment:
      POSTGRES_PASSWORD: ${DB_PASSWORD}
    volumes:
      - pgdata:/var/lib/postgresql/data
      - ./init.sql:/docker-entrypoint-initdb.d/init.sql

  api:
    build: .
    ports:
      - "8080:8080"
    environment:
      DB_HOST: db
      DB_PASSWORD: ${DB_PASSWORD}
      ONEAUTH_URL: ${ONEAUTH_URL}
      AGE_KEY_FILE: /secrets/age.key
    volumes:
      - ./age.key:/secrets/age.key:ro
    depends_on:
      - db

volumes:
  pgdata:
```

---

## 附录: 相关文档

### OneAuth集成
- **[OneSystem_OneAuth_Integration.md](OneSystem_OneAuth_Integration.md)** - OneAuth集成详细方案
  - CLI原生登录实现
  - Token验证中间件
  - Token缓存优化
  - 完整代码示例

### OneAuth参考文档 (外部)
位于: `D:\Work\h2os.cloud\one-auth\docs`

- **[API_DOCUMENTATION.md](../../one-auth/docs/API_DOCUMENTATION.md)** - OneAuth完整API文档
  - `/api/auth/login-native` - 原生登录接口
  - `/oauth/token/verify` - Token验证接口
  - `/api/oauth/refresh` - Token刷新接口
  - `/api/oauth/logout` - 统一登出接口

- **[CLIENT_INTEGRATION_GUIDE.md](../../one-auth/docs/CLIENT_INTEGRATION_GUIDE.md)** - 客户端集成指南
  - CLI集成示例
  - Backend Token验证
  - 性能优化建议

---

**文档版本**: v1.2
**最后更新**: 2026-01-05
**负责人**: 待定

**v1.2更新要点**:
- ✅ 项目结构预留Phase 2目录 (extensions/, syncer/, iac/)
- ✅ 定义EventBus接口，支持Phase 2切换NATS
- ✅ 定义ResourceDriver接口，支持Phase 2扩展K8s/Cloud驱动
- ✅ 新增"扩展策略"章节，说明Phase 2升级路径
- ✅ 提供扩展点实现对比与迁移检查清单
