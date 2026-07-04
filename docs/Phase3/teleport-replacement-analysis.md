# Teleport 替代方案深度分析

> 背景：Teleport Community Edition v16+ 不再支持 OIDC/SAML SSO，且对商业使用增加了许可限制（≥100 员工或 ≥$10M 营收需购买 Enterprise）。本文档分析可替代方案，重点评估 step-ca + OPKSSH 组合方案的可行性与补足策略。

---

## 一、OneSystem 当前 Teleport 集成现状

### 1.1 集成架构：Certificate Bridge 模式

```
用户 CLI (one ssh --teleport)
    ↓
OneAuth (OIDC 登录，获取 access_token)
    ↓
OneSystem API (POST /api/v1/ssh/cert)
    ↓ tctl auth sign
Teleport Hub (SSH CA 签发证书)
    ↓
Teleport Node (反向隧道连接，端口 3022)
```

OneSystem 作为中间层，将 OneAuth 身份映射为 Teleport SSH 证书。

### 1.2 涉及代码文件（共 6 个核心文件）

| 文件 | 职责 | 依赖 |
|------|------|------|
| `pkg/teleport/client.go` | 包装 tctl 命令，签发 SSH 证书 | tctl 二进制 |
| `pkg/handlers/ssh.go` | HTTP 端点 `POST /api/v1/ssh/cert` | teleport.Client |
| `pkg/extension/teleport_adapter.go` | EventBus 监听，自动同步节点/角色到 Teleport | EventBus + tctl |
| `pkg/controller/teleport/controller.go` | tctl 命令执行器 | tctl 二进制 |
| `cmd/one/commands/ssh.go` | CLI `one ssh --teleport` 命令 | API /ssh/cert |
| `cmd/api-server/main.go` | 初始化 Teleport 组件 | 环境变量 |

### 1.3 核心功能需求

| 需求 | 优先级 | 说明 |
|------|--------|------|
| OIDC SSO | P0 | 对接 OneAuth，用户统一身份登录 |
| SSH 证书签发 | P0 | 短期证书（默认 8h，最长 24h），无静态密钥 |
| 节点注册/注销 | P1 | 资源创建时自动注册，删除时自动清理 |
| RBAC 角色同步 | P1 | namespace + role → SSH 访问控制 |
| 会话录制 | P1 | 终端操作审计，合规要求 |
| 自动创建 OS 用户 | P2 | SSH 登录时自动创建 Linux 用户 |
| Web Terminal | P2 | 浏览器内 SSH（目前未实现） |

---

## 二、全方案横向对比

### 2.1 功能矩阵

| 功能 | Teleport Community | Teleport Enterprise | Boundary Community | JumpServer | step-ca + OPKSSH | BAMF | Guacamole |
|------|:------------------:|:-------------------:|:-----------------:|:----------:|:----------------:|:----:|:---------:|
| **OIDC SSO** | ❌ | ✅ | ✅ | ✅ | ✅ (核心设计) | ✅ | ✅ (插件) |
| **SAML SSO** | ❌ | ✅ | ❌ | ✅ | ❌ | ✅ | ❌ |
| **SSH 证书签发** | ✅ | ✅ | ❌ (TCP 代理) | ❌ (堡垒机) | ✅ (step-ca) | ✅ | ❌ |
| **会话录制** | ✅ | ✅ (增强 eBPF) | ❌ (企业版) | ✅ | ❌ (需补足) | ✅ | ✅ (屏幕) |
| **RBAC** | 基础 | 完整 | ✅ | ✅ | ❌ (需自建) | ✅ | 基础 |
| **节点自动注册** | ✅ (join token) | ✅ | ✅ (动态目录) | ✅ (资产发现) | ❌ (需自建) | ✅ | ❌ |
| **自动创建 OS 用户** | ✅ | ✅ | ❌ | ✅ | ❌ (需 PAM) | ✅ | N/A |
| **Web Terminal** | ✅ | ✅ | ❌ | ✅ | ❌ | ✅ | ✅ |
| **数据库访问** | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ | ❌ |
| **K8s 访问** | ✅ | ✅ | ✅ | ✅ | ❌ | ✅ | ❌ |
| **Host 证书** | ✅ | ✅ | ❌ | N/A | ✅ (step-ca) | ✅ | N/A |
| **MFA** | ✅ (WebAuthn) | ✅ | ✅ | ✅ | 委托 IdP | ✅ | ✅ |
| **审计日志** | ✅ | ✅ | ✅ | ✅ | ❌ (需自建) | ✅ | 基础 |
| **原生 SSH 客户端** | ✅ (tsh 或原生) | ✅ | ✅ (boundary connect) | ❌ (Web 为主) | ✅ (直接 ssh) | ✅ | ❌ (浏览器) |

