# OneSystem 生产环境部署

## 目录结构

```
deploy/prod/
├── deploy.sh                     # 一键部署脚本
├── docker-compose.yml            # API Server 容器编排
├── docker-compose.traefik.yml    # Traefik 反向代理
├── .env.example                  # 环境变量模板
├── tbot.yaml                     # Teleport Bot 配置模板
├── traefik/
│   └── conf.d/
│       └── onesystem.yml         # Traefik 路由规则
└── README.md
```

部署后宿主机目录：

```
/app/one-system/
├── .env                          # 环境变量
├── docker-compose.yml            # API Server
├── docker-compose.traefik.yml    # Traefik (可选)
├── config/
│   └── tbot.yaml                 # Teleport Bot 配置
├── teleport/
│   ├── identity/                 # tbot 身份文件
│   └── bot/                      # tbot 内部存储
├── traefik/
│   ├── letsencrypt/              # TLS 证书 (自动生成)
│   ├── conf.d/                   # 路由规则
│   └── logs/                     # 访问日志
└── logs/
```

---

## 前置条件

| 组件 | 要求 |
|------|------|
| Docker | ≥ 24.0 + Compose V2 |
| PostgreSQL | ≥ 15，运行在宿主机 ([配置见下方](#postgresql-配置)) |
| tbot | 已在宿主机运行 (systemd 服务) |
| Teleport Hub | 已部署 ([部署指南](../../docs/Phase2/Teleport_Deployment_Guide.md)) |

---

## 快速部署

```bash
# 首次: 构建镜像 + 部署 API + Traefik
bash deploy/prod/deploy.sh latest --build --traefik

# 编辑配置 (首次会提示)
vi /app/one-system/.env
vi /app/one-system/config/tbot.yaml

# 启动
cd /app/one-system
docker compose up -d
docker compose -f docker-compose.traefik.yml up -d
```

---

## PostgreSQL 配置

API Server 使用 `network_mode: host`，通过 `127.0.0.1:5432` 直接访问宿主机 PostgreSQL。

### 安装

```bash
sudo apt-get update && sudo apt-get install -y postgresql postgresql-contrib
sudo systemctl enable postgresql && sudo systemctl start postgresql
```

### 创建数据库

```bash
sudo -u postgres psql <<'SQL'
CREATE USER onesystem WITH PASSWORD 'your_secure_password';
CREATE DATABASE onesystem OWNER onesystem;
GRANT ALL PRIVILEGES ON DATABASE onesystem TO onesystem;
SQL
```

### 认证配置

编辑 `pg_hba.conf`（通常 `/etc/postgresql/15/main/pg_hba.conf`）：

```
# TYPE  DATABASE        USER            ADDRESS                 METHOD
local   onesystem       onesystem                               md5
host    onesystem       onesystem       127.0.0.1/32            md5
```

### 监听配置

确认 `postgresql.conf`（默认即可）：

```
listen_addresses = 'localhost'
port = 5432
```

### 验证

```bash
sudo systemctl restart postgresql
psql -h 127.0.0.1 -U onesystem -d onesystem -c "SELECT 1;"
```

> **网络原理**: `network_mode: host` 让容器共享宿主机网络栈，容器内 `127.0.0.1` = 宿主机本身。

---

## Traefik 反向代理

Traefik 作为前置代理，处理 TLS 终止和域名路由。

### 路由规则

| 域名 | 后端 |
|------|------|
| `api.h2os.cloud` | `127.0.0.1:8080` (API Server) |
| `one-auth.h2os.cloud` | `127.0.0.1:4433` (OneAuth) |

### TLS 证书

使用 Let's Encrypt DNS-01 challenge（适用于 80 端口不可用的环境）。

需在 `.env` 中配置 DNS 提供商凭证：

```bash
# Cloudflare 示例
CF_API_EMAIL=admin@h2os.cloud
CF_DNS_API_TOKEN=your_cloudflare_api_token
```

### 自定义路由

编辑 `/app/one-system/traefik/conf.d/onesystem.yml` 添加新服务路由：

```yaml
http:
  routers:
    new-service:
      rule: "Host(`new.h2os.cloud`)"
      entryPoints: [websecure]
      service: new-service
      tls:
        certResolver: letsencrypt
  services:
    new-service:
      loadBalancer:
        servers:
          - url: "http://127.0.0.1:PORT"
```

Traefik 会自动检测文件变更，无需重启。

### 管理

```bash
cd /app/one-system

# 启停 Traefik
docker compose -f docker-compose.traefik.yml up -d
docker compose -f docker-compose.traefik.yml down

# 查看日志
docker logs -f onesystem-traefik
tail -f /app/one-system/traefik/logs/access.log

# Dashboard (仅本地)
curl http://localhost:8080/api/overview
```

---

## 常用命令

```bash
cd /app/one-system

# 全部启动
docker compose up -d
docker compose -f docker-compose.traefik.yml up -d

# 全部停止
docker compose down
docker compose -f docker-compose.traefik.yml down

# 查看状态
docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Ports}}"

# 查看日志
docker compose logs -f

# 重启 API Server
docker compose restart api-server

# 更新部署
docker compose pull && docker compose up -d
```

---

## 环境变量

| 变量 | 必填 | 默认值 | 说明 |
|------|------|--------|------|
| `SERVER_PORT` | ✅ | 8080 | API 端口 |
| `DB_HOST` | ✅ | 127.0.0.1 | PostgreSQL 地址 |
| `DB_PORT` | ✅ | 5432 | PostgreSQL 端口 |
| `DB_USER` | ✅ | onesystem | 数据库用户 |
| `DB_PASSWORD` | ✅ | - | 数据库密码 |
| `DB_NAME` | ✅ | onesystem | 数据库名 |
| `ONEAUTH_BASE_URL` | ✅ | - | OneAuth 地址 |
| `ONEAUTH_CLIENT_ID` | ✅ | - | OAuth2 Client ID |
| `ONEAUTH_CLIENT_SECRET` | ✅ | - | OAuth2 Secret |
| `TELEPORT_AUTH_SERVER` | 可选 | - | Teleport Proxy (空=禁用 SSH 证书) |
| `TELEPORT_BOT_IDENTITY_FILE` | 可选 | - | tbot 身份文件路径 |
| `CF_API_EMAIL` | 可选 | - | Cloudflare Email (Traefik TLS) |
| `CF_DNS_API_TOKEN` | 可选 | - | Cloudflare API Token (Traefik TLS) |
