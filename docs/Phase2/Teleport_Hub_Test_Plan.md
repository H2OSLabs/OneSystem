# Teleport Hub Test Plan (Production OneAuth Integration)

## 1. 目标 (Objective)
在**公网** Linux 服务器上以 **Hub (中心)** 模式部署 Teleport，并集成线上 OneAuth (one-auth.h2os.cloud) 进行 OIDC 认证。验证从 Client 到 Hub 的完整链路。

## 2. 测试架构 (Architecture)
*   **OneSystem OneAuth (IdP)**: `https://one-auth.h2os.cloud`
*   **Teleport Hub (Auth + Proxy)**: `https://<YOUR-TELEPORT-DOMAIN>` (部署在公网服务器)
*   **Teleport Node (Spoke)**: 任何其他测试节点 (可选)
*   **User Client**: 本地 tsh / Web Browser

## 3. 测试准备 (Prerequisites)

### 3.1 基础设施需求 (Infrastructure Requirements)

**A. 硬件配置 (Hardware)**
*   **CPU**: 2 vCPU (推荐 4 vCPU 以备扩展)
*   **内存**: 4 GB RAM (最低 2 GB)
*   **磁盘**: 40 GB SSD (如果不接 S3，建议 100 GB+ 用于审计日志)

**B. 网络与系统 (Network & OS)**
*   **OS**: Ubuntu 22.04 LTS (推荐) 或 CentOS 9 Stream
*   **IP**: **必须拥有固定公网 IP** (假设为 `1.2.3.4`)
*   **域名**: **必须拥有一个有效域名** (如 `teleport.example.com`) 指向该 IP (用于申请 SSL 证书)。

**C. 防火墙端口 (Inbound Ports)**
请在云厂商安全组放行以下端口：
*   `443` (TCP): **HTTPS Console** (Web UI) 和 **Reverse Tunnel** (节点反向连接)，这是最重要的端口。
*   `3023` (TCP): **SSH Proxy** (用户通过 tsh/ssh 客户端连接的端口)。
*   `3025` (TCP): **Auth Service** (用于 tctl 远程管理或 Spoke 节点心跳，OneSystem 也连接此端口)。
*   `3080` (TCP): (可选) 如果不复用 443，Web UI默认在此端口。本方案复用 443，可不开。
*   `3022` (TCP): **SSH Node** (Hub 本身的 SSH 服务，建议仅对管理 IP 开放)。

### 3.2 软件依赖
*   **Hydra CLI**: 用于注册 OIDC Client (在 OneAuth 管理端执行)。
*   **Teleport Binary**: 用于部署 Hub。

## 4. 部署方案 (针对 180.152.69.194)

### Step 1: 注册 OneAuth Client
**请在 OneAuth 管理端执行以下命令** (注册 OIDC Client):

```bash
# CALLBACK_URL = https://teleport.h2os.cloud/v1/webapi/oidc/callback

hydra clients create \
    --endpoint https://one-auth-admin.h2os.cloud \
    --id teleport-hub-prod \
    --secret teleport-hub-secret-2026 \
    --grant-types authorization_code,refresh_token \
    --response-types code \
    --scope openid,profile,email,groups \
    --callbacks https://teleport.h2os.cloud/v1/webapi/oidc/callback
```

### Step 2: 安装与配置 (在 180.152.69.194 执行)

**注意**: Teleport v16+ 推荐将动态资源 (如 OIDC Connector) 与静态配置分离。我们将分两步进行：先启动核心服务，再创建 OIDC 连接器。

**1. 安装 Teleport (v16 LTS)**
推荐使用当前最稳定的 **v16 LTS** 系列最新 patch 版本。
*(v17 刚发布不久，生产环境暂不推荐)*

```bash
curl https://goteleport.com/static/install.sh | bash -s 16.4.10
```

**2. 写入静态配置文件 `/etc/teleport.yaml`**
*(移除了内联的 OIDC 配置，避免启动报错)*

