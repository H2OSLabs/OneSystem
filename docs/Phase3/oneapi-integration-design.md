 # OneAPI Integration Design — OneSystem Extension

## 1. 目标

将 OneAPI（AI 模型网关）及其 SynWrapper（编排层）统一接入 OneSystem：

1. **身份统一**：OneAPI 使用 OneAuth 作为唯一认证源
2. **资源建模**：AI Channel / Token 纳入 KRM 声明式管理
3. **编排替代**：SynWrapper 的分配/充值/回收逻辑由 OneSystem ControllerManager 接管
4. **部署不变**：OneAPI 保持独立部署，OneSystem 通过 HTTP Driver 调用其 API

---

## 2. 架构总览

```
用户 (CLI / Console / API)
  │
  │  OneAuth Bearer Token
  ▼
┌─────────────────────────────────────────────────────┐
│  OneSystem API Server                                │
│                                                      │
│  ┌──────────┐  ┌────────────────┐  ┌──────────────┐ │
│  │ Resource  │  │ Controller     │  │ OneAPI       │ │
│  │ Handler   │→ │ Manager        │→ │ Adapter      │ │
│  │ (CRUD)   │  │ (Reconcile)    │  │ (EventBus)   │ │
│  └──────────┘  └───────┬────────┘  └──────┬───────┘ │
│                        │                   │         │
│                ┌───────┴────────┐          │         │
│                │ OneAPI Driver  │          │         │
│                │ (pkg/drivers/) │          │         │
│                └───────┬────────┘          │         │
└────────────────────────┼──────────────────┼─────────┘
                         │ HTTP              │ HTTP
                         ▼                   ▼
                ┌─────────────────────────────────────┐
                │  OneAPI Server (独立部署)              │
                │  - Channel 管理                       │
                │  - Token 管理                         │
                │  - AI 模型代理 (/v1/chat/completions) │
                │  - 用量计费                           │
                └─────────────────────────────────────┘
```

**关键决策**：
- OneAPI = "AI 资源的 IaaS Provider"，角色等同 Aliyun/Incus
- OneSystem 通过 OneAPI Driver 声明式管理 Channel 和 Token
- SynWrapper 完全淘汰，其编排逻辑迁入 Driver + Adapter

---

## 3. Phase A — 身份统一（OneAPI 侧改造）

### 3.1 现状

OneAPI 有独立的 User 表和 Session 登录机制：
- `POST /api/user/login` → Session Cookie
- `GET /api/user/token` → 访问令牌
- 用户由 OneAPI 内部管理（username/password）

### 3.2 改造方案

在 OneAPI 中新增 **OneAuth JWT 验证中间件**，不移除原有认证（双模式过渡）。

#### 3.2.1 新增中间件

```go
// middleware/oneauth.go
func OneAuthMiddleware(verifyURL string) gin.HandlerFunc {
    return func(c *gin.Context) {
        token := extractBearerToken(c)
        if token == "" {
            c.Next() // fallback 到原有 Session 认证
            return
        }

        // 调用 OneAuth POST /oauth/token/verify
        claims, err := verifyWithOneAuth(verifyURL, token)
        if err != nil {
            c.AbortWithStatusJSON(401, gin.H{"error": "invalid token"})
            return
        }

        // Shadow User: 首次看到新用户时自动创建本地记录
        user, err := ensureShadowUser(claims)
        if err != nil {
            c.AbortWithStatusJSON(500, gin.H{"error": "user sync failed"})
            return
        }

        c.Set("id", user.Id)
        c.Set("username", user.Username)
        c.Set("role", user.Role)
        c.Set("auth_source", "oneauth")
        c.Next()
    }
}
```

#### 3.2.2 Shadow User 机制

OneAPI `User` 表新增 `external_id` 字段：

```sql
ALTER TABLE users ADD COLUMN external_id VARCHAR(255) UNIQUE;
CREATE INDEX idx_users_external_id ON users(external_id);
```

