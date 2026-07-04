# OneSystem SSH CA 设计方案：step-ca + 补足方案

> 版本：v1.0 | 日期：2026-03-23
> 状态：**待确认** — 确认后进入实施
> 定位：与 Teleport 共存的独立线路，不影响现有 Teleport 功能

---

## 目录

1. [设计目标与约束](#一设计目标与约束)
2. [整体架构](#二整体架构)
3. [step-ca 服务设计](#三step-ca-服务设计)
4. [OneSystem 服务端改造](#四onesystem-服务端改造)
5. [OneSystem CLI 改造](#五onesystem-cli-改造)
6. [节点管理（注册/注销/续签）](#六节点管理)
7. [RBAC 与 Principal 管理](#七rbac-与-principal-管理)
8. [会话录制与审计（补足）](#八会话录制与审计)
9. [证书吊销策略](#九证书吊销策略)
10. [安全加固](#十安全加固)
11. [部署方案](#十一部署方案)
12. [与 Teleport 共存策略](#十二与-teleport-共存策略)
13. [代码改造清单](#十三代码改造清单)
14. [阶段性实施计划](#十四阶段性实施计划)
15. [风险与缓解](#十五风险与缓解)

---

## 一、设计目标与约束

### 1.1 核心目标

| # | 目标 | 说明 |
|---|------|------|
| G1 | OIDC SSO | 用户通过 OneAuth 统一登录，获得短期 SSH 证书 |
| G2 | SSH 证书直连 | 用户持证书直连目标节点端口 22，无代理跳转 |
| G3 | Host 证书 | 节点持 Host 证书，用户可验证节点身份（双向认证） |
| G4 | RBAC | namespace + role 映射为 SSH principal，控制访问范围 |
| G5 | 会话录制 | 终端操作审计，满足合规要求 |
| G6 | 自动创建 OS 用户 | SSH 证书登录时自动创建 Linux 用户，隔离 home 目录 |
| G7 | 与 Teleport 共存 | 两套方案并行运行，互不影响，可独立开关 |

### 1.2 设计约束

| 约束 | 说明 |
|------|------|
| 微内核架构 | 新功能通过 Extension（EventBus 订阅）接入，不侵入 handlers 层业务逻辑 |
| Go 生态 | 优先使用 Go SDK 直接集成，避免 shell exec 外部二进制 |
| 轻量部署 | step-ca 单服务 + 现有 PostgreSQL，不引入新的中间件 |
| 许可证 | 仅使用 Apache 2.0 / MIT 许可的组件 |
| 渐进迁移 | 逐节点迁移，任何时刻可回退到 Teleport 或密码模式 |

---

## 二、整体架构

### 2.1 架构总览

```
┌─────────────────────────────────────────────────────────────────────────┐
│                          用户层                                        │
│                                                                         │
│   one ssh --cert node-01          one ssh --teleport node-01 (共存)    │
│        │                                   │                            │
│        ▼                                   ▼                            │
│   ┌──────────┐                      ┌──────────────┐                   │
│   │ CLI      │                      │ CLI          │                   │
│   │ StepCA   │                      │ Teleport     │                   │
│   │ 模式     │                      │ 模式(现有)   │                   │
│   └────┬─────┘                      └──────┬───────┘                   │
│        │                                   │                            │
└────────┼───────────────────────────────────┼────────────────────────────┘
         │ POST /api/v1/sshca/cert           │ POST /api/v1/ssh/cert
         ▼                                   ▼
┌─────────────────────────────────────────────────────────────────────────┐
│                      OneSystem API Server                               │
│                                                                         │
│   ┌──────────────────┐    ┌──────────────────┐                         │
│   │ SSHCAHandler     │    │ SSHHandler        │                        │
│   │ (新增)           │    │ (现有 Teleport)   │                        │
│   └────────┬─────────┘    └──────────────────┘                         │
│            │                                                            │
│            │  Go SDK                                                    │
│            ▼                                                            │
│   ┌──────────────────┐    ┌──────────────────┐                         │
│   │ pkg/sshca/       │    │ EventBus         │                        │
│   │ client.go        │    │                  │                        │
│   └────────┬─────────┘    └────────┬─────────┘                         │
│            │                       │                                    │
│            │               ┌───────┴────────┐                          │
│            │               │ SSHCAAdapter   │                          │
│            │               │ (新增 Extension)│                          │
│            │               └───────┬────────┘                          │
└────────────┼───────────────────────┼────────────────────────────────────┘
             │                       │
             ▼                       ▼
┌──────────────────┐    ┌──────────────────────────────────────────────┐
│   step-ca        │    │          目标节点                             │
│   (SSH CA 服务)  │    │                                              │
│                  │    │  sshd (port 22)                              │
│  ┌────────────┐  │    │    TrustedUserCAKeys step_user_ca.pub       │
│  │ OIDC Prov. │  │    │    HostCertificate   ssh_host_*-cert.pub    │
│  │ (OneAuth)  │  │    │                                              │
│  ├────────────┤  │    │  PAM + asciinema (会话录制)                  │
│  │ JWK Prov.  │  │    │                                              │
│  │ (API Svr)  │  │    │  AuthorizedPrincipalsCommand (RBAC+自动建用户)│
│  ├────────────┤  │    │                                              │
│  │ SSHPOP     │  │    │  Teleport Agent (port 3022, 共存)           │
│  │ (Host续签) │  │    │                                              │
│  └────────────┘  │    └──────────────────────────────────────────────┘
└──────────────────┘
```

### 2.2 核心流程

#### 用户 SSH 登录流程

```
1. one ssh --cert node-01
2. CLI → POST /api/v1/sshca/cert {node: "node-01", ttl: "8h"}
3. API Server 验证 OneAuth token (已有 auth middleware)
4. API Server 用 JWK Provisioner 向 step-ca 请求 SSH 证书
   → step-ca POST /ssh/sign {publicKey, OTT, principals, certType: "user"}
5. step-ca 签发证书，返回给 API Server
6. API Server 返回 {private_key, cert, expires_at} 给 CLI
7. CLI 用证书直连 node-01:22 (标准 SSH)
```

#### 节点注册流程

```
1. 用户创建 VM/BareMetalServer 资源 (label: sshca=true)
2. EventBus 发布 resource.created
3. SSHCAAdapter 收到事件
4. 生成一次性 bootstrap token
5. 通过 SSH/cloud-init 在节点上：
   a. 下载 step-ca CA 公钥
   b. 签发 Host 证书
   c. 配置 sshd TrustedUserCAKeys
   d. 配置 AuthorizedPrincipalsCommand
   e. 配置 PAM 会话录制
   f. 重启 sshd
```

### 2.3 与 Teleport 共存拓扑

```
目标节点上同时运行：

  Port 22   → sshd (原生)      → step-ca 证书认证 (新)
                                → 密码认证 (现有 fallback)
  Port 3022 → Teleport Agent   → Teleport 证书认证 (现有)

两者独立，互不影响：
  - sshd 信任 step-ca User CA 公钥
  - Teleport Agent 连接 Teleport Hub
  - 用户通过 CLI flag 选择模式: --cert / --teleport / (默认密码)
```

---

## 三、step-ca 服务设计

### 3.1 Provisioner 规划

step-ca 通过 Provisioner 控制"谁能申请什么证书"。OneSystem 需要 3 个 Provisioner：

| Provisioner | 类型 | 用途 | 使用方 |
|-------------|------|------|--------|
| `oneauth` | OIDC | 用户直接通过浏览器 OIDC 登录获取证书 | CLI 直连模式（备选） |
| `onesystem-api` | JWK | API Server 代理签发用户证书 | API Server（主要模式） |
| `host-renew` | SSHPOP | Host 证书自动续签 | 节点 systemd timer |

#### 3.1.1 JWK Provisioner（主要模式）

API Server 持有 JWK 私钥，代理用户请求证书。这是**推荐的主模式**，因为：
- 用户无需与 step-ca 直接通信
- API Server 可注入额外上下文（namespace、role → principals）
- 与现有 Certificate Bridge 模式一致

```json
{
  "type": "JWK",
  "name": "onesystem-api",
  "key": {
    "use": "sig",
    "kty": "EC",
    "kid": "onesystem-api-key-001",
    "crv": "P-256",
    "alg": "ES256",
    "x": "<public-key-x>",
    "y": "<public-key-y>"
  },
  "encryptedKey": "<encrypted-private-key>",
  "claims": {
    "enableSSHCA": true,
    "minUserSSHCertDuration": "5m",
    "maxUserSSHCertDuration": "24h",
    "defaultUserSSHCertDuration": "8h",
    "minHostSSHCertDuration": "1h",
    "maxHostSSHCertDuration": "8760h",
    "defaultHostSSHCertDuration": "720h"
  }
}
```

#### 3.1.2 OIDC Provisioner（备选直连模式）

用户直接通过浏览器 OIDC 认证获取证书，跳过 API Server。适用于：
- 开发者本地快速 SSH
- API Server 不可用时的应急通道

```json
{
  "type": "OIDC",
  "name": "oneauth",
  "clientID": "onesystem-cli",
  "clientSecret": "${ONEAUTH_CLIENT_SECRET}",
  "configurationEndpoint": "https://one-auth.h2os.cloud/.well-known/openid-configuration",
  "listenAddress": ":10000",
  "admins": ["admin@h2os.cloud"],
  "domains": ["h2os.cloud"],
  "claims": {
    "enableSSHCA": true,
    "maxUserSSHCertDuration": "24h",
    "defaultUserSSHCertDuration": "8h"
  },
  "options": {
    "ssh": {
      "templateFile": "templates/ssh/oneauth.tpl"
    }
  }
}
```

#### 3.1.3 SSHPOP Provisioner（Host 证书续签）

节点使用现有 Host 证书进行续签，无需外部凭证：

```json
{
  "type": "SSHPOP",
  "name": "host-renew",
  "claims": {
    "enableSSHCA": true,
    "maxHostSSHCertDuration": "8760h",
    "defaultHostSSHCertDuration": "720h"
  }
}
```

### 3.2 SSH 证书模板

#### 3.2.1 用户证书模板 (JWK Provisioner)

API Server 在 JWT claims 中传递用户身份和权限信息：

```json
{
  "type": {{ toJson .Type }},
  "keyId": "{{ .Token.sub }}@onesystem",
  "principals": {{ toJson .Principals }},
  "criticalOptions": {},
  "extensions": {
    "permit-pty": "",
    "permit-agent-forwarding": "",
    "permit-port-forwarding": "",
    "permit-user-rc": ""
  }
}
```

#### 3.2.2 用户证书模板 (OIDC Provisioner, 直连模式)

从 OIDC token 的 groups claim 提取 principals：

```json
{
  "type": {{ toJson .Type }},
  "keyId": "{{ .Token.email }}",
  "principals": [
    {{ toJson .Token.preferred_username }}
    {{- if .Token.groups -}}
      {{- range $group := .Token.groups -}}
        , {{ toJson $group }}
      {{- end -}}
    {{- end -}}
  ],
  "criticalOptions": {},
  "extensions": {
    "permit-pty": "",
    "permit-agent-forwarding": "",
    "permit-port-forwarding": "",
    "permit-user-rc": ""
  }
}
```

### 3.3 step-ca 配置文件

```json
{
  "root": "/etc/step-ca/certs/root_ca.crt",
  "crt": "/etc/step-ca/certs/intermediate_ca.crt",
  "key": "/etc/step-ca/secrets/intermediate_ca_key",
  "address": ":8443",
  "insecureAddress": "",
  "dnsNames": ["step-ca.h2os.cloud", "localhost"],
  "logger": { "format": "text" },
  "ssh": {
    "hostKey": "/etc/step-ca/secrets/ssh_host_ca_key",
    "userKey": "/etc/step-ca/secrets/ssh_user_ca_key"
  },
  "db": {
    "type": "postgresql",
    "dataSource": "postgresql://stepca:${DB_PASSWORD}@localhost:5432/stepca?sslmode=require"
  },
  "authority": {
    "claims": {
      "minTLSCertDuration": "5m",
      "maxTLSCertDuration": "24h",
      "defaultTLSCertDuration": "24h",
      "enableSSHCA": true,
      "minUserSSHCertDuration": "5m",
      "maxUserSSHCertDuration": "24h",
      "defaultUserSSHCertDuration": "8h",
      "minHostSSHCertDuration": "1h",
      "maxHostSSHCertDuration": "8760h",
      "defaultHostSSHCertDuration": "720h"
    },
    "provisioners": [
      "... (见 3.1 节)"
    ]
  },
  "tls": {
    "cipherSuites": [
      "TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305_SHA256",
      "TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256"
    ],
    "minVersion": 1.2,
    "maxVersion": 1.3
  }
}
```

**关键配置说明**：
- 使用 PostgreSQL 作为存储（复用 OneSystem 现有 PG 实例，独立 database）
- SSH CA 密钥独立于 TLS CA 密钥
- 用户证书默认 8h，最长 24h（与 Teleport 一致）
- Host 证书默认 30 天，最长 1 年

---

## 四、OneSystem 服务端改造

### 4.1 新增 `pkg/sshca/` 包

#### 4.1.1 接口定义 `pkg/sshca/interfaces.go`

```go
package sshca

import (
    "context"
    "time"
)

// CertAuthority 定义 SSH CA 操作接口
// 支持多种后端实现（step-ca、Teleport、或未来其他 CA）
type CertAuthority interface {
    // SignUserCert 签发用户 SSH 证书
    SignUserCert(ctx context.Context, req UserCertRequest) (*CertResponse, error)

    // SignHostCert 签发主机 SSH 证书
    SignHostCert(ctx context.Context, req HostCertRequest) (*CertResponse, error)

    // RevokeSSHCert 吊销 SSH 证书（通过序列号）
    RevokeSSHCert(ctx context.Context, serial string) error

    // GetCARoots 获取 CA 公钥（用于 sshd TrustedUserCAKeys）
    GetCARoots(ctx context.Context) (*CARootsResponse, error)

    // Ping 健康检查
    Ping(ctx context.Context) error

    // Close 释放资源
    Close() error
}

type UserCertRequest struct {
    // PublicKey 用户的 SSH 公钥（wire format）
    PublicKey []byte
    // Username 用户标识（来自 OneAuth）
    Username string
    // Principals SSH 证书 principals（由 RBAC 层决定）
    Principals []string
    // TTL 证书有效期
    TTL time.Duration
    // Extensions SSH 证书扩展（可选）
    Extensions map[string]string
}

type HostCertRequest struct {
    // PublicKey 主机的 SSH 公钥（wire format）
    PublicKey []byte
    // Hostnames 主机名列表（作为 principals）
    Hostnames []string
    // TTL 证书有效期
    TTL time.Duration
}

type CertResponse struct {
    // PrivateKey SSH 私钥（PEM 格式，仅用户证书时返回）
    PrivateKey []byte
    // Certificate SSH 证书（OpenSSH 格式）
    Certificate []byte
    // ExpiresAt 过期时间
    ExpiresAt time.Time
    // Serial 证书序列号
    Serial string
}

type CARootsResponse struct {
    // UserCAPublicKey 用户 CA 公钥（authorized_keys 格式）
    UserCAPublicKey []byte
    // HostCAPublicKey 主机 CA 公钥（known_hosts 格式）
    HostCAPublicKey []byte
}
```

#### 4.1.2 step-ca 实现 `pkg/sshca/stepca.go`

```go
package sshca

import (
    "context"
    "crypto/ecdsa"
    "crypto/elliptic"
    "crypto/rand"
    "time"

    "github.com/smallstep/certificates/api"
    "github.com/smallstep/certificates/ca"
    "go.step.sm/crypto/jose"
    "go.step.sm/crypto/randutil"
)

type StepCAClient struct {
    client       *ca.Client      // step-ca Go SDK client
    caURL        string
    jwkKey       *jose.JSONWebKey // JWK Provisioner 私钥
    jwkKeyID     string           // Provisioner key ID
    provisioner  string           // Provisioner name
}

type StepCAConfig struct {
    CAURL          string // step-ca 地址, e.g. "https://step-ca.h2os.cloud:8443"
    CARootFile     string // CA 根证书路径（用于 TLS 验证）
    CARootSHA256   string // CA 根证书 SHA256 指纹（二选一）
    JWKKeyFile     string // JWK Provisioner 私钥文件路径
    JWKKeyPassword string // 私钥加密密码
    Provisioner    string // Provisioner 名称, e.g. "onesystem-api"
}
```

**关键方法实现逻辑**：

`SignUserCert`:
1. 如果 req.PublicKey 为空，生成临时 ECDSA P-256 密钥对
2. 构造 JWT token（sub=Username, aud=caURL, principals, ssh cert claims）
3. 用 JWK 私钥签名 JWT
4. 调用 `client.SSHSign(&api.SSHSignRequest{...})`
5. 返回证书 + 私钥

`SignHostCert`:
1. 构造 JWT token（sub=hostname, certType=host）
2. 调用 `client.SSHSign` 签发 Host 证书
3. 返回证书（不含私钥，Host 密钥由节点本地持有）

`GetCARoots`:
1. 调用 `client.SSHRoots()`
2. 解析返回的 user CA + host CA 公钥

### 4.2 新增 `pkg/handlers/sshca.go`

```go
package handlers

// SSHCAHandler 处理 step-ca SSH 证书请求
type SSHCAHandler struct {
    ca          sshca.CertAuthority
    nsRepo      *db.NamespaceRepository
    resourceRepo *db.ResourceRepository
}

// --- HTTP 端点 ---

// POST /api/v1/sshca/cert — 请求用户 SSH 证书
// 请求体:
//   {
//     "node": "node-01",          // 可选: 目标节点（用于审计 + 解析 principals）
//     "namespace": "team-a",      // 可选: 指定 namespace（用于解析 principals）
//     "logins": ["ubuntu"],       // 可选: 附加 OS 用户名
//     "ttl": "8h"                 // 可选: 有效期，默认 8h，最长 24h
//   }
// 响应:
//   {
//     "username": "alice",
//     "private_key": "<base64>",
//     "cert": "<base64>",
//     "expires_at": "2026-03-24T02:00:00Z",
//     "serial": "1234567890",
//     "ca_mode": "stepca"         // 标识证书来源
//   }
func (h *SSHCAHandler) GenerateCert(c *gin.Context) { ... }

// GET /api/v1/sshca/health — 健康检查
func (h *SSHCAHandler) HealthCheck(c *gin.Context) { ... }

// GET /api/v1/sshca/ca-keys — 获取 CA 公钥（用于节点配置）
// 响应:
//   {
//     "user_ca_public_key": "ecdsa-sha2-nistp256 AAAA...",
//     "host_ca_public_key": "ecdsa-sha2-nistp256 AAAA..."
//   }
func (h *SSHCAHandler) GetCAKeys(c *gin.Context) { ... }

// POST /api/v1/sshca/host-cert — 签发 Host 证书（内部/管理员接口）
func (h *SSHCAHandler) GenerateHostCert(c *gin.Context) { ... }
```

**Principal 解析逻辑**（`GenerateCert` 内部）：

```
1. 从 auth middleware 获取 user_id, username
2. 如果指定了 namespace:
   a. 查询 NamespaceRepository 获取用户在该 namespace 的角色
   b. 生成 principals: [username, "ns-<namespace>-<role>"]
3. 如果指定了 node:
   a. 查询 ResourceRepository 获取节点所属 namespace
   b. 查询用户在该 namespace 的角色
   c. 生成 principals: [username, "ns-<namespace>-<role>"]
4. 如果都没指定:
   a. 查询用户所有 namespace 成员关系
   b. 生成 principals: [username, "ns-<ns1>-<role1>", "ns-<ns2>-<role2>", ...]
5. 追加 logins 中的附加用户名（如 ubuntu, root）
6. 调用 ca.SignUserCert(principals=上述列表)
```

### 4.3 新增 `pkg/extension/sshca_adapter.go`

```go
package extension

// SSHCAAdapter 通过 EventBus 自动管理节点 SSH CA 配置
// 与 TeleportAdapter 完全独立，订阅相同事件但执行不同逻辑
type SSHCAAdapter struct {
    bus        eventbus.Bus
    ca         sshca.CertAuthority
    nodeSetup  *NodeSetupService  // SSH 远程配置节点
}
```

**事件处理**：

| 事件 | 动作 |
|------|------|
| `resource.created` (label `sshca=true`) | 1. 签发 Host 证书<br>2. SSH 到节点部署 sshd 配置<br>3. 部署 CA 公钥 + principals 配置（含自动创建用户逻辑）<br>4. 部署会话录制 PAM 配置<br>5. 部署过期用户清理 cron<br>6. 重启 sshd |
| `resource.deleted` (label `sshca=true`) | 1. 吊销 Host 证书<br>2. （可选）清理节点配置 |
| `namespace.member_added` | 1. 更新相关节点的 principal 映射<br>（通过 AuthorizedPrincipalsCommand 动态查询，无需推送） |
| `namespace.member_removed` | 1. 同上（动态查询自动生效） |

**与 TeleportAdapter 隔离**：
- 通过 label `sshca=true` 触发，Teleport 通过 `teleport=true` 触发
- 同一节点可同时带两个 label，两套系统并行工作
- 两个 Adapter 订阅同一 EventBus 事件，但各自过滤、互不干扰

### 4.4 API Server 初始化改造

`cmd/api-server/main.go` 新增初始化块（与 Teleport 并列）：

```go
// === step-ca SSH CA (独立于 Teleport) ===
var sshcaHandler *handlers.SSHCAHandler
stepCAURL := os.Getenv("STEP_CA_URL")
stepCAJWKKey := os.Getenv("STEP_CA_JWK_KEY_FILE")
stepCAJWKPassword := os.Getenv("STEP_CA_JWK_PASSWORD")
stepCARootSHA256 := os.Getenv("STEP_CA_ROOT_SHA256")

if stepCAURL != "" && stepCAJWKKey != "" {
    stepCAClient, err := sshca.NewStepCAClient(sshca.StepCAConfig{
        CAURL:          stepCAURL,
        CARootSHA256:   stepCARootSHA256,
        JWKKeyFile:     stepCAJWKKey,
        JWKKeyPassword: stepCAJWKPassword,
        Provisioner:    "onesystem-api",
    })
    if err != nil {
        log.Printf("Warning: Failed to initialize step-ca client: %v", err)
    } else {
        sshcaHandler = handlers.NewSSHCAHandler(stepCAClient, nsRepo, repo)
        log.Printf("step-ca SSH CA initialized (URL: %s)", stepCAURL)

        // 注册 SSHCAAdapter (EventBus)
        sshcaAdapter := extension.NewSSHCAAdapter(bus, stepCAClient)
        if err := sshcaAdapter.Register(); err != nil {
            log.Printf("Warning: Failed to register SSHCA adapter: %v", err)
        }
    }
}

// 路由注册（与现有 /ssh 并列）
if sshcaHandler != nil {
    sshcaGroup := v1.Group("/sshca")
    sshcaGroup.Use(authMiddleware.RequireAuth())
    {
        sshcaGroup.POST("/cert", sshcaHandler.GenerateCert)
        sshcaGroup.GET("/health", sshcaHandler.HealthCheck)
        sshcaGroup.GET("/ca-keys", sshcaHandler.GetCAKeys)
        sshcaGroup.POST("/host-cert", sshcaHandler.GenerateHostCert) // 管理员
    }
}

// === Teleport (现有，完全不变) ===
// ... existing teleport initialization ...
```

**环境变量**：

| 变量 | 说明 | 示例 |
|------|------|------|
| `STEP_CA_URL` | step-ca 服务地址 | `https://step-ca.h2os.cloud:8443` |
| `STEP_CA_ROOT_SHA256` | CA 根证书 SHA256 指纹 | `abc123...` |
| `STEP_CA_JWK_KEY_FILE` | JWK Provisioner 私钥路径 | `/etc/onesystem/stepca-jwk.key` |
| `STEP_CA_JWK_PASSWORD` | JWK 私钥密码 | `(from secrets manager)` |
| `STEP_CA_PROVISIONER` | Provisioner 名称 | `onesystem-api` |

---

## 五、OneSystem CLI 改造

### 5.1 SSH 命令扩展

`cmd/one/commands/ssh.go` 新增 `--cert` flag：

```
one ssh node-01                   # 默认: 密码模式（现有）
one ssh --teleport node-01        # Teleport 证书模式（现有）
one ssh --cert node-01            # step-ca 证书模式（新增）
one ssh --cert --ns team-a node-01  # 指定 namespace 获取证书
```

### 5.2 新增 CLI 方法

`pkg/cli/client.go` 新增：

```go
// RequestSSHCACert 通过 step-ca 请求 SSH 证书
func (c *Client) RequestSSHCACert(req SSHCACertRequest) (*SSHCACertResponse, error) {
    // POST /api/v1/sshca/cert
}

type SSHCACertRequest struct {
    Node      string   `json:"node,omitempty"`
    Namespace string   `json:"namespace,omitempty"`
    Logins    []string `json:"logins,omitempty"`
    TTL       string   `json:"ttl,omitempty"`
}

type SSHCACertResponse struct {
    Username   string `json:"username"`
    PrivateKey string `json:"private_key"`  // base64
    Cert       string `json:"cert"`         // base64
    ExpiresAt  string `json:"expires_at"`
    Serial     string `json:"serial"`
    CAMode     string `json:"ca_mode"`      // "stepca"
}
```

### 5.3 SSH 连接流程

`runStepCASSHSession` 函数逻辑：

```
1. 调用 client.RequestSSHCACert(node, namespace, logins, ttl)
2. Base64 解码 private_key + cert
3. 解析 SSH 私钥 + 证书
4. 创建 ssh.CertSigner(cert, signer)
5. 从证书 ValidPrincipals 中选取登录用户
6. 连接 target-host:22 (标准 SSH 端口，非 Teleport 的 3022)
7. 复用现有 runSSHSessionOnConn (PTY, keepalive, SFTP tunnel)
```

**与 Teleport 模式的区别**：
- 连接端口：22（标准 SSH）vs 3022（Teleport agent）
- 证书来源：`/api/v1/sshca/cert` vs `/api/v1/ssh/cert`
- 其他完全一致（PTY、keepalive、SFTP tunnel 复用）

---

## 六、节点管理

### 6.1 节点初始化（首次注册）

节点初始化由 `SSHCAAdapter.onResourceCreated` 触发，通过 SSH 远程执行：

#### 6.1.1 初始化脚本 `scripts/setup-node-stepca.sh`

```bash
#!/bin/bash
# 由 SSHCAAdapter 通过 SSH 推送并执行
# 参数: $1=CA_URL $2=CA_FINGERPRINT $3=HOSTNAME $4=HOST_CERT_TOKEN $5=API_URL

set -euo pipefail

CA_URL="$1"
CA_FINGERPRINT="$2"
HOSTNAME="$3"
HOST_CERT_TOKEN="$4"
API_URL="$5"

# 1. 安装 step CLI
if ! command -v step &> /dev/null; then
    curl -sL https://dl.smallstep.com/install-step.sh | bash
fi

# 2. 信任 CA 根证书
step ca bootstrap --ca-url "$CA_URL" --fingerprint "$CA_FINGERPRINT" --install

# 3. 获取 User CA 公钥 (用于 sshd TrustedUserCAKeys)
step ssh config --roots > /etc/ssh/step_user_ca.pub

# 4. 签发 Host 证书
step ssh certificate "$HOSTNAME" /etc/ssh/ssh_host_ecdsa_key.pub \
    --host --sign --provisioner "onesystem-api" \
    --token "$HOST_CERT_TOKEN" \
    --no-password --insecure

# 5. 部署 AuthorizedPrincipalsCommand 脚本（含自动创建用户）
cat > /usr/local/bin/onesystem-principals.sh << 'SCRIPT'
#!/bin/bash
# AuthorizedPrincipalsCommand: 查询允许的 principals + 自动创建 OS 用户
# 由 sshd 在证书认证时调用，参数 %u = 请求登录的用户名
USER="$1"

# --- 自动创建 OS 用户 ---
if ! id "$USER" &>/dev/null; then
    useradd -m -s /bin/bash "$USER" 2>/dev/null
    # 将用户加入 ssh-users 组（可选，用于统一管理）
    groupadd -f ssh-users 2>/dev/null
    usermod -aG ssh-users "$USER" 2>/dev/null
    # 设置 home 目录权限
    chmod 750 "/home/$USER" 2>/dev/null
    logger -t onesystem-ssh "Auto-created OS user: $USER"
fi

# --- 查询 OneSystem API 获取允许的 principals ---
MACHINE_TOKEN=$(cat /etc/onesystem/machine-token 2>/dev/null || echo "")
ONESYSTEM_API=$(cat /etc/onesystem/api-url 2>/dev/null || echo "")
if [ -n "$MACHINE_TOKEN" ] && [ -n "$ONESYSTEM_API" ]; then
    RESULT=$(curl -sf --connect-timeout 2 --max-time 5 \
        "${ONESYSTEM_API}/api/v1/sshca/principals/${USER}?node=$(hostname)" \
        -H "Authorization: MachineToken ${MACHINE_TOKEN}" 2>/dev/null)
    if [ -n "$RESULT" ]; then
        echo "$RESULT" | tr ',' '\n'
        exit 0
    fi
fi
# Fallback: API 不可达时，允许同名用户
echo "$USER"
SCRIPT
chmod +x /usr/local/bin/onesystem-principals.sh

# 6. 配置 sshd
cat > /etc/ssh/sshd_config.d/onesystem-stepca.conf << SSHD
# OneSystem step-ca SSH CA Configuration
TrustedUserCAKeys /etc/ssh/step_user_ca.pub
HostCertificate /etc/ssh/ssh_host_ecdsa_key-cert.pub

AuthorizedPrincipalsCommand /usr/local/bin/onesystem-principals.sh %u
AuthorizedPrincipalsCommandUser nobody

# 保留密码认证作为 fallback
PasswordAuthentication yes
SSHD

# 7. 部署会话录制 (asciinema)
if ! command -v asciinema &> /dev/null; then
    apt-get install -y asciinema || yum install -y asciinema || true
fi

mkdir -p /var/log/ssh-sessions
chmod 1777 /var/log/ssh-sessions

cat > /usr/local/bin/ssh-session-wrapper.sh << 'WRAPPER'
#!/bin/bash
SESSION_DIR="/var/log/ssh-sessions"
SESSION_FILE="${SESSION_DIR}/${USER}-$(date +%Y%m%d-%H%M%S)-$$.cast"
if command -v asciinema &> /dev/null; then
    exec asciinema rec --stdin -q "$SESSION_FILE" -c "${SHELL:-/bin/bash} -l"
else
    exec ${SHELL:-/bin/bash} -l
fi
WRAPPER
chmod +x /usr/local/bin/ssh-session-wrapper.sh

# 通过 PAM 启用会话录制
if ! grep -q "ssh-session-wrapper" /etc/pam.d/sshd 2>/dev/null; then
    echo "session optional pam_exec.so type=open_session /usr/local/bin/ssh-session-wrapper.sh" \
        >> /etc/pam.d/sshd
fi

# 8. 重启 sshd
systemctl restart sshd

echo "OneSystem step-ca node setup complete: $HOSTNAME"
```

### 6.2 Host 证书自动续签

通过 systemd timer 定期续签，使用 SSHPOP provisioner：

```ini
# /etc/systemd/system/step-ssh-renew.service
[Unit]
Description=Renew SSH Host Certificate via step-ca

[Service]
Type=oneshot
ExecStart=/usr/bin/step ssh renew \
    /etc/ssh/ssh_host_ecdsa_key-cert.pub \
    /etc/ssh/ssh_host_ecdsa_key \
    --force
ExecStartPost=/usr/bin/systemctl restart sshd

# /etc/systemd/system/step-ssh-renew.timer
[Unit]
Description=Renew SSH Host Certificate Timer

[Timer]
OnCalendar=weekly
RandomizedDelaySec=3600
Persistent=true

[Install]
WantedBy=timers.target
```

### 6.3 自动创建 OS 用户

#### 6.3.1 与 Teleport 对比

| 维度 | Teleport | step-ca 方案 |
|------|----------|-------------|
| 实现层 | CA 内置 (`create_host_user_mode: keep`) | 节点 sshd `AuthorizedPrincipalsCommand` 脚本 |
| 触发时机 | Teleport Agent 处理 SSH 连接时 | sshd 调用 principals 脚本时 |
| 用户保留 | 可配置 `keep` / `drop` | 创建后永久保留（可定期清理） |
| Home 目录 | 自动创建 | `useradd -m` 自动创建 |
| 默认 Shell | 可配置 | `/bin/bash`（脚本中指定） |
| 效果 | **完全等价** | **完全等价** |

#### 6.3.2 实现机制

自动创建用户集成在 `AuthorizedPrincipalsCommand` 脚本中（`/usr/local/bin/onesystem-principals.sh`），在 sshd 验证证书时自动触发：

```
用户 SSH 登录 (证书认证)
    ↓
sshd 调用 AuthorizedPrincipalsCommand /usr/local/bin/onesystem-principals.sh <username>
    ↓
脚本检查: id <username> 是否存在？
    ├── 不存在 → useradd -m -s /bin/bash <username>
    │            加入 ssh-users 组
    │            设置 home 权限 750
    │            写 syslog 审计
    └── 存在 → 跳过
    ↓
继续查询 principals（正常流程）
    ↓
sshd 完成认证 → 用户登录到已创建的账户
```

#### 6.3.3 安全考虑

| 风险 | 缓解 |
|------|------|
| 任意用户名创建 | 仅在 sshd 证书认证流程中触发，前提是持有有效 CA 证书 |
| 用户堆积 | 定时清理脚本：删除 30 天未登录的 ssh-users 组成员 |
| 权限隔离 | 新用户默认无 sudo 权限；home 目录 750 隔离 |
| 审计追溯 | 创建事件写入 syslog，可被日志收集系统采集 |

#### 6.3.4 可选：定期清理过期用户

```bash
# /etc/cron.weekly/cleanup-ssh-users
#!/bin/bash
# 清理 30 天未登录的自动创建用户
for user in $(getent group ssh-users | cut -d: -f4 | tr ',' '\n'); do
    LAST_LOGIN=$(lastlog -u "$user" 2>/dev/null | tail -1 | awk '{print $4, $5, $6, $7}')
    if [ "$LAST_LOGIN" = "**Never logged in**" ] || \
       [ "$(date -d "$LAST_LOGIN" +%s 2>/dev/null)" -lt "$(date -d '30 days ago' +%s)" ]; then
        userdel -r "$user" 2>/dev/null
        logger -t onesystem-ssh "Cleaned up inactive user: $user"
    fi
done
```

### 6.4 节点注销

`SSHCAAdapter.onResourceDeleted`：
1. 调用 `ca.RevokeSSHCert(hostCertSerial)` 吊销 Host 证书
2. （可选）SSH 到节点清理配置文件

---

## 七、RBAC 与 Principal 管理

### 7.1 Principal 命名规范

```
用户名级:      alice                    # 用户自己的同名账户
Namespace级:   ns-team-a-admin          # team-a namespace 的 admin 角色
Namespace级:   ns-team-a-editor         # team-a namespace 的 editor 角色
Namespace级:   ns-team-a-viewer         # team-a namespace 的 viewer 角色
通用登录名:    ubuntu, root, deploy     # 按需添加的 OS 用户名
```

### 7.2 节点侧 Principal 授权

节点通过 `AuthorizedPrincipalsCommand` 动态查询 OneSystem API：

```
用户 SSH 登录 → sshd 收到证书 → 调用 AuthorizedPrincipalsCommand
                                      ↓
                               /usr/local/bin/onesystem-principals.sh ubuntu
                                      ↓
                               查询 OneSystem API:
                               GET /api/v1/sshca/principals/ubuntu?node=node-01
                                      ↓
                               返回允许的 principals:
                               ns-team-a-admin
                               ns-team-a-editor
                               alice
                                      ↓
                               sshd 检查证书 principals 是否包含返回列表中的任一值
                               → 匹配则允许登录
```

### 7.3 API 端点 `GET /api/v1/sshca/principals/:login`

```
请求: GET /api/v1/sshca/principals/ubuntu?node=node-01
认证: MachineToken (节点级别的服务令牌)

响应:
{
  "principals": [
    "ns-team-a-admin",
    "ns-team-a-editor",
    "alice",
    "bob"
  ]
}

逻辑:
1. 根据 node 查找资源，获取所属 namespace
2. 查询该 namespace 的所有成员
3. 按角色生成 principal 列表
4. 加上成员的 username
5. 返回去重列表
```

### 7.4 Principal 流转全图

```
┌─────────────────────────────────────────────────────────────┐
│  OneAuth                                                     │
│  用户: alice, 角色: namespace team-a admin                   │
└───────────────────┬─────────────────────────────────────────┘
                    │ OneAuth token
                    ▼
┌─────────────────────────────────────────────────────────────┐
│  OneSystem API Server                                        │
│                                                               │
│  1. 验证 token → 获取 user_id="alice"                        │
│  2. 查询 namespace 成员关系 → team-a, role=admin             │
│  3. 构造 principals: ["alice", "ns-team-a-admin"]            │
│  4. 请求 step-ca 签发证书 (principals=上述列表)              │
└───────────────────┬─────────────────────────────────────────┘
                    │ SSH 证书 (principals: alice, ns-team-a-admin)
                    ▼
┌─────────────────────────────────────────────────────────────┐
│  目标节点 sshd                                               │
│                                                               │
│  1. 收到证书，提取 principals: [alice, ns-team-a-admin]      │
│  2. 调用 AuthorizedPrincipalsCommand ubuntu                  │
│  3. 查询 API → 返回允许的 principals:                        │
│     [ns-team-a-admin, ns-team-a-editor, alice, bob]          │
│  4. 交集: {alice, ns-team-a-admin} ∩ {ns-team-a-admin, ...} │
│     = {alice, ns-team-a-admin} → 非空 → 允许登录             │
└─────────────────────────────────────────────────────────────┘
```

### 7.5 降级方案（API 不可达时）

如果 `AuthorizedPrincipalsCommand` 查询 API 失败：
- 脚本 fallback 输出请求的用户名本身（`echo "$USER"`）
- 证书中如果包含同名 principal，仍可登录
- 保证基本 SSH 可用性，不因 API 故障完全阻断

---

## 八、会话录制与审计

### 8.1 技术选型：asciinema

| 方案 | 格式 | 可搜索 | 浏览器回放 | 压缩 | 选择理由 |
|------|------|:------:|:--------:|:----:|---------|
| **asciinema** | asciicast v2 (JSON) | ✅ | ✅ | ✅ (gzip) | JSON 格式可搜索、轻量、生态好 |
| ovh-ttyrec | ttyrec (二进制) | ❌ | 需转换 | ✅ (zstd) | 更适合高合规场景，但格式不便检索 |
| script | typescript | ❌ | ❌ | ❌ | 太简陋 |

### 8.2 录制架构

```
SSH 登录 → sshd → PAM session → ForceCommand / pam_exec
                                       ↓
                               asciinema rec → /var/log/ssh-sessions/<user>-<ts>.cast
                                       ↓
                               用户交互（正常 shell）
                                       ↓
                               退出 → 录制结束
                                       ↓
                               定时任务收集 .cast 文件
                                       ↓
                               上传到 OneSystem 中心存储
```

### 8.3 录制文件收集

**方案：节点 cron + OneSystem API 上传**

```bash
# /etc/cron.d/onesystem-session-upload
*/30 * * * * root /usr/local/bin/upload-sessions.sh
```

```bash
#!/bin/bash
# /usr/local/bin/upload-sessions.sh
SESSION_DIR="/var/log/ssh-sessions"
API_URL="${ONESYSTEM_API:-https://api.h2os.cloud}"
TOKEN=$(cat /etc/onesystem/machine-token)

for f in "$SESSION_DIR"/*.cast; do
    [ -f "$f" ] || continue
    # 跳过正在录制的文件（最近 60s 内修改）
    if [ "$(find "$f" -mmin -1 2>/dev/null)" ]; then
        continue
    fi
    # 上传
    if curl -sf -X POST "${API_URL}/api/v1/sshca/sessions" \
        -H "Authorization: MachineToken ${TOKEN}" \
        -F "file=@${f}" \
        -F "node=$(hostname)" ; then
        rm -f "$f"
    fi
done
```

### 8.4 OneSystem 审计 API（后续实现）

| 端点 | 说明 |
|------|------|
| `POST /api/v1/sshca/sessions` | 上传会话录制文件 |
| `GET /api/v1/sshca/sessions` | 查询会话列表（按用户/节点/时间筛选） |
| `GET /api/v1/sshca/sessions/:id` | 获取会话详情 |
| `GET /api/v1/sshca/sessions/:id/replay` | 获取录制文件（asciinema 格式） |

---

## 九、证书吊销策略

### 9.1 策略：短期证书 + KRL 应急

SSH 证书无标准 OCSP/CRL 机制，采用组合策略：

| 层 | 机制 | 说明 |
|----|------|------|
| 常规 | 短期证书 (8h) | 证书自然过期，无需主动吊销 |
| 应急 | OpenSSH KRL | 紧急吊销时，将证书序列号加入 KRL 并分发到节点 |
| 被动 | step-ca revoke | 阻止通过 SSHPOP 续签已吊销证书 |

### 9.2 KRL 管理

```bash
# 创建空 KRL
ssh-keygen -k -f /etc/ssh/revoked_keys

# 添加吊销证书
ssh-keygen -k -u -f /etc/ssh/revoked_keys /path/to/revoked_cert.pub

# sshd 配置
RevokedKeys /etc/ssh/revoked_keys
```

**KRL 分发**：通过 `SSHCAAdapter` 在吊销事件发生时，SSH 推送更新后的 KRL 到所有节点。

### 9.3 吊销流程

```
1. 管理员调用: DELETE /api/v1/sshca/cert/:serial
2. API Server:
   a. 调用 step-ca revoke(serial) — 阻止续签
   b. 将 serial 加入中心 KRL 文件
   c. EventBus 发布 "sshca.cert_revoked" 事件
3. SSHCAAdapter 收到事件:
   a. SSH 推送更新后的 KRL 到所有节点
   b. 节点 sshd 自动加载新 KRL（无需重启）
```

---

## 十、安全加固

### 10.1 CA 密钥保护

| 层级 | 措施 |
|------|------|
| 存储 | CA 私钥加密存储，启动时通过 `--password-file` 解密 |
| 隔离 | step-ca 运行在独立用户 `step`，systemd 安全加固 |
| 审计 | 所有证书签发记录在 step-ca 日志 + OneSystem 审计日志 |
| 备份 | 根 CA 密钥离线备份，中间 CA 密钥定期轮换 |

**进阶（Phase 后续）**：集成 KMS（如 AWS KMS 或 YubiKey）保护 CA 私钥：

```json
{
  "key": "awskms:key-id=<key-id>",
  "kms": { "type": "awskms", "uri": "awskms:region=ap-east-1" },
  "ssh": {
    "hostKey": "awskms:key-id=<host-key-id>",
    "userKey": "awskms:key-id=<user-key-id>"
  }
}
```

### 10.2 API Server JWK 密钥保护

- JWK 私钥文件权限 `0600`，仅 API Server 进程用户可读
- 密码从环境变量或 Secret Manager 注入，不落盘
- 定期轮换 JWK 密钥对（step-ca 支持多 key 同时生效）

### 10.3 节点 Machine Token

- 每个节点生成唯一 Machine Token，存储在 `/etc/onesystem/machine-token`
- 权限 `0600`，仅 root 可读
- 用于 `AuthorizedPrincipalsCommand` 查询 API 和会话录制上传
- Token 在节点注册时由 `SSHCAAdapter` 生成并推送

### 10.4 证书安全配置

| 参数 | 值 | 说明 |
|------|-----|------|
| 用户证书默认 TTL | 8h | 工作日一天内过期 |
| 用户证书最大 TTL | 24h | 防止长期证书 |
| Host 证书默认 TTL | 30 天 | 月度自动续签 |
| 证书算法 | ECDSA P-256 | 性能与安全平衡 |
| Extensions | permit-pty, agent-fwd, port-fwd | 按需启用 |

---

## 十一、部署方案

### 11.1 step-ca 部署

**位置**：与 OneSystem API Server 同机部署（初期），或独立节点

```bash
# 1. 安装 step-ca
curl -sL https://dl.smallstep.com/install-step-ca.sh | bash

# 2. 初始化 CA (启用 SSH)
step ca init \
    --name "OneSystem SSH CA" \
    --dns "step-ca.h2os.cloud,localhost" \
    --address ":8443" \
    --provisioner "admin" \
    --ssh

# 3. 配置 PostgreSQL 存储
# 编辑 ca.json，将 db.type 改为 "postgresql"

# 4. 添加 JWK Provisioner
step ca provisioner add onesystem-api --type JWK --ssh \
    --create \
    --password-file /etc/step-ca/jwk-password.txt

# 5. 添加 OIDC Provisioner
step ca provisioner add oneauth --type OIDC --ssh \
    --client-id "onesystem-cli" \
    --client-secret "<secret>" \
    --configuration-endpoint "https://one-auth.h2os.cloud/.well-known/openid-configuration" \
    --domain "h2os.cloud"

# 6. 添加 SSHPOP Provisioner (Host 续签)
step ca provisioner add host-renew --type SSHPOP --ssh

# 7. 启动 systemd 服务
sudo systemctl enable --now step-ca
```

### 11.2 systemd 服务

```ini
[Unit]
Description=step-ca SSH CA for OneSystem
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
Type=simple
User=step
Group=step
Environment=STEPPATH=/etc/step-ca
ExecStart=/usr/bin/step-ca /etc/step-ca/config/ca.json --password-file /etc/step-ca/password.txt
Restart=on-failure
RestartSec=5

# 安全加固
NoNewPrivileges=yes
ProtectSystem=full
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ReadWriteDirectories=/etc/step-ca/db

[Install]
WantedBy=multi-user.target
```

### 11.3 目录结构

```
deploy/step-ca/
├── ca.json                    # step-ca 主配置
├── templates/
│   └── ssh/
│       ├── onesystem-api.tpl  # JWK Provisioner 用户证书模板
│       └── oneauth.tpl        # OIDC Provisioner 用户证书模板
├── step-ca.service            # systemd unit
├── step-ssh-renew.service     # Host 证书续签 service
├── step-ssh-renew.timer       # Host 证书续签 timer
└── README.md

scripts/
├── setup-stepca-server.sh     # step-ca 服务端安装脚本
├── setup-node-stepca.sh       # 节点初始化脚本
└── upload-sessions.sh         # 会话录制上传脚本
```

### 11.4 HA 演进（后续）

初期单实例足够。需要 HA 时：

```
                    Load Balancer (:8443)
                    /                    \
            step-ca instance A      step-ca instance B
                    \                    /
                     PostgreSQL (共享)
```

- 使用 PostgreSQL 后端（已配置），直接水平扩展
- 多实例共享同一 DB，自动处理并发
- 负载均衡器健康检查：`GET /health`

---

## 十二、与 Teleport 共存策略

### 12.1 共存原则

| 维度 | step-ca 线 | Teleport 线 | 冲突否 |
|------|-----------|-------------|:------:|
| SSH 端口 | 22 (标准 sshd) | 3022 (Teleport agent) | ❌ |
| API 路由 | `/api/v1/sshca/*` | `/api/v1/ssh/*` | ❌ |
| CLI flag | `--cert` | `--teleport` | ❌ |
| 环境变量 | `STEP_CA_*` | `TELEPORT_*` | ❌ |
| EventBus 触发 | label `sshca=true` | label `teleport=true` | ❌ |
| 节点配置文件 | `/etc/ssh/sshd_config.d/onesystem-stepca.conf` | Teleport agent 独立配置 | ❌ |
| CA 信任 | `TrustedUserCAKeys /etc/ssh/step_user_ca.pub` | Teleport 内部 CA | ❌ |
| 代码包 | `pkg/sshca/` | `pkg/teleport/` | ❌ |
| Extension | `sshca_adapter.go` | `teleport_adapter.go` | ❌ |

### 12.2 共存节点配置

同一节点可同时支持两种模式：

```
# /etc/ssh/sshd_config.d/onesystem-stepca.conf (step-ca 线)
TrustedUserCAKeys /etc/ssh/step_user_ca.pub
HostCertificate /etc/ssh/ssh_host_ecdsa_key-cert.pub
AuthorizedPrincipalsCommand /usr/local/bin/onesystem-principals.sh %u
AuthorizedPrincipalsCommandUser nobody

# Teleport Agent 独立运行 (port 3022)
# /etc/teleport.yaml (不影响 sshd)
```

### 12.3 迁移路径

```
阶段 0 (当前)    : 全量 Teleport
                    └─ one ssh --teleport node

阶段 1 (验证)    : Teleport + step-ca 测试节点
                    ├─ one ssh --teleport node   (全部节点)
                    └─ one ssh --cert test-node   (1-2 测试节点)

阶段 2 (灰度)    : 全节点双模式
                    ├─ one ssh --teleport node   (仍可用)
                    └─ one ssh --cert node        (全部节点)

阶段 3 (切换)    : step-ca 为主，Teleport 保留
                    ├─ one ssh --cert node        (默认)
                    └─ one ssh --teleport node   (备用)

阶段 4 (下线)    : 移除 Teleport
                    └─ one ssh node               (--cert 成为默认)
```

### 12.4 资源 Label 策略

```yaml
# 仅 Teleport
metadata:
  labels:
    teleport: "true"

# 仅 step-ca
metadata:
  labels:
    sshca: "true"

# 双模式（迁移期）
metadata:
  labels:
    teleport: "true"
    sshca: "true"
```

---

## 十三、代码改造清单

### 13.1 新增文件

**Phase 3.A（已完成）**:

| 文件 | 类型 | 状态 | 说明 |
|------|------|:----:|------|
| `pkg/sshca/interfaces.go` | 接口 | ✅ | CertAuthority 接口定义 |
| `pkg/sshca/stepca.go` | 实现 | ✅ | step-ca REST API 集成，JWK JWT 签名 |
| `pkg/handlers/sshca.go` | Handler | ✅ | HTTP 端点 (cert, health, ca-keys, principals) |
| `deploy/step-ca/setup.sh` | 脚本 | ✅ | 一键部署脚本（交互式） |
| `deploy/step-ca/README.md` | 文档 | ✅ | 部署指南 |
| `deploy/step-ca/step-ca.service` | Systemd | ✅ | step-ca 服务 |
| `deploy/step-ca/step-ssh-renew.service` | Systemd | ✅ | Host 证书续签 service |
| `deploy/step-ca/step-ssh-renew.timer` | Systemd | ✅ | Host 证书续签定时器 |

**Phase 3.B（已完成）**:

| 文件 | 类型 | 状态 | 说明 |
|------|------|:----:|------|
| `pkg/extension/sshca_adapter.go` | Extension | ✅ | EventBus 订阅 resource.created/deleted，Machine Token 生成 |
| `scripts/setup-node-stepca.sh` | 脚本 | ✅ | 一键节点初始化（CA信任 + sshd + principals + 自动建用户 + 录制 + cron） |

**Phase 3.C（已完成）**:

| 文件 | 类型 | 状态 | 说明 |
|------|------|:----:|------|
| `pkg/models/ssh_session.go` | 模型 | ✅ | SSHSession 数据模型 (PostgreSQL bytea) |
| `pkg/db/session_repo.go` | 仓库 | ✅ | SessionRepository CRUD + 分页 |
| `pkg/handlers/sshca_session.go` | Handler | ✅ | 上传/列表/详情/回放/删除 5 个端点 |

### 13.2 修改文件

| 文件 | 改动 | 状态 | 说明 |
|------|------|:----:|------|
| `cmd/api-server/main.go` | 新增初始化块 + setupRouter 参数 | ✅ | step-ca client + handler 注册，/sshca/* 路由 |
| `cmd/one/commands/ssh.go` | 新增 `--cert`/`--ns` flags + runStepCASSHSession | ✅ | step-ca 证书模式，连接 port 22 |
| `pkg/cli/client.go` | 新增类型 + 方法 | ✅ | SSHCACertRequest/Response + RequestSSHCACert() |
| `pkg/cli/interfaces.go` | 新增接口方法 | ✅ | RequestSSHCACert |
| `pkg/cli/mock_client.go` | 新增 mock | ✅ | RequestSSHCACert mock |
| `pkg/db/namespace_repo.go` | 新增方法 | ✅ | ListNamespaceMembers() |
| `deploy/prod/.env.example` | 新增变量 | ✅ | STEP_CA_* 环境变量 |

> **注**：未引入 `smallstep/certificates` SDK。step-ca 通过 REST API 直接集成 + 手写 JWK JWT 签名，go.mod 零新增依赖。

### 13.3 不修改的文件（Teleport 线完全不动）

| 文件 | 说明 |
|------|------|
| `pkg/teleport/client.go` | 不变 |
| `pkg/handlers/ssh.go` | 不变 |
| `pkg/extension/teleport_adapter.go` | 不变 |
| `pkg/controller/teleport/controller.go` | 不变 |
| `deploy/teleport/*` | 不变 |

---

## 十四、阶段性实施计划

> 最后更新：2026-03-28

### Phase 3.A：基础设施 + 证书签发 ✅ 已完成

**目标**：step-ca 部署完成，用户可通过 CLI 获取证书并 SSH 登录

**代码实现** (2026-03-23 完成):
- [x] 实现 `pkg/sshca/interfaces.go` — CertAuthority 接口 (SignUserCert, SignHostCert, GetCARoots, Ping)
- [x] 实现 `pkg/sshca/stepca.go` — step-ca REST API 直接集成，JWK JWT 签名，零外部依赖
- [x] 实现 `pkg/handlers/sshca.go` — HTTP 端点 (POST /sshca/cert, GET /health, GET /ca-keys, GET /principals/:login)
- [x] 更新 `cmd/api-server/main.go` — step-ca 初始化 + /sshca/* 路由注册
- [x] 实现 CLI `--cert` / `--ns` flags + `runStepCASSHSession()` (连接 port 22)
- [x] 更新 `pkg/cli/client.go` — SSHCACertRequest/Response + RequestSSHCACert()
- [x] 更新 `pkg/cli/interfaces.go` + `mock_client.go` — 接口 + mock
- [x] 新增 `pkg/db/namespace_repo.go` — ListNamespaceMembers() 方法
- [x] 更新 `deploy/prod/.env.example` — STEP_CA_* 环境变量
- [x] 编译通过 (go build ./...) + 现有测试不受影响

**部署** (2026-03-26 完成):
- [x] 编写部署脚本 `deploy/step-ca/setup.sh` (交互式，支持 --defaults/--uninstall)
- [x] 编写 systemd service/timer 文件
- [x] 编写部署文档 `deploy/step-ca/README.md`
- [x] 线上部署 step-ca 服务 (step-ca.h2os.cloud:8443)
- [x] 配置 API Server .env 对接 step-ca (JWK 密钥、CA 根证书)
- [x] 修复 step-ca 集成问题 (JWK Thumbprint、base64 证书解析、SSH claim)
- [x] 端到端验证：`one ssh --cert nhrouter` 成功证书免密登录

**验收** ✅：`one ssh --cert nhrouter` → step-ca 签发证书 → SSH 直连节点:22 → 免密登录

### Phase 3.B：Agent 节点管理 + 自动用户创建 ✅ 已完成

**目标**：通过 Agent 自动注册节点、配置 sshd、创建用户

> 原设计为脚本推送方案，实际改为 Agent 架构（详见 `docs/Phase3/onesystem-agent-design.md`）

**代码实现** (2026-03-28 完成):
- [x] `cmd/agent/main.go` — Agent CLI (install / run / uninstall / status / version)
- [x] `pkg/agent/` — 核心逻辑 (config, collector, client, user, sshd, agent, session, hostcert)
- [x] `pkg/handlers/agent.go` — Agent API 端点 (register, heartbeat, tasks, tokens, sessions, host-cert, exec)
- [x] `pkg/middleware/machine_token.go` — MachineToken + BootstrapToken 认证中间件
- [x] `pkg/extension/agent_adapter.go` — EventBus 订阅 namespace 成员变动 → 自动 ensure_user/delete_user
- [x] SSHCAHandler 签发证书时下发 ensure_user 任务到 Agent 任务队列
- [x] machineToken 从 API 响应中自动过滤 (Resource.MarshalJSON)
- [x] BootstrapToken 过期校验
- [x] SessionRecording kind 注册

**线上验证** (2026-03-28 完成):
- [x] `one agent create-token` 生成 bootstrap token
- [x] `onesystem-agent install --server ... --token ...` → 自动注册 + 配置 sshd + systemd
- [x] 证书签发 → Agent 自动创建 testuser → 证书 SSH 免密登录
- [x] `one agent exec nhrouter -- hostname` 远程命令执行
- [x] `one agent list` 查看节点状态
- [x] 心跳数据验证：CPU 1%、内存 3766/7937 MB、磁盘 62/100 GB、负载 0.27

**验收** ✅：Agent 安装 → 自动注册 → 证书签发 → 自动创建用户 → 免密 SSH 登录

### Phase 3.C：增强功能 ✅ 代码完成

**目标**：心跳监控、会话录制、Host 证书、远程命令

**代码实现** (2026-03-28 完成):
- [x] 增强心跳数据：CPU%、内存、磁盘、负载、网络 IO、uptime
- [x] 心跳超时检测：3 分钟无心跳 → phase=unreachable
- [x] 会话录制上传：Agent 扫描 .cast 文件 → POST /api/v1/agent/sessions
- [x] Host 证书签发 + 自动续签（每日检查，7 天提前续签）
- [x] 远程命令执行：`one agent exec <node> -- <command>`
- [x] CLI: `one agent list` / `one agent create-token` / `one agent exec`
- [x] Admin UI: Agent 节点面板（CPU/内存/磁盘/负载/心跳/版本）
- [x] 安装脚本 `scripts/install-agent.sh`

**线上验证状态**:
| 功能 | 线上验证 |
|------|:--------:|
| 增强心跳数据 | ✅ 已验证 |
| `one agent list` | ✅ 已验证 |
| `one agent exec` | ✅ 已验证 |
| 心跳超时 → unreachable | ⏳ 代码就绪 |
| Namespace 成员 → 用户同步 | ⏳ 代码就绪 |
| 会话录制上传 | ⏳ 代码就绪 (需 asciinema PAM) |
| Host 证书签发 + 续签 | ⏳ 代码就绪 |
| Admin UI Agent 面板 | ⏳ 需部署前端 |

### Phase 3.D：远期增强

| 功能 | 优先级 | 状态 |
|------|:------:|:----:|
| 证书吊销 + KRL 分发 | P1 | 未开始 |
| Web Terminal (xterm.js) | P2 | 未开始 |
| Agent 自动升级 | P2 | 未开始 |
| SSE 替代轮询 | P3 | 未开始 |
| step-ca HA 部署 | P3 | 未开始 |
| Windows/macOS Agent | P3 | 未开始 |
| 大规模部署 (>1000 节点) | P3 | 未开始 |

---

### 整体完成度

```
Phase 3.A 基础设施 + 证书签发     ████████████████████ 100%
Phase 3.B Agent + 自动用户创建     ████████████████████ 100%
Phase 3.C 增强功能                 ████████████████░░░░  80% (代码完成，部分待线上验证)
Phase 3.D 远期增强                 ░░░░░░░░░░░░░░░░░░░░   0%
────────────────────────────────────────────────────────
总体                               ████████████████░░░░  85%
```

---

## 十五、风险与缓解

| # | 风险 | 概率 | 影响 | 缓解措施 |
|---|------|:----:|:----:|---------|
| R1 | ~~OneAuth OIDC 与 step-ca 不兼容~~ | - | - | ✅ 已验证：使用 JWK Provisioner，不依赖 OIDC |
| R2 | step-ca 单点故障 | 中 | 中 | 证书有 8h TTL，CA 短暂宕机不影响已签证书；密码模式始终可用；后续可 HA |
| R3 | ~~AuthorizedPrincipalsCommand 暴力破解创建垃圾用户~~ | - | - | ✅ 已修复：用户创建改由 Agent 任务队列处理，principals 脚本不再 useradd |
| R4 | Agent 任务轮询延迟 | 中 | 低 | 轮询间隔 5s，签发证书时等待最长 5s；后续可改 SSE |
| R5 | machineToken 泄露 | 低 | 中 | ✅ 已修复：Resource.MarshalJSON 自动过滤；token 仅允许 agent/* 端点 |
| R6 | Agent 异常退出 | 中 | 低 | systemd Restart=always + 心跳超时告警 |
| R5 | 迁移期间 SSH 中断 | 低 | 高 | step-ca 与 Teleport 共存；密码模式作为 fallback；逐节点迁移可随时停止 |
| R6 | ~~go.mod 引入 smallstep 依赖冲突~~ | ~~低~~ | ~~中~~ | **已规避**：未使用 smallstep SDK，直接调用 REST API + 手写 JWT，go.mod 零新增 |
| R7 | 节点 machine-token 泄露 | 低 | 中 | Token 仅允许查询 principals（只读）；可设 IP 白名单限制 |

---

## 附录 A：Go 依赖

```
# go.mod 零新增！
# step-ca 通过 REST API 直接集成：
#   - HTTP 调用: net/http (标准库)
#   - JWT 签发: crypto/ecdsa + encoding/base64 (标准库)
#   - JWK 加载: encoding/json + crypto/x509 (标准库)
#   - SSH 证书解析: golang.org/x/crypto/ssh (已有依赖)
```

## 附录 B：环境变量汇总

| 变量 | 必需 | 说明 |
|------|:----:|------|
| `STEP_CA_URL` | 是 | step-ca 服务地址 |
| `STEP_CA_ROOT_SHA256` | 是 | CA 根证书指纹 |
| `STEP_CA_JWK_KEY_FILE` | 是 | JWK Provisioner 私钥路径 |
| `STEP_CA_JWK_PASSWORD` | 是 | JWK 私钥密码 |
| `STEP_CA_PROVISIONER` | 否 | Provisioner 名称 (默认 "onesystem-api") |
| *现有 TELEPORT_\** | *不变* | *Teleport 线环境变量保持不变* |

## 附录 C：API 端点汇总

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| POST | `/api/v1/sshca/cert` | Bearer Token | 请求用户 SSH 证书 |
| GET | `/api/v1/sshca/health` | Bearer Token | 健康检查 |
| GET | `/api/v1/sshca/ca-keys` | Bearer Token | 获取 CA 公钥 |
| POST | `/api/v1/sshca/host-cert` | Bearer Token (admin) | 签发 Host 证书 |
| GET | `/api/v1/sshca/principals/:login` | MachineToken | 查询允许的 principals |
| POST | `/api/v1/sshca/sessions` | MachineToken | 上传会话录制 |
| GET | `/api/v1/sshca/sessions` | Bearer Token | 查询会话列表 |
| GET | `/api/v1/sshca/sessions/:id/replay` | Bearer Token | 获取会话回放 |
| DELETE | `/api/v1/sshca/cert/:serial` | Bearer Token (admin) | 吊销证书 |
| *POST* | */api/v1/ssh/cert* | *Bearer Token* | *Teleport 线（不变）* |
| *GET* | */api/v1/ssh/health* | *Bearer Token* | *Teleport 线（不变）* |