```bash
cat <<EOF > /etc/teleport.yaml
version: v3
teleport:
  nodename: hub-180-152-69-194
  data_dir: /var/lib/teleport
  log:
    output: stderr
    severity: INFO

auth_service:
  enabled: "yes"
  cluster_name: "teleport.h2os.cloud"
  authentication:
    type: local # 初始使用 local 模式启动，以便使用 tctl 管理
    second_factor: otp

ssh_service:
  enabled: "yes"
  labels:
    role: hub
    env: prod

proxy_service:
  enabled: "yes"
  public_addr: "teleport.h2os.cloud:443"
  web_listen_addr: "0.0.0.0:443"
  
  # 使用 Let's Encrypt 自动申请证书
  acme:
    enabled: "yes"
    email: "huang.jiajia@h2oslabs.com"
EOF

# 3. 启动服务
sudo systemctl enable teleport
sudo systemctl start teleport

# 4. 检查状态
journalctl -fu teleport
# 等待看到 "acme: obtained certificate"
```

### Step 3: 创建 OIDC 连接器 (动态资源)

服务启动成功后，使用 `tctl` (Teleport 管理工具) 创建连接器。

**1. 创建资源文件 `oidc.yaml`**

```bash
cat <<EOF > oidc.yaml
kind: oidc
version: v3
metadata:
  name: oneauth
spec:
  redirect_url: "https://teleport.h2os.cloud/v1/webapi/oidc/callback"
  issuer_url: "https://one-auth.h2os.cloud"
  client_id: "teleport-hub-prod"
  client_secret: "teleport-hub-secret-2026"
  scope: ["openid", "profile", "email", "groups"]
  claims_to_roles:
    - {claim: "groups", value: "*", roles: ["access", "editor", "auditor"]}
EOF
```

**2. 应用配置**

```bash
# 在 Hub 服务器上执行
sudo tctl create -f oidc.yaml
```

**3. 创建本地管理员 (用于兜底)**

```bash
sudo tctl users add admin --roles=editor,access --logins=root,ubuntu
# 复制输出的 Invite Link，在浏览器打开设置密码
```

### Step 4: DNS 解析确认
请确保 `teleport.h2os.cloud` 的 A 记录已指向 `180.152.69.194`。

### Step 5: 验证登录 (Verification)

---

## ⚠️ 重要发现：OIDC 仅限企业版

**问题**: 执行 `tctl create -f oidc.yaml` 时报错：
```
ERROR: OIDC is only available in Teleport Enterprise
```

**结论**: Teleport OSS (开源版) **不支持** OIDC/SAML/GitHub SSO 集成。这些功能仅在 **Enterprise** 版本中提供。

---

## 替代方案：OneSystem Certificate Bridge

既然无法直接使用 OIDC，我们可以让 **OneSystem 充当证书桥接器**：

### 部署拓扑

```
┌─────────────────────────────────┐     ┌─────────────────────────────────┐
│     OneAuth Server              │     │    Teleport Hub (180.152.69.194)│
│     one-auth.h2os.cloud         │     │    teleport.h2os.cloud          │
├─────────────────────────────────┤     ├─────────────────────────────────┤
│  Kratos (Identity)              │     │  Auth Service (Port 3025)       │
│  Hydra (OAuth2/OIDC)            │     │  Proxy Service (Port 443)       │
│  OneSystem API Server           │────▶│  Node Service (Port 3022)       │
│    (调用 Teleport API)          │     │                                 │
└─────────────────────────────────┘     └─────────────────────────────────┘
```

### 工作流程