映射逻辑：
```go
func ensureShadowUser(claims *OneAuthClaims) (*User, error) {
    // 1. 按 external_id (OneAuth sub) 查找
    user, err := GetUserByExternalID(claims.Sub)
    if err == nil {
        return user, nil
    }

    // 2. 不存在则创建
    return CreateUser(&User{
        Username:    claims.PreferredUsername,
        ExternalID:  claims.Sub,
        DisplayName: claims.Name,
        Email:       claims.Email,
        Role:        mapOneAuthRole(claims.Roles), // admin/user → 10/1
        Status:      1, // enabled
        Group:       "default",
    })
}
```

#### 3.2.3 OneSystem → OneAPI 服务间认证

OneSystem 的 OneAPI Driver 使用 **Service Account** 方式访问 OneAPI：

- 方案：OneAPI 中创建一个 admin 账号，Driver 使用其 Access Token
- Token 通过环境变量配置：`ONEAPI_ADMIN_TOKEN`
- 所有 Driver 请求带 `Authorization: Bearer <admin_token>` header

> 后续可升级为 OneAuth Client Credentials Grant（service-to-service），
> 当前复用 OneAPI 已有的 token 认证即可。

#### 3.2.4 配置

OneAPI 新增环境变量：
```
ONEAUTH_ENABLED=true
ONEAUTH_VERIFY_URL=https://one-auth.h2os.cloud/oauth/token/verify
ONEAUTH_DEFAULT_ROLE=1   # OneAuth 用户默认角色 (1=Common)
```

### 3.3 过渡策略

| 阶段 | 认证方式 | 说明 |
|------|---------|------|
| 过渡期 | 双模式 | OneAuth JWT 优先，fallback 到 Session |
| 稳定后 | 仅 OneAuth | 移除 `/api/user/login` 和 `/api/user/register` |

---

## 4. Phase B — KRM 资源建模

### 4.1 新增 Kind

```go
// pkg/models/kind_registry.go — 新增 3 个 Kind
{Kind: "AIChannel", Resource: "aichannels", Aliases: []string{"aichannel", "aic"}},
{Kind: "AIToken",   Resource: "aitokens",   Aliases: []string{"aitoken", "ait"}},
{Kind: "AIQuota",   Resource: "aiquotas",   Aliases: []string{"aiquota", "aiq"}},
```

### 4.2 AIChannel 资源定义

```yaml
apiVersion: v1
kind: AIChannel
metadata:
  name: openai-gpt4
  namespace: ai-prod
  labels:
    oneapi.provider: "oneapi"       # Driver 路由标识
    oneapi.type: "1"                # OneAPI channel type (1=OpenAI)
spec:
  provider: oneapi                  # 必须，Driver 路由
  type: 1                          # OneAPI channel type enum
  name: openai-gpt4                # OneAPI 侧显示名（可与 metadata.name 不同）
  key: "sk-xxx"                    # API Key（敏感字段，可引用 Secret）
  baseURL: "https://api.openai.com/v1"
  models:                          # 支持的模型列表
    - gpt-4
    - gpt-4-turbo
    - gpt-3.5-turbo
  groups:                          # Channel 组（用于多通道分配）
    - production
    - testing
  weight: 10                       # 负载均衡权重
  priority: 100                    # 优先级
  balance: 500.00                  # 余额 (USD)
  modelMapping: |                  # JSON: 模型名映射（可选）
    {"gpt-4": "gpt-4-0613"}
  systemPrompt: ""                 # 系统提示词覆盖（可选）
status:
  phase: Ready                     # Ready | Degraded | Disabled | Error
  oneapiChannelID: 42              # OneAPI 侧的 Channel ID（Driver 回写）
  balance: 487.50                  # 实际余额（从 OneAPI 同步）
  usedQuota: 6250000               # 累计消耗配额
  responseTime: 320                # 最近响应时间 (ms)
  lastTestTime: "2026-03-26T10:00:00Z"
  message: ""                      # 错误/告警信息
```

### 4.3 AIToken 资源定义

