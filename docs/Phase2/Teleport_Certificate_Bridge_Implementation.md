# Teleport Certificate Bridge 实现方案

> **背景**: Teleport OSS 不支持 OIDC 集成，因此我们设计 "Certificate Bridge" 架构，让 OneSystem 作为桥接层，基于 OneAuth 身份为用户签发 Teleport SSH 证书。

---

## 架构总览

```
┌─────────────────┐    OIDC     ┌───────────────────────────┐    Teleport API    ┌─────────────────────┐
│                 │◀───────────▶│                           │◀──────────────────▶│                     │
│   用户 CLI      │             │   OneAuth + OneSystem     │                    │   Teleport Hub      │
│   (one login)   │             │   (one-auth.h2os.cloud)   │                    │   (teleport.h2os.cloud)
│   (one ssh)     │             │                           │                    │                     │
└─────────────────┘             └───────────────────────────┘                    └─────────────────────┘
        │                                    │                                            │
        │ 1. one login                       │                                            │
        │────────────────────────────────────▶                                            │
        │    (Hydra OIDC)                    │                                            │
        │◀────────────────────────────────────                                            │
        │    access_token + refresh_token    │                                            │
        │                                    │                                            │
        │ 2. one ssh node-01                 │                                            │
        │────────────────────────────────────▶                                            │
        │                                    │ 3. 验证 token + 查询用户权限               │
        │                                    │    (Kratos API + Policy Engine)            │
        │                                    │                                            │
        │                                    │ 4. 请求签发 SSH 证书                       │
        │                                    │────────────────────────────────────────────▶
        │                                    │    GenerateUserCerts(user, roles, ttl)     │
        │                                    │◀────────────────────────────────────────────
        │                                    │    SSH Certificate                         │
        │◀────────────────────────────────────                                            │
        │    返回证书 (写入 ~/.tsh/)         │                                            │
        │                                    │                                            │
        │ 5. SSH 连接 (使用证书)             │                                            │
        │─────────────────────────────────────────────────────────────────────────────────▶
        │                                    │                                            │
```

---

## 各组件职责与实现任务

### 🔷 Teleport Hub (`teleport.h2os.cloud`)

**角色**: 证书签发机构 (CA) + SSH 网关

| 任务 | 描述 | 状态 |
|------|------|------|
| 部署 Teleport v16 | Hub 模式 (Auth + Proxy + Node) | ✅ 完成 |
| 创建 Machine ID (Bot) | 为 OneSystem 创建服务账户，授予签发证书权限 | ⬜ 待执行 |
| 暴露 Auth gRPC API | 默认端口 3025，需确保 OneSystem 可访问 | ⬜ 待确认 |
| 定义 Teleport Roles | 映射 OneSystem 的权限模型到 Teleport Roles | ⬜ 待设计 |

**执行命令** (在 Teleport Hub 执行):
```bash
# 生成 Bot Join Token (一次性，59分钟有效)
sudo tctl tokens add --type=bot --bot-name=onesystem
# 记录输出的 token
```

---

**在 OneAuth Server (`one-auth.h2os.cloud`) 执行**:

```bash
# 1. 安装 tbot (与 teleport 同版本)
curl https://goteleport.com/static/install.sh | bash -s 16.4.10

# 2. 初始化证书目录
sudo mkdir -p /var/lib/onesystem/teleport
sudo chmod 755 /var/lib/onesystem/teleport

# 3. 使用 Token 启动 tbot (首次加入)
sudo tbot start \
   --destination-dir=/var/lib/onesystem/teleport \
   --token=<上一步获取的token> \
   --proxy-server=teleport.h2os.cloud:443 \
   --join-method=token \
   --oneshot

# 4. (建议) 创建 systemd 服务持续运行
cat <<EOF | sudo tee /etc/systemd/system/tbot.service
[Unit]
Description=Teleport Machine ID Bot
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/tbot start \
    --destination-dir=/var/lib/onesystem/teleport \
    --proxy-server=teleport.h2os.cloud:443
Restart=always

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable tbot
sudo systemctl start tbot
```

**结果**: `/var/lib/onesystem/teleport/` 目录下会生成：
- `identity` - Bot 身份证书 (OneSystem 使用此文件调用 Teleport API)
- `ssh_host_*` - SSH Host 密钥 (可忽略)


---

### 🔶 OneAuth (`one-auth.h2os.cloud`)

**角色**: 身份提供商 (Identity Provider)

| 任务 | 描述 | 状态 | 负责人 |
|------|------|------|--------|
| **无新增开发** | 现有 Hydra OIDC 流程不变 | ✅ 已有 | - |
| 确认 Groups Claim | 确保 id_token 中包含 `groups` 字段 | ⬜ 待确认 | OneAuth Team |

**说明**: OneAuth 本身不需要改动。OneSystem 将复用现有的 OIDC 登录流程 (`one login`)，并基于返回的 access_token 调用 Teleport API。