### 2.2 非功能性对比

| 维度 | Teleport Community | Teleport Enterprise | Boundary | JumpServer | step-ca + OPKSSH | BAMF |
|------|:------------------:|:-------------------:|:--------:|:----------:|:----------------:|:----:|
| **许可证** | 商业限制 (v16+) | 商业付费 | BUSL-1.1 | GPLv3 | Apache 2.0 | GPLv3 |
| **部署复杂度** | 中 | 中 | 中 (Controller+Worker) | 高 (6+ 组件) | **低** | 中 (需 K8s) |
| **运维成本** | 中 | 低 (有支持) | 中 | 高 | **低** | 中 |
| **技术栈** | Go | Go | Go | Python/Django + Go | Go | Go |
| **与 OneSystem Go 生态契合度** | 高 | 高 | 高 | **低** (Python) | **高** | 高 |
| **自托管 OIDC 兼容性** | N/A | ✅ | ✅ | ✅ | ✅ (step-ca) / 有限 (OPKSSH) | ✅ |
| **社区成熟度** | 高 | 高 | 高 | 高 (30k+ stars) | 中 (step-ca) / 低 (OPKSSH) | **低** (新项目) |
| **Go SDK** | ✅ (重量级) | ✅ | ✅ | ❌ (Python SDK) | ✅ | ❌ |
| **年度成本估算** | 免费* | ~$15k+/年 | 免费* | 免费 | 免费 | 免费 |

> *Teleport Community v16+：≥100 员工或 ≥$10M 营收需购买；Boundary BUSL-1.1 有竞品限制

### 2.3 架构模式对比

```
┌─────────────────────────────────────────────────────────────┐
│ 证书模式 (Certificate-based)                                │
│ Teleport / step-ca / BAMF                                   │
│ ✅ 用户持证书直连目标，延迟最低                              │
│ ✅ 与原生 SSH 兼容                                          │
│ ❌ 需要在每台目标机上信任 CA                                 │
├─────────────────────────────────────────────────────────────┤
│ 代理模式 (Proxy/Brokering)                                  │
│ Boundary / JumpServer / Guacamole                           │
│ ✅ 用户不直接接触目标网络                                    │
│ ✅ 天然流量审计点                                           │
│ ❌ 增加网络跳数和延迟                                        │
│ ❌ 代理服务成为单点故障                                      │
├─────────────────────────────────────────────────────────────┤
│ 身份绑定模式 (Identity-bound, CA-less)                      │
│ OPKSSH                                                      │
│ ✅ 无需 CA 服务器基础设施                                    │
│ ✅ 最轻量，复用 IdP 签名                                    │
│ ❌ 不支持 Host 证书                                          │
│ ❌ 自托管 OIDC 兼容性有限                                    │
└─────────────────────────────────────────────────────────────┘
```

---

## 三、各方案详细介绍

### 3.1 Teleport（基准参照）

**Community Edition (v16+)**
- 保留核心能力：SSH/K8s/DB 访问、会话录制、基础 RBAC、审计日志、MFA
- **移除 OIDC/SAML**：只支持 GitHub SSO 和本地用户
- 许可限制：≥100 人或 ≥$10M 营收需购买 Enterprise
- OneSystem 现状：通过 Certificate Bridge 绕过 OIDC 限制，但增加了架构复杂度

**Enterprise Edition**
- 完整 OIDC/SAML、设备信任、Access Graph、JIT 访问请求
- 起步价约 $15,000/年（按节点数定价）
- 对于 OneSystem 当前规模（<20 节点）成本偏高

### 3.2 HashiCorp Boundary

**核心理念**：身份驱动的会话代理，用户无需知道目标凭证

**架构**：
```
Client CLI/Desktop → Controller (认证+授权) → Worker (会话代理) → Target
                         ↕                        ↕
                    OIDC Provider            Vault (动态凭证)
```

