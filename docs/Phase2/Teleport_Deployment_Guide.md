# Teleport Hub 部署指南

> 本文档记录了 Teleport Hub 部署的完整命令和配置，基于 2026-02-09 ~ 02-10 的实际测试。

## 环境概览

| 角色 | 主机名 | IP | 说明 |
|------|--------|-----|------|
| **Teleport Hub** | tegra-ubuntu-10 | 180.152.69.194 | Teleport Auth + Proxy + Node，电信宽带直连 |
| **OneAuth Server** | iZuf6j1sceb6djk5xd55ogZ | (阿里云) | 运行 tbot、OneSystem API Server |

**关键限制**: 电信宽带封锁 80/443/8080/8443 端口，Teleport Proxy 使用 **13443** 非标准端口。

---

## 一、Teleport Hub 部署

> 📍 在 **Teleport Hub (180.152.69.194)** 上执行

### 1.1 安装 Teleport v16.4.10

```bash
curl https://goteleport.com/static/install.sh | bash -s 16.4.10
```

验证：
```bash
teleport version
# Teleport v16.4.10
```

### 1.2 申请 TLS 证书 (DNS-01 验证)

由于 80 端口被封锁，无法使用 Let's Encrypt HTTP-01 验证，改用手动 DNS 验证：

```bash
# 安装 certbot
apt-get install -y certbot

# 手动 DNS 验证方式
certbot certonly --manual --preferred-challenges dns -d teleport.h2os.cloud
```

执行后 certbot 会提示：
```
Please deploy a DNS TXT record under the name:
_acme-challenge.teleport.h2os.cloud
with the following value:
xxxxxxxxxxxxxxxxxxxxxxxxxxx
```

操作步骤：
1. **不要按回车**
2. 去 DNS 管理面板添加 TXT 记录：名称 `_acme-challenge.teleport`，值为 certbot 提示的字符串
3. 等待 1-2 分钟生效后，按回车继续

证书路径：
- 证书: `/etc/letsencrypt/live/teleport.h2os.cloud/fullchain.pem`
- 私钥: `/etc/letsencrypt/live/teleport.h2os.cloud/privkey.pem`

### 1.3 配置 Teleport

```bash
cat <<'EOF' | sudo tee /etc/teleport.yaml
version: v3
teleport:
  nodename: teleport-hub
  data_dir: /var/lib/teleport
  log:
    output: stderr
    severity: INFO

auth_service:
  enabled: true
  listen_addr: 0.0.0.0:3025
  cluster_name: teleport.h2os.cloud
  authentication:
    type: local
    second_factor: otp

proxy_service:
  enabled: true
  web_listen_addr: 0.0.0.0:13443
  public_addr: teleport.h2os.cloud:13443
  tunnel_listen_addr: 0.0.0.0:3024
  https_cert_file: /etc/letsencrypt/live/teleport.h2os.cloud/fullchain.pem
  https_key_file: /etc/letsencrypt/live/teleport.h2os.cloud/privkey.pem

ssh_service:
  enabled: true
  listen_addr: 0.0.0.0:3022
EOF
```

### 1.4 配置防火墙

```bash
# 放行 Teleport 端口
iptables -A INPUT -p tcp --dport 13443 -j ACCEPT   # Web/Proxy
iptables -A INPUT -p tcp --dport 3025 -j ACCEPT    # Auth API
iptables -A INPUT -p tcp --dport 3024 -j ACCEPT    # Tunnel
iptables -A INPUT -p tcp --dport 3022 -j ACCEPT    # SSH Node

# 持久化规则
apt-get install -y iptables-persistent
netfilter-persistent save
```

### 1.5 启动 Teleport

```bash
# 清除旧数据 (如有)
sudo rm -rf /var/lib/teleport

# 启动
sudo systemctl enable teleport
sudo systemctl start teleport

# 验证
sudo systemctl status teleport
ss -tlnp | grep -E '(13443|3025|3024|3022)'
```

预期输出（端口监听）：
```
LISTEN *:13443  users:(("teleport",...))
LISTEN *:3025   users:(("teleport",...))
LISTEN *:3024   users:(("teleport",...))
LISTEN *:3022   users:(("teleport",...))
```

### 1.6 创建管理员用户

```bash
sudo tctl users add admin --roles=editor,access --logins=root,ubuntu
```

输出 Invite URL (注意端口为 13443)：
```
https://teleport.h2os.cloud:13443/web/invite/<token>
```

### 1.7 访问 Web UI

浏览器打开 `https://teleport.h2os.cloud:13443`，使用 Invite URL 完成管理员注册。

---

## 二、创建 OneSystem Bot

> 📍 在 **Teleport Hub (180.152.69.194)** 上执行

### 2.1 创建 Bot 并获取 Token

```bash
# 创建 Bot
sudo tctl bots add onesystem --roles=access,editor

# 如果已存在，先删除
# sudo tctl bots rm onesystem
# sudo tctl bots add onesystem --roles=access,editor
```

**记录输出的 Token**（59 分钟有效，需尽快在 OneAuth Server 使用）。

---

## 三、OneAuth Server 配置 tbot

> 📍 在 **OneAuth Server (iZuf6j1sceb6djk5xd55ogZ)** 上执行

### 3.1 安装 Teleport (tbot)

```bash
curl https://goteleport.com/static/install.sh | bash -s 16.4.10
```

### 3.2 首次加入 (oneshot 模式)

```bash
sudo mkdir -p /var/lib/onesystem/teleport

sudo tbot start \
   --destination-dir=/var/lib/onesystem/teleport \
   --token=<上一步获取的Token> \
   --proxy-server=teleport.h2os.cloud:13443 \
   --join-method=token \
   --insecure \
   --oneshot
```