```
1. 用户执行 `one login`
   └─▶ OneAuth (Hydra) 完成 OIDC 登录，返回 access_token

2. 用户执行 `one ssh <node>`
   └─▶ OneSystem API (位于 OneAuth Server)
       ├─ 验证用户 access_token
       └─▶ 调用 Teleport Auth API (远程)
           ├─ 使用 Machine ID 身份 (Bot Token)
           └─ 调用 `GenerateUserCerts` 签发 SSH 证书

3. OneSystem 返回证书给用户 CLI
   └─▶ 写入 ~/.tsh/keys/...

4. 用户 CLI 使用证书连接
   └─▶ tsh ssh user@node 或 ssh -i <cert>
```

### 关键配置

**1. 在 Teleport Hub 创建 Machine ID (Bot)**

```bash
# 在 Teleport Hub (180.152.69.194) 执行
cat <<EOF > onesystem-bot.yaml
kind: bot
version: v1
metadata:
  name: onesystem
spec:
  roles: ["access", "editor"]
EOF

sudo tctl create -f onesystem-bot.yaml

# 生成 Bot Token (给 OneSystem API Server 使用)
sudo tctl bots add onesystem --token --roles=access,editor
# 复制输出的 token
```

**2. 在 OneSystem API Server 配置 Bot 凭证**

将 Bot Token 配置到 OneSystem 环境变量或 Secret 中：
```env
TELEPORT_AUTH_SERVER=teleport.h2os.cloud:443
TELEPORT_BOT_TOKEN=<上一步获取的 token>
```

**3. OneSystem 使用 Teleport Go SDK 签发证书**

```go
// pkg/teleport/client.go
import "github.com/gravitational/teleport/api/client"

func SignUserCert(username string, roles []string) ([]byte, error) {
    clt, err := client.New(context.Background(), client.Config{
        Addrs: []string{"teleport.h2os.cloud:443"},
        Credentials: []client.Credentials{
            client.LoadIdentityFile("/path/to/bot/identity"),
        },
    })
    // ... 调用 clt.GenerateUserCerts(...)
}
```

### 当前测试：使用 Local 模式

为了继续当前测试，我们先使用 **Local 模式** 完成基础功能验证：

```bash
# 创建本地管理员
sudo tctl users add admin --roles=editor,access --logins=root,ubuntu
```

复制输出的 Invite URL，在浏览器中完成注册（需 OTP App）。

1.  **Web 登录**:
    *   浏览器访问 `https://teleport-test.h2os.cloud` (您的域名)。
    *   点击 **"Login with OneAuth"**。
    *   跳转至 `one-auth.h2os.cloud` 进行登录。
    *   成功跳回 Teleport Dashboard。

2.  **CLI 登录**:
    ```bash
    # 本地机器
    tsh login --proxy=teleport-test.h2os.cloud --auth=oneauth
    # 成功后查看节点
    tsh ls
    ```

3.  **SSH 连接**:
    ```bash
    tsh ssh root@hub-server-01
    ```

## 5. (可选) 添加 Spoke 节点测试
在另一台机器 (如之前的 `tegra-ubuntu-10`) 上，加入此 Hub。

### Step 4: 生成 Join Token (在 Hub 上)
```bash
# 在 Hub Server 执行
tctl tokens add --type=node --ttl=24h
# 输出: 1a2b3c4d...
```

### Step 5: 配置 Spoke 节点
```bash
# 在 Spoke 节点 (tegra) 执行
# 编辑 /etc/teleport.yaml
version: v3
teleport:
  nodename: tegra-spoke-01
  auth_servers: ["teleport-test.h2os.cloud:443"] # 指向 Hub 域名
  auth_token: "1a2b3c4d..."                      # 上一步生成的 Token

ssh_service:
  enabled: "yes"
  labels:
    env: edge
    type: arm64

proxy_service:
  enabled: "no"
auth_service:
  enabled: "no"
```

```bash
# 重启 Spoke Teleport
sudo systemctl restart teleport
```

### Step 6: 验证 Spoke 连接
回到 Hub 的 Web UI 或本地 `tsh ls`，应该能看到 `tegra-spoke-01` 上线，并可以直接 SSH 连接。