**OIDC 集成方式**：
```bash
# 创建 OIDC 认证方法
boundary auth-methods create oidc \
  -issuer "https://one-auth.h2os.cloud" \
  -client-id "onesystem-cli" \
  -client-secret "..." \
  -signing-algorithm RS256 \
  -api-url-prefix "https://boundary.h2os.cloud"

# OIDC managed groups → 自动角色映射
boundary managed-groups create oidc \
  -auth-method-id $AUTH_METHOD_ID \
  -filter '"team-infra" in "/userinfo/groups"'
```

**优点**：
- 社区版原生 OIDC，功能完整的身份驱动访问
- Terraform Provider 支持 IaC
- 配合 Vault 可实现零知识凭证注入（企业版）

**缺点**：
- TCP 代理模式，**不签发 SSH 证书**（OneSystem 需要改造 SSH 流程）
- 会话录制**仅 Enterprise/HCP**，社区版没有
- BUSL-1.1 许可证，不能用于构建竞品产品
- 需要部署 Controller + Worker 至少 2 个组件

**对 OneSystem 影响**：需重写 SSH 流程为代理模式，放弃证书直连架构

### 3.3 JumpServer

**核心理念**：全功能堡垒机/PAM 平台

**架构**：
```
用户浏览器/CLI → JumpServer Core (Django) → KoKo (SSH Go 代理) → Target
                      ↕                         ↕
                OIDC Provider              会话录制存储
                MySQL + Redis              命令审计
```

**组件清单**：
| 组件 | 语言 | 职责 |
|------|------|------|
| Core | Python/Django | 管理 API、RBAC、用户管理 |
| KoKo | Go | SSH/SFTP/Telnet 协议代理 |
| Lion | Guacamole | RDP/VNC 图形协议 |
| Magnus | - | 数据库访问代理 |
| Celery | Python | 异步任务 |
| Lina | Vue.js | 管理界面 |
| Luna | Angular | Web 终端 |

**OIDC 配置**：
- 原生支持，管理界面配置 OIDC Provider URL、Client ID/Secret
- 支持 claim 映射：`name`, `username`, `email`, `groups`, `phone`
- 首次 OIDC 登录自动创建用户
- OIDC groups → JumpServer 用户组映射

**会话录制能力**：
- SSH/Telnet：命令输入 + 终端输出全录制
- RDP/VNC：屏幕视频录制
- 在线回放（浏览器）+ 离线回放
- **实时监控**：管理员可旁观实时会话，发现违规可强制断开
- 命令审计：独立记录每条执行命令
- 可配置保留天数

**REST API**：
- 完整 RESTful API（`/api/v1/`），Django REST Framework
- OpenAPI 3.0 文档（`/api/docs/`）
- 可用于 OneSystem 程序化集成

**优点**：
- GPLv3 完全开源，所有功能免费
- 功能最完整：OIDC + 会话录制 + Web Terminal + 命令审计
- 中文社区活跃，30k+ GitHub stars

**缺点**：
- 部署重量级：6+ 组件 + MySQL + Redis
- Python/Django 栈，与 OneSystem Go 微内核架构风格不匹配
- 堡垒机模式（代理跳转），非证书直连
- 引入大量基础设施依赖

**对 OneSystem 影响**：需要将 JumpServer 作为独立服务部署，OneSystem 通过 API 集成。SSH 流程变为代理模式。

### 3.4 BAMF

**核心理念**：Teleport 的 GPLv3 开源替代

**功能**：SSH 证书 + OIDC/SAML SSO + 会话录制 + RBAC + K8s/DB 访问

**优点**：功能最接近 Teleport Enterprise，GPLv3 无限制

**缺点**：
- 2026 年 2 月新项目，社区极小，生产验证不足
- **强制要求 K8s 部署**（k3s/Rancher Desktop + Traefik v3）
- 文档有限，长期维护风险高

**结论**：功能理想但风险过高，不建议在生产环境采用。可持续关注。

### 3.5 Apache Guacamole

**核心理念**：无客户端的远程桌面网关

**OIDC 支持**：通过 `guacamole-auth-openid` 扩展，配置 OPENID_CLIENT_ID + OPENID_ISSUER 环境变量即可

**优点**：Apache 2.0 许可、成熟稳定、纯浏览器访问

**缺点**：
- 定位为远程桌面网关，不是 SSH 访问管理平台
- 无 SSH 证书管理、无 RBAC（连接级别控制）
- Web-only（无法用原生 SSH 客户端）
- 无程序化 API