```yaml
apiVersion: v1
kind: AIToken
metadata:
  name: alice-gpt4-prod
  namespace: ai-prod
  labels:
    oneapi.provider: "oneapi"
    oneapi.mode: "single"           # single | multi
    oneapi.channelRef: "openai-gpt4" # 关联的 AIChannel（单通道模式）
    oneapi.userRef: "alice"          # 关联的用户
spec:
  provider: oneapi
  mode: single                     # single: 单通道 | multi: 多通道
  userRef: alice                   # OneAPI 用户名
  channelRef: openai-gpt4         # 引用 AIChannel 名（单通道必填）
  group: ""                        # 通道组名（多通道必填，如 "production"）
  models:                          # 可用模型
    - gpt-4
  quota: 100000                    # 分配配额（quota 单位）
  unlimitedQuota: false            # 是否无限配额
  expiredAt: "2026-06-01T00:00:00Z" # 过期时间（空=永不过期）
status:
  phase: Active                    # Active | Expired | Exhausted | Disabled | Error
  oneapiTokenID: 156              # OneAPI 侧 Token ID（Driver 回写）
  oneapiUserID: 42                # OneAPI 侧 User ID
  tokenKey: "sk-xxxxxxxx"         # 生成的 API Key（Driver 回写，敏感）
  remainQuota: 85000              # 剩余配额（定期同步）
  usedQuota: 15000                # 已用配额
  createdAt: "2026-03-20T08:00:00Z"
  lastSyncAt: "2026-03-26T10:05:00Z"
  message: ""
```

### 4.4 AIQuota 资源定义（替代 Wrapper 的渠道余额管理）

```yaml
apiVersion: v1
kind: AIQuota
metadata:
  name: openai-gpt4-capacity
  namespace: ai-prod
  labels:
    oneapi.provider: "oneapi"
    oneapi.channelRef: "openai-gpt4"
spec:
  channelRef: openai-gpt4         # 引用 AIChannel
  capacity:
    total: 1000.00                 # 总额 (USD)
    available: 487.50              # 可用 (USD)
    unit: "USD"
  quotaPerUnit: 500000             # 1 USD = 多少 quota
  alertThreshold: 50.00            # 余额低于此值告警
status:
  phase: Normal                    # Normal | Low | Exhausted
  lastRefundAt: ""
  totalAllocated: 512.50           # 已分配总额
  totalRefunded: 25.00             # 已回收总额
```

> **设计选择**：AIQuota 独立于 AIChannel，因为容量管理属于 OneSystem 侧的关注点
> （配额追踪、告警阈值、分配/回收记录），而 AIChannel 聚焦于 OneAPI 通道配置。
> 如果后期发现 AIQuota 与现有 Allocation 高度重合，可合并为 Allocation 引用 AIChannel。

---

## 5. Phase C — OneAPI Driver 实现

### 5.1 目录结构

```
pkg/drivers/oneapi/
├── driver.go       # Driver 接口实现（Reconcile/Delete）
├── client.go       # OneAPI HTTP Client
├── types.go        # 请求/响应类型
└── convert.go      # KRM ↔ OneAPI 模型转换
```

### 5.2 Driver 实现

```go
// pkg/drivers/oneapi/driver.go
package oneapi

type Driver struct {
    client *Client
}

func New(baseURL, adminToken string) *Driver {
    return &Driver{
        client: NewClient(baseURL, adminToken),
    }
}

func (d *Driver) Name() string { return "oneapi" }

func (d *Driver) Reconcile(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
    provider, _ := resource.Spec["provider"].(string)
    if provider != "oneapi" {
        return resource, false, nil
    }

    switch resource.Kind {
    case "AIChannel":
        return d.reconcileChannel(ctx, resource)
    case "AIToken":
        return d.reconcileToken(ctx, resource)
    case "AIQuota":
        return d.reconcileQuota(ctx, resource)
    default:
        return resource, false, nil
    }
}

func (d *Driver) Delete(ctx context.Context, resource *models.Resource) error {
    provider, _ := resource.Spec["provider"].(string)
    if provider != "oneapi" {
        return nil
    }

    switch resource.Kind {
    case "AIChannel":
        return d.deleteChannel(ctx, resource)
    case "AIToken":
        return d.deleteToken(ctx, resource)
    default:
        return nil
    }
}
```

### 5.3 Channel 调和逻辑