成功标志：
```
Successfully registered via proxy server.
Service finished service:identity-output
```

### 3.3 配置 tbot 持续运行

创建配置文件：
```bash
cat <<EOF | sudo tee /etc/tbot.yaml
version: v2
proxy_server: teleport.h2os.cloud:13443
onboarding:
  join_method: token
  token: <Token>
storage:
  type: directory
  path: /var/lib/teleport/bot
outputs:
  - type: identity
    destination:
      type: directory
      path: /var/lib/onesystem/teleport
EOF
```

创建 systemd 服务：
```bash
cat <<EOF | sudo tee /etc/systemd/system/tbot.service
[Unit]
Description=Teleport Machine ID Bot
After=network.target

[Service]
Type=simple
ExecStart=/usr/local/bin/tbot start -c /etc/tbot.yaml --insecure
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable tbot
sudo systemctl start tbot
sudo systemctl status tbot
```

### 3.4 验证身份文件

```bash
ls -la /var/lib/onesystem/teleport/
# 应看到 identity 等文件
```

---

## 四、DNS 记录

| 类型 | 名称 | 值 | 说明 |
|------|------|-----|------|
| A | teleport.h2os.cloud | 180.152.69.194 | Teleport Hub |
| TXT | _acme-challenge.teleport | (certbot生成) | Let's Encrypt 验证 (申请时临时添加) |

---

## 五、端口清单

| 端口 | 协议 | 服务 | 方向 |
|------|------|------|------|
| **13443** | TCP | Teleport Web/Proxy (替代 443) | Inbound |
| **3025** | TCP | Teleport Auth gRPC API | Internal |
| **3024** | TCP | Teleport Reverse Tunnel | Internal |
| **3022** | TCP | Teleport SSH Node | Internal |

---

## 六、OneSystem API Server 配置

OneAuth Server 上的 `.env` 需添加：

```env
TELEPORT_AUTH_SERVER=teleport.h2os.cloud:13443
TELEPORT_BOT_IDENTITY_FILE=/var/lib/onesystem/teleport/identity
```

---

## 七、常见问题

### Q: 电信宽带封锁端口
**A**: 80/443/8080/8443 被封锁，Teleport Proxy 使用 13443 端口，Let's Encrypt 使用 DNS-01 验证。

### Q: tbot 报错 "join method must be provided"
**A**: 持续模式需要配置文件 (`/etc/tbot.yaml`)，不能只用 CLI 参数。

### Q: tbot 报错 "connection refused on 3024"
**A**: 需在 `teleport.yaml` 中配置 `tunnel_listen_addr: 0.0.0.0:3024`。

### Q: Bot 已存在 "user bot-onesystem already registered"
**A**: 先删除再重建：`sudo tctl bots rm onesystem && sudo tctl bots add onesystem --roles=access,editor`

### Q: 证书续期
**A**: 运行 `certbot renew --manual` 需要手动操作。生产环境建议迁移到支持 DNS API 的验证方式或使用云服务器。

---

## 八、Teleport Role 配置

> 📍 在 **Teleport Hub (180.152.69.194)** 上执行

### 8.1 创建自动用户 Role

此 Role 实现多用户隔离：每个 OneAuth 用户通过 `one ssh --teleport` 登录时，Node 上自动创建同名 Linux 用户。

配置文件: `deploy/teleport/teleport-role-auto-user.yaml`

```bash
# 在 Teleport Hub 上执行
cat <<'EOF' | sudo tctl create -f
kind: role
version: v7
metadata:
  name: auto-user-ssh
spec:
  allow:
    logins: ["{{internal.logins}}"]
    node_labels:
      "*": "*"
  options:
    create_host_user_mode: keep
    create_host_user_default_shell: /bin/bash
    max_session_ttl: 24h
    enhanced_recording:
      - command
      - network
EOF
```

验证：
```bash
sudo tctl get role/auto-user-ssh
```

### 8.2 更新 Bot Role

将 `auto-user-ssh` 添加到 OneSystem Bot，使 Certificate Bridge 签发的证书支持自动创建用户：

```bash
sudo tctl bots update onesystem --add-roles=auto-user-ssh
```

验证 Bot 的 Role 列表：
```bash
sudo tctl bots ls
# 应显示 onesystem bot 包含 access, editor, auto-user-ssh
```

### 8.3 用户隔离架构

```
用户 zhangsan → one ssh --teleport node01
    ↓
OneSystem API → tctl auth sign --user=zhangsan
    ↓
CLI 收到证书 → SSH 直连 node01:3022
    ↓
Teleport Agent → 检测无 zhangsan 用户 → 自动创建
    ↓
zhangsan@node01:~$ (独立 home 目录、权限)
```

| 特性 | 说明 |
|------|------|
| 用户隔离 | 每个用户独立 Linux 账户 |
| Home 目录 | `/home/<username>` 自动创建 |
| 权限 | 非 root，需要 sudo 权限另行配置 |
| 审计 | 所有操作通过 Teleport 审计，可在 Web UI 回放 |
| 清理 | `create_host_user_mode: keep` 保留用户; 改为 `insecure-drop` 则会话结束后删除 |

---

## 九、审计与合规

### 9.1 审计范围

无论**直连 (node:3022)** 还是**通过 Proxy 隧道**，Teleport Agent 都会记录：

| 审计项 | 说明 |
|--------|------|
| 登录/登出 | 完整的 session 生命周期 |
| 会话录屏 | 终端操作回放 (Web UI → Activity) |
| 命令记录 | 增强录制模式下记录所有执行的命令 |
| 文件传输 | SCP/SFTP 操作记录 |

### 9.2 查看审计日志

```bash
# Hub 上查看最近事件
sudo tctl events ls

# Web UI 查看
# 访问 https://teleport.h2os.cloud:13443 → Activity
```