**结论**：适合补充 Web Terminal 能力，不适合作为 Teleport 主要替代。

---

## 四、step-ca + OPKSSH 方案深度分析

### 4.1 为什么选这个组合

| 优势 | 说明 |
|------|------|
| 架构一致性 | 证书模式，与 OneSystem 现有 Certificate Bridge 最契合 |
| Go 生态 | 全 Go 实现，可直接 import SDK |
| 许可证 | Apache 2.0，无任何商业限制 |
| 轻量部署 | step-ca 单二进制，无 MySQL/Redis 依赖 |
| 自托管 OIDC | step-ca 原生支持任何标准 OIDC Provider |
| 渐进迁移 | 可逐步替换 tctl 调用，不需要一次性重构 |

### 4.2 step-ca 详解

#### 核心概念

step-ca 是一个在线 Certificate Authority，支持 X.509 和 SSH 证书签发。

**Provisioner 机制**：决定"谁可以请求什么证书"的认证插件
- OIDC Provisioner：通过 OIDC ID Token 认证，签发 SSH 证书
- JWK Provisioner：通过预共享 JWT 密钥认证（适合自动化）
- SSHPOP Provisioner：通过现有 SSH 证书认证（适合 Host 证书续签）

#### OIDC 证书签发流程

```
                    ┌──────────────┐
                    │   OneAuth    │
                    │ (OIDC IdP)   │
                    └──────┬───────┘
                           │ 2. 浏览器认证
                           │ 3. 返回 ID Token
   ┌───────────┐    ┌──────┴───────┐    ┌──────────┐
   │   用户    │───→│  step CLI    │───→│ step-ca  │
   │ (开发者)  │ 1  │ (或 Go SDK)  │ 4  │ (CA 服务)│
   └───────────┘    └──────┬───────┘    └──────┬───┘
                           │                    │
                           │ 5. 返回签名的       │
                           │    SSH 证书         │
                           ↓                    │
                    ┌──────────────┐             │
                    │  目标节点    │  信任 CA ←───┘
                    │  sshd 配置   │
                    │  TrustedUser │
                    │  CAKeys      │
                    └──────────────┘
```

详细步骤：
1. 用户执行 `step ssh certificate user@host`（或 OneSystem CLI 调用 Go SDK）
2. OIDC Provisioner 打开浏览器，用户在 OneAuth 登录
3. OneAuth 返回 ID Token（包含 email、groups 等 claim）
4. step CLI 将 ID Token + SSH 公钥发送到 step-ca 的 `POST /ssh/sign`
5. step-ca 验证 ID Token，提取 email → 生成 principal，签发 SSH 证书
6. 用户拿到证书后直接 `ssh` 到目标节点

#### OIDC Provisioner 配置（对接 OneAuth）

```json
{
  "type": "OIDC",
  "name": "oneauth",
  "clientID": "onesystem-cli",
  "clientSecret": "<from-oneauth>",
  "configurationEndpoint": "https://one-auth.h2os.cloud/.well-known/openid-configuration",
  "listenAddress": ":10000",
  "admins": ["admin@h2os.cloud"],
  "claims": {
    "enableSSHCA": true,
    "maxTLSCertDuration": "24h",
    "defaultTLSCertDuration": "8h"
  },
  "options": {
    "ssh": {
      "templateFile": "templates/ssh/onesystem.tpl"
    }
  }
}
```

#### SSH 证书模板（映射 OIDC groups → principals）

```json
{
  "type": {{ toJson .Type }},
  "keyId": {{ toJson .KeyID }},
  "principals": {{ toJson .Principals }},
  {{- if .Token.groups }}
  "criticalOptions": {},
  "extensions": {
    "permit-pty": "",
    "permit-agent-forwarding": "",
    "permit-port-forwarding": "",
    "onesystem-namespace": {{ toJson (index .Token.groups 0) }}
  }
  {{- end }}
}
```

#### sshd 配置（目标节点）

```bash
# /etc/ssh/sshd_config.d/step-ca.conf

# 信任 step-ca 用户 CA
TrustedUserCAKeys /etc/ssh/step_user_ca.pub

# Principal 映射：用户名 → 允许的证书 principal
AuthorizedPrincipalsFile /etc/ssh/auth_principals/%u

# 或动态查询（更灵活）
# AuthorizedPrincipalsCommand /usr/local/bin/check-principal.sh %u %k
# AuthorizedPrincipalsCommandUser nobody
```