```go
func (d *Driver) reconcileChannel(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
    channelID := statusInt(resource.Status, "oneapiChannelID")

    if channelID > 0 {
        // UPDATE: 已存在，同步状态
        ch, err := d.client.GetChannelByID(ctx, channelID)
        if err != nil {
            setStatus(resource, "phase", "Error", "message", err.Error())
            return resource, true, nil
        }

        // 检查 Spec 是否有变更需要推送到 OneAPI
        if needsUpdate(resource.Spec, ch) {
            patch := buildChannelPatch(resource.Spec, ch)
            if err := d.client.UpdateChannel(ctx, patch); err != nil {
                setStatus(resource, "phase", "Error", "message", err.Error())
                return resource, true, nil
            }
        }

        // 同步 OneAPI 侧状态回 KRM
        syncChannelStatus(resource, ch)
        return resource, true, nil
    }

    // CREATE: 首次调和，创建 OneAPI Channel
    req := buildCreateChannelReq(resource.Spec)
    ch, err := d.client.CreateChannel(ctx, req)
    if err != nil {
        setStatus(resource, "phase", "Error", "message", err.Error())
        return resource, true, nil
    }

    resource.Status["oneapiChannelID"] = ch.ID
    resource.Status["phase"] = "Ready"
    return resource, true, nil
}
```

### 5.4 Token 调和逻辑（核心：替代 Wrapper AllocateSingle/Multi）

```go
func (d *Driver) reconcileToken(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
    tokenID := statusInt(resource.Status, "oneapiTokenID")

    if tokenID > 0 {
        // UPDATE: 同步状态
        token, err := d.client.GetTokenByID(ctx, userBearer, tokenID)
        if err != nil {
            setStatus(resource, "phase", "Error", "message", err.Error())
            return resource, true, nil
        }

        // 检查 Spec 变更（如 quota 增加 = 充值）
        specQuota := specFloat64(resource.Spec, "quota")
        if specQuota != float64(token.RemainQuota + token.UsedQuota) {
            // Quota 变更 → 计算 delta → 调用 UpdateToken
            delta := int64(specQuota) - (token.RemainQuota + token.UsedQuota)
            if err := d.handleQuotaChange(ctx, resource, token, delta); err != nil {
                setStatus(resource, "phase", "Error", "message", err.Error())
                return resource, true, nil
            }
        }

        syncTokenStatus(resource, token)
        return resource, true, nil
    }

    // CREATE: 新 Token 分配
    return d.createToken(ctx, resource)
}

func (d *Driver) createToken(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
    mode, _ := resource.Spec["mode"].(string)
    userRef, _ := resource.Spec["userRef"].(string)

    // 1. 确保 OneAPI 用户存在
    user, err := d.client.EnsureUser(ctx, userRef)
    if err != nil {
        setStatus(resource, "phase", "Error", "message", "user creation failed: "+err.Error())
        return resource, true, nil
    }

    // 2. 根据模式设置用户组
    switch mode {
    case "single":
        channelRef, _ := resource.Spec["channelRef"].(string)
        // 查找 AIChannel 的 oneapiChannelID → 设置 exclusive group g-<id>
        channelID, err := d.resolveChannelID(ctx, channelRef, resource.GetNamespace())
        if err != nil {
            setStatus(resource, "phase", "Error", "message", "channel not found: "+err.Error())
            return resource, true, nil
        }
        exclusiveGroup := fmt.Sprintf("g-%d", channelID)
        if err := d.client.UpdateUserGroup(ctx, user.ID, exclusiveGroup); err != nil {
            setStatus(resource, "phase", "Error", "message", "group update failed: "+err.Error())
            return resource, true, nil
        }

        // 3. 创建 Token
        token, err := d.client.CreateToken(ctx, user.Bearer, buildCreateTokenReq(resource))
        if err != nil {
            setStatus(resource, "phase", "Error", "message", err.Error())
            return resource, true, nil
        }

        // 4. 扣减 Channel 余额
        quota := specFloat64(resource.Spec, "quota")
        if err := d.deductChannelBalance(ctx, channelID, quota); err != nil {
            // Token 已创建但扣费失败 → 标记 Warning，不阻塞
            resource.Status["message"] = "token created but balance deduction failed: " + err.Error()
        }

        resource.Status["oneapiTokenID"] = token.ID
        resource.Status["oneapiUserID"] = user.ID
        resource.Status["tokenKey"] = token.ExportKey()
        resource.Status["remainQuota"] = token.RemainQuota
        resource.Status["phase"] = "Active"

    case "multi":
        group, _ := resource.Spec["group"].(string)
        if err := d.client.UpdateUserGroup(ctx, user.ID, group); err != nil {
            setStatus(resource, "phase", "Error", "message", err.Error())
            return resource, true, nil
        }
        token, err := d.client.CreateToken(ctx, user.Bearer, buildMultiTokenReq(resource))
        if err != nil {
            setStatus(resource, "phase", "Error", "message", err.Error())
            return resource, true, nil
        }

        resource.Status["oneapiTokenID"] = token.ID
        resource.Status["oneapiUserID"] = user.ID
        resource.Status["tokenKey"] = token.ExportKey()
        resource.Status["remainQuota"] = token.RemainQuota
        resource.Status["unlimitedQuota"] = token.UnlimitedQuota
        resource.Status["phase"] = "Active"
    }

    return resource, true, nil
}
```