**需确认**:
- `id_token` 中的 `groups` claim 格式 (用于映射 Teleport Roles)
- 示例: `{"groups": ["admin", "developer", "team-infra"]}`

---

### 🔷 OneSystem (`onesystem`)

**角色**: 证书桥接器 (Certificate Bridge) + SSH 客户端封装

#### 新增模块: `pkg/teleport/`

| 文件 | 功能 | 优先级 |
|------|------|--------|
| `client.go` | Teleport gRPC Client，负责与 Teleport Auth API 通信 | P0 |
| `cert.go` | 证书生成与管理逻辑 | P0 |
| `roles.go` | OneSystem Groups → Teleport Roles 映射逻辑 | P1 |

#### API 层变更

| 端点 | 方法 | 功能 |
|------|------|------|
| `/api/v1/ssh/cert` | POST | 为当前用户签发 SSH 证书 |

**请求**:
```json
{
  "node": "node-01",        // 可选，用于限制证书范围
  "ttl": "8h"               // 可选，默认 8h
}
```

**响应**:
```json
{
  "username": "user@example.com",
  "cert": "-----BEGIN CERTIFICATE-----\n...",
  "key": "<private-key>",
  "expires_at": "2026-02-09T05:00:00Z"
}
```

#### CLI 层变更: `cmd/one/commands/ssh.go`

| 功能 | 描述 |
|------|------|
| 自动获取证书 | 执行 `one ssh <node>` 时，先调用 `/api/v1/ssh/cert` 获取证书 |
| 证书缓存 | 将证书写入 `~/.onesystem/ssh/` 或 `~/.tsh/keys/` |
| 连接复用 | 如果本地证书未过期，跳过证书签发步骤 |
| 调用 tsh/ssh | 使用获取的证书发起 SSH 连接 |

#### 配置变更: `bin/.env`

```env
# Teleport Integration
TELEPORT_AUTH_SERVER=teleport.h2os.cloud:443
TELEPORT_BOT_IDENTITY_FILE=/etc/onesystem/teleport-bot-identity
```

---

## 实现检查清单

### Phase 1: 基础集成 (本周)

- [ ] **Teleport Hub**
  - [ ] 创建 `onesystem-api` Bot
  - [ ] 生成 Bot Token 并交付给 OneSystem
  - [ ] 确认 Auth API (3025) 可从 OneAuth Server 访问

- [ ] **OneSystem**
  - [ ] 新建 `pkg/teleport/client.go`
  - [ ] 实现 `GenerateUserCerts` 调用
  - [ ] 新建 `/api/v1/ssh/cert` 端点
  - [ ] 修改 `one ssh` 命令使用新端点

- [ ] **OneAuth**
  - [ ] 确认 `groups` claim 格式 (无代码变更)

### Phase 2: 权限映射 (下周)

- [ ] 设计 Groups → Roles 映射规则
- [ ] 在 Teleport 创建对应 Roles
- [ ] OneSystem 根据用户 groups 动态设置证书 roles

### Phase 3: 增强 (后续)

- [ ] 审计日志集成 (Teleport → OneSystem)
- [ ] 证书撤销机制
- [ ] Web Console SSH 集成 (如需要)

---

## 安全考量

| 风险 | 缓解措施 |
|------|----------|
| Bot Token 泄露 | 存储在 Kubernetes Secret / Vault，不硬编码 |
| 证书 TTL 过长 | 默认 8h，强制最大 24h |
| 绕过 OneSystem 直接签发 | Bot 权限最小化，仅能为非管理员用户签发证书 |
| 证书私钥传输 | HTTPS 加密，私钥只在用户本地生成后上传公钥部分 (可选) |

---

## 附录: Teleport Go SDK 示例

```go
package teleport

import (
    "context"
    "time"

    "github.com/gravitational/teleport/api/client"
    "github.com/gravitational/teleport/api/types"
)

type Client struct {
    tc *client.Client
}

func NewClient(authServer, identityFile string) (*Client, error) {
    clt, err := client.New(context.Background(), client.Config{
        Addrs: []string{authServer},
        Credentials: []client.Credentials{
            client.LoadIdentityFile(identityFile),
        },
    })
    if err != nil {
        return nil, err
    }
    return &Client{tc: clt}, nil
}

func (c *Client) GenerateUserCert(ctx context.Context, username string, roles []string, ttl time.Duration) ([]byte, []byte, error) {
    // 生成用户证书
    certs, err := c.tc.GenerateUserCerts(ctx, types.UserCertsRequest{
        Username:  username,
        Roles:     roles,
        TTL:       types.Duration(ttl),
        Format:    types.CertificateFormatStandard,
    })
    if err != nil {
        return nil, nil, err
    }
    return certs.SSH, certs.TLS, nil
}
```