#### Go SDK 集成示例

```go
import (
    "github.com/smallstep/certificates/ca"
    "github.com/smallstep/certificates/api"
)

// 初始化客户端
client, _ := ca.NewClient(
    "https://step-ca.h2os.cloud:8443",
    ca.WithRootSHA256("abc123..."),
)

// 用 OIDC token 签发 SSH 证书
resp, _ := client.SSHSign(&api.SSHSignRequest{
    PublicKey:   sshPubKeyBytes,
    OTT:        oidcIDToken,        // OneAuth 签发的 ID Token
    CertType:   "user",
    Principals:  []string{"alice"},
    ValidAfter:  api.NewTimeDuration(time.Now()),
    ValidBefore: api.NewTimeDuration(time.Now().Add(8 * time.Hour)),
})
// resp.Certificate 即签名后的 SSH 证书
```

#### API 端点

| 端点 | 方法 | 用途 |
|------|------|------|
| `/ssh/sign` | POST | 签发 SSH 证书（用户/Host） |
| `/ssh/renew` | POST | 续签 Host 证书 |
| `/ssh/rekey` | POST | 换密钥续签 Host 证书 |
| `/ssh/revoke` | POST | 吊销证书 |
| `/ssh/roots` | GET | 获取 CA 公钥 |
| `/ssh/check-host` | POST | 检查 Host 证书状态 |

### 4.3 OPKSSH 详解

#### 工作原理（CA-less 模式）

OPKSSH 基于 OpenPubkey 协议，**无需 CA 服务器**：

```
1. 用户运行 opkssh login
2. 生成临时 SSH 密钥对
3. 将公钥承诺(commitment)嵌入 OIDC nonce 参数
4. 浏览器认证 → IdP 签发 ID Token（nonce 包含公钥绑定）
5. 构造 PK Token = ID Token + 公钥绑定证明
6. 将 PK Token 嵌入 SSH 证书扩展字段 "openpubkey-pkt"
7. 证书写入 ~/.ssh/，24h 后过期

验证端（sshd）：
- AuthorizedKeysCommand 调用 opkssh verify
- 验证 PK Token 签名（IdP 的 OIDC 签名密钥）
- 检查身份(email)是否在授权策略中
- 不需要任何 CA 基础设施
```

#### 自托管 OIDC 兼容性

**已验证支持**：Google、Microsoft/Azure、GitLab、hello.dev、Authelia

**自托管注意事项**：
- OneAuth 基于 Ory Hydra，**尚未被官方验证**
- OPKSSH 要求 IdP 支持特定 nonce 处理方式
- 需要测试 OneAuth 是否兼容 OpenPubkey nonce commitment 机制
- 已知限制：v0.4.0 仅支持 RS256，不支持 ES256

#### 策略文件配置

```bash
# /etc/opkssh/auth_id
# 格式: email = linux_user1, linux_user2
alice@h2os.cloud = alice, deploy
bob@h2os.cloud = bob, ubuntu
```

### 4.4 step-ca vs OPKSSH 对比

| 维度 | step-ca | OPKSSH |
|------|---------|--------|
| 信任模型 | 独立 CA 服务器签发证书 | 复用 IdP 签名，无 CA |
| 基础设施 | 需要运行 step-ca 服务 | 仅需目标机安装 verify 二进制 |
| Host 证书 | ✅ 完整支持 | ❌ 不支持 |
| 证书续签 | ✅ SSHPOP provisioner | ❌ 只能重新登录 |
| Principal 管理 | 模板 + AuthorizedPrincipalsFile | 策略文件映射 |
| 自托管 OIDC | ✅ 任何标准 OIDC Provider | ⚠️ 需要验证兼容性 |
| Go SDK | ✅ 完整 REST API + Go Client | ✅ Go 库可用 |
| 成熟度 | 高（Smallstep Labs 商业支持） | 中（Cloudflare 2025 开源） |

### 4.5 推荐：选择 step-ca（而非 OPKSSH）