### 5.5 Client 实现

```go
// pkg/drivers/oneapi/client.go
package oneapi

type Client struct {
    baseURL    string
    adminToken string
    httpClient *http.Client
}

func NewClient(baseURL, adminToken string) *Client {
    return &Client{
        baseURL:    strings.TrimRight(baseURL, "/"),
        adminToken: adminToken,
        httpClient: &http.Client{Timeout: 30 * time.Second},
    }
}

// Channel API
func (c *Client) GetChannelByID(ctx context.Context, id int) (*Channel, error)
func (c *Client) CreateChannel(ctx context.Context, req CreateChannelReq) (*Channel, error)
func (c *Client) UpdateChannel(ctx context.Context, patch ChannelPatch) error
func (c *Client) DeleteChannel(ctx context.Context, id int) error
func (c *Client) FindChannelByName(ctx context.Context, name string) (*Channel, error)

// User API
func (c *Client) EnsureUser(ctx context.Context, username string) (*User, error)
func (c *Client) GetUserByID(ctx context.Context, id int) (*User, error)
func (c *Client) UpdateUserGroup(ctx context.Context, userID int, group string) error

// Token API (user-scoped)
func (c *Client) CreateToken(ctx context.Context, userBearer string, req CreateTokenReq) (*Token, error)
func (c *Client) GetTokenByID(ctx context.Context, userBearer string, id int) (*Token, error)
func (c *Client) UpdateToken(ctx context.Context, userBearer string, id int, patch TokenPatch) error
func (c *Client) ListTokens(ctx context.Context, userBearer string) ([]Token, error)
func (c *Client) DeleteToken(ctx context.Context, userBearer string, id int) error
```

---

## 6. Phase C — OneAPI EventBus Adapter

### 6.1 职责

处理 Driver 无法覆盖的**事件驱动**场景：

| 事件 | 处理逻辑 |
|------|---------|
| `resource.created(AIToken)` | 日志：记录分配操作 |
| `resource.deleted(AIToken)` | 触发配额回收（refund） |
| `resource.updated(AIToken)` | 检测 phase 变化，触发相应动作 |
| `allocation.released` | 如果 Allocation 引用 AIChannel，触发容量恢复 |

### 6.2 过期回收（替代 Wrapper `tasks refund`）

**不再需要单独的定时任务**。通过两种机制覆盖：

**机制 1**：LeaseExpiryChecker（已有，2 分钟间隔）
- 扫描 AIToken 资源，检查 `spec.expiredAt < now && status.phase == Active`
- 将 phase 设为 `Expired`，触发 `resource.updated` 事件