**理由**：
1. OneAuth 基于 Ory Hydra，step-ca 的 OIDC Provisioner 兼容任何标准 OIDC Provider，**无兼容风险**
2. 支持 Host 证书签发，可实现双向认证（用户验证主机身份）
3. 完整 Go SDK，可直接替换现有 `pkg/teleport/client.go`
4. 支持证书模板，可将 OneAuth groups claim 映射为 SSH principals
5. SSHPOP provisioner 支持 Host 证书自动续签
6. 架构与现有 Certificate Bridge 几乎 1:1 映射

**OPKSSH 可作为轻量补充**：适用于开发者个人快速 SSH 登录场景，与 step-ca 不冲突。

---

## 五、step-ca 方案功能补足分析

step-ca 是纯 CA 服务，以下功能需要自建或组合其他工具补足：

### 5.1 功能差距与补足方案

| 缺失功能 | 补足方案 | 复杂度 | 优先级 |
|----------|---------|:------:|:-----:|
| **会话录制** | asciinema + PAM | 低 | P1 |
| **RBAC 角色同步** | OneSystem EventBus 自建 | 低（已有框架） | P1 |
| **节点自动注册** | step-ca SSHPOP + cloud-init | 低 | P1 |
| **审计日志** | sshd 日志 + OneSystem API | 低 | P1 |
| **自动创建 OS 用户** | PAM AuthorizedPrincipalsCommand | 低 | P2 |
| **Web Terminal** | xterm.js + WebSocket 代理 | 中 | P2 |
| **节点管理 UI** | OneSystem TUI/Web 扩展 | 中 | P3 |
| **实时会话监控** | 审计日志流 + WebSocket | 高 | P3 |

### 5.2 补足方案详解

#### A. 会话录制（P1）

**方案：asciinema + PAM 自动触发**

目标节点 sshd PAM 配置：
```bash
# /etc/pam.d/sshd 追加
session optional pam_exec.so type=open_session /usr/local/bin/ssh-record-start.sh
session optional pam_exec.so type=close_session /usr/local/bin/ssh-record-stop.sh
```

录制启动脚本：
```bash
#!/bin/bash
# /usr/local/bin/ssh-record-start.sh
RECORD_DIR="/var/log/ssh-sessions"
RECORD_FILE="${RECORD_DIR}/${PAM_USER}-$(date +%Y%m%d-%H%M%S)-${PAM_TTY##*/}.cast"
mkdir -p "$RECORD_DIR"
# asciinema 录制，asciicast v2 格式（JSON，可搜索）
nohup asciinema rec --stdin -q "$RECORD_FILE" &
echo $! > "/tmp/ssh-record-${PAM_TTY##*/}.pid"
```

**替代方案：ovh-ttyrec（更适合合规场景）**
- zstd 压缩，文件轮转
- 被 OVH The Bastion 在 PCI-DSS/SOC2 环境使用
- 可通过 ForceCommand 触发：
```bash
ForceCommand /usr/bin/ttyrec -f /var/log/ssh-sessions/${USER}-$(date +%s).ttyrec /bin/bash -l
```

**录制文件上传到 OneSystem**：
- 方案 1：定时任务 rsync 到中心存储
- 方案 2：使用 OneSystem 已有的 SFTP 反向隧道上传
- 方案 3：filebeat/fluent-bit 实时推送

#### B. RBAC 角色同步（P1）

复用现有 `pkg/extension/teleport_adapter.go` 架构，替换 tctl 命令为 step-ca API + 节点 principal 文件管理：

```
EventBus 事件                      动作
─────────────────────────────────────────────────────
namespace.member_added    →  更新节点 AuthorizedPrincipals 文件
                              (SSH 或 API 推送到目标节点)
namespace.member_removed  →  从 principal 文件中移除用户
resource.created          →  签发 Host 证书 + 配置 sshd 信任 CA
resource.deleted          →  吊销 Host 证书
```

Principal 文件管理方式：
- **方案 A（推荐）**：AuthorizedPrincipalsCommand 脚本，实时查询 OneSystem API
- **方案 B**：EventBus 触发时，通过 SSH 推送更新 principal 文件

#### C. 节点自动注册（P1）

利用 step-ca 的 JWK Provisioner + cloud-init：

```yaml
# cloud-init userdata
runcmd:
  # 1. 安装 step CLI
  - curl -sL https://dl.smallstep.com/install-step.sh | bash
  # 2. 下载 CA 根证书
  - step ca bootstrap --ca-url https://step-ca.h2os.cloud:8443 --fingerprint <fp>
  # 3. 获取 Host 证书（使用一次性 token）
  - step ssh certificate $(hostname) /etc/ssh/ssh_host_ecdsa_key.pub \
      --host --sign --provisioner "onesystem-host" --token "${JOIN_TOKEN}"
  # 4. 配置 sshd 信任用户 CA
  - step ssh config --roots > /etc/ssh/step_user_ca.pub
  - echo "TrustedUserCAKeys /etc/ssh/step_user_ca.pub" >> /etc/ssh/sshd_config
  - echo "HostCertificate /etc/ssh/ssh_host_ecdsa_key-cert.pub" >> /etc/ssh/sshd_config
  - systemctl restart sshd
```

Host 证书自动续签：step-ca 的 SSHPOP provisioner 允许用现有证书续签，配合 systemd timer 实现。

#### D. 自动创建 OS 用户（P2）

通过 `AuthorizedPrincipalsCommand` + `nsswitch` 或简单脚本：

```bash
#!/bin/bash
# /usr/local/bin/auth-principals.sh
# 参数: %u (请求的用户名)
USER=$1
# 查询 OneSystem API，返回该用户允许的 principals
curl -s "https://api.h2os.cloud/api/v1/ssh/principals/${USER}" \
  -H "Authorization: Internal ${MACHINE_TOKEN}" | jq -r '.principals[]'
# 如果用户不存在，创建
if ! id "$USER" &>/dev/null; then
  useradd -m -s /bin/bash "$USER"
fi
```

#### E. Web Terminal（P2）

基于 xterm.js + WebSocket，OneSystem API Server 增加 WebSocket 端点：

```
浏览器 → WebSocket /api/v1/ssh/ws → OneSystem API → step-ca 签发证书 → SSH 到目标节点
```

可参考开源实现：`nicksherron/webssh2` 或 `nicksherron/gotty`

---

## 六、实用性分析

### 6.1 OneSystem 实际使用场景匹配

| 场景 | Teleport 方案 | step-ca 方案 | 实用性评估 |
|------|:------------:|:------------:|-----------|
| 开发者 SSH 登录节点 | `one ssh --teleport node` | `one ssh --cert node` | ✅ 完全等价，证书直连 |
| 新节点上线自动注册 | EventBus → tctl nodes add | EventBus → cloud-init/Host cert | ✅ 等价，step-ca 更标准 |
| 按 namespace 控制 SSH 权限 | tctl create role | AuthorizedPrincipals 文件 | ✅ 等价，更轻量 |
| 成员加入/离开 namespace | EventBus → tctl users update | EventBus → 更新 principal 配置 | ✅ 等价 |
| 会话录制审计 | Teleport 内置 | asciinema/ttyrec + PAM | ⚠️ 需自建，但方案成熟 |
| Web Terminal | Teleport Web UI | 需自建 xterm.js | ⚠️ 需开发，非首期需求 |
| 实时会话监控 | Teleport 内置 | 需自建 | ❌ 复杂度高，P3 |

### 6.2 迁移工作量评估

| 改造项 | 涉及文件 | 工作量 | 说明 |
|--------|---------|:------:|------|
| 替换证书签发 | `pkg/teleport/client.go` → `pkg/sshca/client.go` | 小 | tctl 调用 → step-ca Go SDK |
| 更新 HTTP Handler | `pkg/handlers/ssh.go` | 小 | 替换 teleport.Client 为 sshca.Client |
| 改造 EventBus Adapter | `pkg/extension/teleport_adapter.go` | 中 | tctl role/node 管理 → principal 文件管理 |
| 更新 CLI | `cmd/one/commands/ssh.go` | 小 | 响应格式不变 |
| 部署 step-ca | 新增 `deploy/step-ca/` | 小 | 单二进制 + 配置文件 |
| 节点 sshd 配置 | 新增 `scripts/setup-node-stepca.sh` | 小 | TrustedUserCAKeys + principals |
| 会话录制 | 新增 PAM 配置 + 录制脚本 | 中 | asciinema/ttyrec |

---

## 七、阶段性实施计划

### Phase 3.1：核心替换（1-2 周）

**目标**：用 step-ca 替换 Teleport 证书签发，保持现有 SSH 流程不变