**机制 2**：OneAPI Adapter 监听 `resource.updated`
```go
func (a *OneAPIAdapter) onResourceUpdated(ctx context.Context, event interface{}) error {
    resource := event.(*models.Resource)
    if resource.Kind != "AIToken" {
        return nil
    }

    phase := resource.Status["phase"].(string)
    if phase == "Expired" {
        return a.refundToken(ctx, resource)
    }
    return nil
}

func (a *OneAPIAdapter) refundToken(ctx context.Context, resource *models.Resource) error {
    remainQuota := toInt64(resource.Status["remainQuota"])
    if remainQuota <= 0 {
        return nil
    }

    // 1. 回收配额到 Channel
    channelRef, _ := resource.Spec["channelRef"].(string)
    if channelRef != "" {
        channelID := statusInt(resource.Status, "oneapiChannelID")
        refundUSD := float64(remainQuota) / a.quotaPerUnit
        a.driver.client.AddChannelBalance(ctx, channelID, refundUSD)
    }

    // 2. 标记 Token 已回收
    tokenID := statusInt(resource.Status, "oneapiTokenID")
    a.driver.client.UpdateToken(ctx, userBearer, tokenID, TokenPatch{
        RemainQuota: 0,
        Status:      2, // disabled
    })

    // 3. 更新 KRM 状态
    resource.Status["remainQuota"] = 0
    resource.Status["phase"] = "Refunded"
    resource.Status["refundedAt"] = time.Now().Format(time.RFC3339)

    return nil
}
```

### 6.3 Adapter 注册

```go
// pkg/extension/oneapi_adapter.go
type OneAPIAdapter struct {
    bus    eventbus.Bus
    driver *oneapi.Driver
    repo   *db.ResourceRepository
}

func NewOneAPIAdapter(bus eventbus.Bus, driver *oneapi.Driver, repo *db.ResourceRepository) *OneAPIAdapter {
    return &OneAPIAdapter{bus: bus, driver: driver, repo: repo}
}

func (a *OneAPIAdapter) Register() error {
    a.bus.Subscribe("resource.created", a.onResourceCreated)
    a.bus.Subscribe("resource.updated", a.onResourceUpdated)
    a.bus.Subscribe("resource.deleted", a.onResourceDeleted)
    return nil
}
```

---

## 7. ControllerManager 改造

### 7.1 当前问题

当前 `manager.go` 的 `handleReconcile` 使用硬编码 `if resource.Kind == "Container"` 路由。
需要改为**通用路由**，按 `spec.provider` 分发到对应 Driver。

### 7.2 改造方案

```go
// pkg/controller/manager.go — handleReconcile 改造
func (m *Manager) handleReconcile(ctx context.Context, event interface{}) error {
    resource, ok := event.(*models.Resource)
    if !ok {
        return nil
    }

    // 通用 Driver 路由：按 spec.provider 匹配
    if provider, ok := resource.Spec["provider"].(string); ok {
        if d, exists := m.drivers[provider]; exists {
            updated, modified, err := d.Reconcile(ctx, resource)
            if err != nil {
                return err
            }
            if modified && updated != nil {
                return m.repo.Update(updated)
            }
            return nil
        }
    }

    // 兼容：保留现有 Kind-based 路由（Container → docker, Machine → teleport）
    switch resource.Kind {
    case "Container":
        if d, ok := m.drivers["docker"]; ok {
            updated, modified, err := d.Reconcile(ctx, resource)
            if err != nil {
                return err
            }
            if modified && updated != nil {
                return m.repo.Update(updated)
            }
        }
    case "Machine":
        if err := m.teleport.Reconcile(ctx, resource); err != nil {
            return err
        }
    }
    return nil
}

// handleDelete 同理
func (m *Manager) handleDelete(ctx context.Context, event interface{}) error {
    resource, ok := event.(*models.Resource)
    if !ok {
        return nil
    }

    if provider, ok := resource.Spec["provider"].(string); ok {
        if d, exists := m.drivers[provider]; exists {
            return d.Delete(ctx, resource)
        }
    }

    // 兼容
    if resource.Kind == "Container" {
        if d, ok := m.drivers["docker"]; ok {
            return d.Delete(ctx, resource)
        }
    }
    return nil
}
```

---

## 8. API Server 启动注册