- [ ] 部署 step-ca 服务（单节点）
- [ ] 配置 OIDC Provisioner 对接 OneAuth
- [ ] 配置 JWK Provisioner（API Server 服务端使用）
- [ ] 新建 `pkg/sshca/client.go`（替换 `pkg/teleport/client.go`）
  - `GenerateUserCert()` → 调用 step-ca `/ssh/sign`
  - `GenerateHostCert()` → 签发 Host 证书
  - `GetCARoots()` → 获取 CA 公钥
- [ ] 更新 `pkg/handlers/ssh.go` 使用新 client
- [ ] 更新 `cmd/api-server/main.go` 初始化逻辑
- [ ] 在 1-2 台测试节点配置 sshd 信任 step-ca
- [ ] 验证 `one ssh` 证书登录流程

**验收标准**：`one ssh --cert node-01` 通过 step-ca 签发的证书成功登录

### Phase 3.2：节点管理 + RBAC（1 周）

**目标**：自动化节点注册和权限同步

- [ ] 改造 `pkg/extension/teleport_adapter.go` → `pkg/extension/sshca_adapter.go`
  - `resource.created` → 签发 Host 证书 + 推送 sshd 配置
  - `resource.deleted` → 吊销 Host 证书
  - `namespace.member_added/removed` → 更新 AuthorizedPrincipals
- [ ] 编写节点初始化脚本（替换 `scripts/teleport-deploy-nodes.sh`）
- [ ] 配置 SSHPOP provisioner 实现 Host 证书自动续签
- [ ] 批量迁移现有节点（tegra-ubuntu-01 ~ 09）

**验收标准**：创建资源时自动注册节点；加入 namespace 成员后自动获得 SSH 权限

### Phase 3.3：会话录制 + 审计（1 周）

**目标**：补足会话录制能力，满足审计合规

- [ ] 选定录制方案（推荐 asciinema，asciicast 格式可搜索）
- [ ] 编写 PAM 配置 + 录制启停脚本
- [ ] 部署到所有受管节点
- [ ] 实现录制文件集中收集（SFTP 隧道或 rsync）
- [ ] OneSystem API 增加 `GET /api/v1/ssh/sessions` 查询录制列表
- [ ] OneSystem API 增加 `GET /api/v1/ssh/sessions/:id/replay` 回放接口

**验收标准**：SSH 会话自动录制，可通过 API 查询和回放

### Phase 3.4（可选）：增强功能

**Web Terminal（P2）**：
- [ ] 基于 xterm.js 实现浏览器 SSH
- [ ] WebSocket 端点 `/api/v1/ssh/ws`

**自动 OS 用户创建（P2）**：
- [ ] AuthorizedPrincipalsCommand 脚本
- [ ] 自动 useradd

**实时监控（P3）**：
- [ ] 审计日志实时流
- [ ] 管理员实时查看/断开会话

---

## 八、风险与缓解

| 风险 | 概率 | 影响 | 缓解措施 |
|------|:----:|:----:|---------|
| OneAuth OIDC 与 step-ca Provisioner 不兼容 | 低 | 高 | step-ca 支持标准 OIDC，OneAuth 基于 Hydra 完全合规；Phase 3.1 第一步验证 |
| step-ca 单点故障 | 中 | 中 | 证书有 8h TTL，CA 短暂宕机不影响已签发证书；后续可 HA 部署 |
| 会话录制方案不够企业级 | 低 | 低 | asciinema/ttyrec 被 OVH 在 PCI-DSS 环境验证；如需升级可引入 JumpServer KoKo 组件 |
| 迁移期间 SSH 服务中断 | 低 | 高 | 保持密码模式作为 fallback；新旧方案并行运行，逐节点迁移 |

---

## 九、结论

**推荐方案**：**step-ca 为核心**，自建 RBAC/审计/录制

**核心理由**：
1. 与 OneSystem 现有证书架构 1:1 映射，迁移成本最低
2. Apache 2.0 许可，无商业限制
3. Go SDK 直接集成，无外部进程依赖（告别 tctl wrapper）
4. 轻量部署（单二进制），与 Go 微内核理念一致
5. 会话录制等缺失功能有成熟的补足方案

**不推荐的方案**：
- Boundary：TCP 代理模式与现有证书架构不兼容，会话录制需付费
- JumpServer：功能完整但部署过重，Python 栈与 Go 微内核不搭
- BAMF：功能理想但太新，生产风险高
- OPKSSH：OneAuth (Hydra) 兼容性未验证，不支持 Host 证书