```go
// cmd/api-server/main.go — 新增 OneAPI 扩展注册

// --- OneAPI Driver ---
oneapiBaseURL := os.Getenv("ONEAPI_BASE_URL")  // e.g. "http://oneapi:3000"
oneapiToken := os.Getenv("ONEAPI_ADMIN_TOKEN")  // admin access token
if oneapiBaseURL != "" && oneapiToken != "" {
    oneapiDriver := oneapi.New(oneapiBaseURL, oneapiToken)
    ctrlManager.RegisterDriver(oneapiDriver)
    log.Info("OneAPI driver registered", "url", oneapiBaseURL)

    // --- OneAPI Adapter (EventBus) ---
    oneapiAdapter := extension.NewOneAPIAdapter(bus, oneapiDriver, resourceRepo)
    oneapiAdapter.Register()
    log.Info("OneAPI adapter registered")
} else {
    log.Warn("OneAPI driver not configured (ONEAPI_BASE_URL or ONEAPI_ADMIN_TOKEN missing)")
}
```

环境变量：
```
ONEAPI_BASE_URL=http://oneapi:3000
ONEAPI_ADMIN_TOKEN=sk-admin-xxx
ONEAPI_QUOTA_PER_UNIT=500000       # 可选，默认 500000
ONEAPI_USD2RMB=7                    # 可选，默认 7
```

---

## 9. Wrapper 功能映射对照表

| SynWrapper 功能 | OneSystem 替代 | 触发方式 |
|----------------|---------------|---------|
| `POST /allocate/single` | `POST /api/v1/aitokens` (mode=single) | API / CLI `one apply` |
| `POST /allocate/multi` | `POST /api/v1/aitokens` (mode=multi) | API / CLI `one apply` |
| `POST /channels/onboard` | `POST /api/v1/aichannels` | API / CLI `one apply` |
| `POST /recharge/single` | `PUT /api/v1/aitokens/{name}` (修改 spec.quota) | API / CLI `one apply` |
| `POST /tasks/refund` | 自动：LeaseExpiryChecker + OneAPIAdapter | ControllerManager 调和循环 |
| `POST /tasks/health` | Driver.Reconcile(AIChannel) 内检测连通性 | ControllerManager 调和循环 |
| `GET /users/{name}/usage` | `GET /api/v1/aitokens?labels=oneapi.userRef=alice` | 标准 KRM 列表 API |
| CSV 批量操作 | `one apply -f tokens.yaml` (多资源 YAML) | CLI 批量提交 |
| 幂等控制 (`op_id`) | KRM 天然幂等（资源按 name 唯一） | 重复 apply = update |
| Group×Model 验证 | Driver.Reconcile 内 admission 校验 | 自动 |
| Channel Balance 扣减 | Driver.createToken 内自动处理 | 自动 |

---

## 10. 使用示例

### 10.1 上架 AI 通道

```bash
one apply -f - <<'EOF'
apiVersion: v1
kind: AIChannel
metadata:
  name: openai-gpt4
  namespace: ai-prod
  labels:
    oneapi.provider: oneapi
spec:
  provider: oneapi
  type: 1
  key: "sk-proj-xxxxxxxxxxxx"
  baseURL: "https://api.openai.com/v1"
  models: ["gpt-4", "gpt-4-turbo"]
  groups: ["production"]
  weight: 10
  balance: 500.00
EOF
```

### 10.2 分配 Token（单通道）

```bash
one apply -f - <<'EOF'
apiVersion: v1
kind: AIToken
metadata:
  name: alice-gpt4
  namespace: ai-prod
  labels:
    oneapi.provider: oneapi
    oneapi.userRef: alice
spec:
  provider: oneapi
  mode: single
  userRef: alice
  channelRef: openai-gpt4
  models: ["gpt-4"]
  quota: 100000
  expiredAt: "2026-06-01T00:00:00Z"
EOF
```

### 10.3 充值（修改 quota）

```bash
one apply -f - <<'EOF'
apiVersion: v1
kind: AIToken
metadata:
  name: alice-gpt4
  namespace: ai-prod
spec:
  provider: oneapi
  mode: single
  userRef: alice
  channelRef: openai-gpt4
  models: ["gpt-4"]
  quota: 200000               # 从 100000 → 200000
  expiredAt: "2026-06-01T00:00:00Z"
EOF
```

### 10.4 查看用量

```bash
# 查看某用户所有 Token
one get aitokens -n ai-prod -l oneapi.userRef=alice

# 查看所有 Channel 状态
one get aichannels -n ai-prod
```

### 10.5 批量操作

```yaml
# batch-tokens.yaml — 多个资源写在同一文件
---
apiVersion: v1
kind: AIToken
metadata:
  name: bob-gpt4
  namespace: ai-prod
spec:
  provider: oneapi
  mode: single
  userRef: bob
  channelRef: openai-gpt4
  models: ["gpt-4"]
  quota: 50000
---
apiVersion: v1
kind: AIToken
metadata:
  name: charlie-gpt35
  namespace: ai-prod
spec:
  provider: oneapi
  mode: multi
  userRef: charlie
  group: production
  models: ["gpt-3.5-turbo"]
  quota: 100000
```

```bash
one apply -f batch-tokens.yaml
```

---

## 11. 实施计划

### Phase A: 身份打通（1-2 周）

| 步骤 | 改动位置 | 工作量 |
|------|---------|--------|
| A1. OneAPI 新增 `external_id` 字段 + migration | OneAPI `model/user.go` | 0.5d |
| A2. OneAPI 新增 OneAuth JWT 中间件 | OneAPI `middleware/oneauth.go` | 1d |
| A3. Shadow User 自动创建逻辑 | OneAPI `middleware/oneauth.go` | 0.5d |
| A4. 双模式认证路由配置 | OneAPI `router/api.go` | 0.5d |
| A5. 验证：OneAuth Token 访问 OneAPI | 集成测试 | 0.5d |

### Phase B: 资源建模 + Driver（1-2 周）

| 步骤 | 改动位置 | 工作量 |
|------|---------|--------|
| B1. 注册 AIChannel/AIToken/AIQuota Kind | `pkg/models/kind_registry.go` | 0.5d |
| B2. OneAPI Client 实现 | `pkg/drivers/oneapi/client.go` | 1.5d |
| B3. KRM ↔ OneAPI 类型转换 | `pkg/drivers/oneapi/convert.go` | 1d |
| B4. Driver.Reconcile (Channel) | `pkg/drivers/oneapi/driver.go` | 1d |
| B5. Driver.Reconcile (Token - 含分配逻辑) | `pkg/drivers/oneapi/driver.go` | 2d |
| B6. ControllerManager 通用路由改造 | `pkg/controller/manager.go` | 0.5d |
| B7. 启动注册 + 配置 | `cmd/api-server/main.go` | 0.5d |

### Phase C: Adapter + 回收 + 验证（1-2 周）

| 步骤 | 改动位置 | 工作量 |
|------|---------|--------|
| C1. OneAPI Adapter（过期回收） | `pkg/extension/oneapi_adapter.go` | 1.5d |
| C2. LeaseExpiryChecker 支持 AIToken | `pkg/controller/` | 0.5d |
| C3. 端到端测试：分配→使用→过期→回收 | 测试 | 1d |
| C4. CLI 操作文档 + 示例 YAML | docs | 0.5d |
| C5. SynWrapper 下线计划 | 运维 | 0.5d |

---

## 12. 风险与缓解

| 风险 | 影响 | 缓解 |
|------|------|------|
| OneAPI API 不稳定 / 响应慢 | Driver Reconcile 超时 | Client 设超时+重试；status 记录错误，不阻塞其他资源 |
| Token 创建成功但余额扣减失败 | 资源泄漏 | status.message 标记 warning；Adapter 定期对账 |
| OneAPI User 与 OneAuth User 映射冲突 | 认证异常 | external_id 唯一索引保证；username 冲突时加后缀 |
| 迁移期间双系统并行 | 数据不一致 | Phase A 完成前不动 Wrapper；迁移完成后 Wrapper 只读 |
| KRM 幂等与 OneAPI 有状态操作的语义差异 | 重复创建 | status 中记录 oneapiTokenID/oneapiChannelID，Reconcile 先检查是否已存在 |
