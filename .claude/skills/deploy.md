---
name: OneSystem Deployment
description: OneSystem 生产环境部署与更新指南。包含架构概览、CI/Jenkins 构建、镜像推送、首次部署、日常更新、回滚、Admin Dashboard 构建、故障排查。
---

# OneSystem 部署 Skill

## 一、部署架构

```
CI/Jenkins 或 开发者本地             生产服务器 (Linux)
┌───────────────────┐              ┌─────────────────────────┐
│ docker buildx     │  --push      │ registry.h2os.cloud      │
│ build + push      │ ───────────→ └───────────┬─────────────┘
└───────────────────┘                docker pull│
                                               ▼
                                   ┌─────────────────────────┐
                                   │ /app/one-system/         │
                                   │  ├── .env                │
                                   │  ├── docker-compose.yml  │
                                   │  └── one-system 容器     │
                                   │       ↓ host network     │
                                   │  PostgreSQL :5432        │
                                   │  Traefik reverse proxy   │
                                   └─────────────────────────┘
```

| 组件 | 说明 |
|------|------|
| 容器 | `one-system`，host 网络模式 |
| 数据库 | 宿主机 PostgreSQL（127.0.0.1:5432）|
| 镜像 | `registry.h2os.cloud/one-system:TAG` |
| 基础镜像 | `ubuntu:24.04`（构建）/ `golang:1.25.7`（编译） |
| 部署目录 | `/app/one-system/` |
| 健康端点 | `GET http://localhost:8080/health` |
| 反向代理 | Traefik（独立运行，docker network `traefik`） |

## 二、镜像构建

### Dockerfile

多阶段构建：`golang:1.25.7` 编译 → `ubuntu:24.04` 运行时（含 Teleport tctl）。

```bash
# CI/Jenkins: 构建并直接推送（buildx --push，不需要本地镜像）
bash deploy/prod/update.sh latest --build --push

# 本地开发: 构建并加载到本地 docker（buildx --load）
bash deploy/prod/update.sh latest --build
```

> **重要**: 构建使用 `docker buildx`。`--build --push` 会使用 `buildx --push` 直接从 cache 推送到 registry，无需先 load 到本地再 push。

### Makefile 构建

```bash
make server                 # 构建 API Server（不含 Admin UI）
make server-with-admin      # 构建 API Server（含 Admin Dashboard）
make cli                    # 构建 CLI 工具
make release                # Release 构建（stripped, 含 Admin UI）
make docker-image           # Docker 镜像构建
make docker-push            # 构建并推送
```

### Admin Dashboard 构建

```bash
make admin-install          # npm ci 安装前端依赖
make admin-build            # Vite 构建 → cmd/api-server/admin_dist/
make admin-dev              # 前端 HMR 开发服务器
make build-with-admin       # Go 构建（-tags admin_embed 嵌入前端）
```

Admin UI 通过 Go build tag `admin_embed` 条件编译嵌入：
- `cmd/api-server/admin_embed.go` — 有 tag 时嵌入 `admin_dist/`
- `cmd/api-server/admin_noembed.go` — 无 tag 时返回 404
- 访问路径: `/admin/`

## 三、CI/Jenkins 流程

Jenkins 执行：
```bash
bash deploy/prod/update.sh latest --build --push
```

此命令仅构建+推送，**跳过所有远程部署检查**（不需要 Traefik 网络、不需要 SSH 到生产服务器）。

## 四、首次部署

```bash
# 在生产服务器上执行
bash deploy/prod/deploy.sh latest --build --traefik
```

首次运行会：
1. 创建 `/app/one-system/` 目录结构
2. 拷贝 `.env.example` → `.env`（**需手动编辑**）
3. 拷贝 `tbot.yaml`、`docker-compose.yml`
4. 自动创建 PostgreSQL 数据库（如 psql 可用）
5. 提示编辑完配置后再启动

关键配置项（`.env`）：
- `DB_PASSWORD` — PostgreSQL 密码
- `ONEAUTH_CLIENT_SECRET` — OneAuth 客户端密钥
- `SOPS_AGE_KEY` 或 `SOPS_AGE_KEY_FILE` — SOPS 加密密钥
- `STEP_CA_URL` / `STEP_CA_JWK_KEY_FILE` — step-ca SSH CA（可选）

## 五、日常更新

```bash
# 完整流程：构建 → 推送 → SSH 远程部署
bash deploy/prod/update.sh latest --build --push --host root@prod-ip

# 仅远程拉取重启（镜像已在 registry）
bash deploy/prod/update.sh latest --host root@prod-ip

# CI 模式：仅构建+推送（无远程部署）
bash deploy/prod/update.sh latest --build --push
```

`update.sh` 流程：
1. 构建镜像（`--build`，使用 buildx）
2. 推送到 registry（`--push`，buildx --push 直推）
3. **仅 build+push 时到此结束，跳过后续步骤**
4. 备份当前运行镜像 digest
5. 拉取新镜像并重启容器
6. 健康检查（30s 超时）
7. 失败自动回滚

## 六、回滚

```bash
# 手动回滚
bash deploy/prod/update.sh --rollback
bash deploy/prod/update.sh --rollback --host root@prod-ip
```

机制：更新前将当前镜像 digest 保存到 `/app/one-system/.last-image`，回滚时 re-tag 并重启。

## 七、健康检查与故障排查

```bash
# 健康检查
curl -sf http://localhost:8080/health

# 容器状态
docker ps --filter "name=one-system"

# 实时日志
docker logs -f one-system

# 数据库连通性
psql -h 127.0.0.1 -U onesystem -d onesystem -c "SELECT 1"
```

常见问题：
- **启动失败** → 检查 `.env` 中 DB_PASSWORD、ONEAUTH_CLIENT_SECRET
- **启动时打印配置摘要** → 检查日志中 `Configuration` 块确认配置加载正确
- **403** → OneAuth token 验证失败，检查 ONEAUTH_BASE_URL
- **SSH 证书失败** → Teleport: 检查 identity 文件；step-ca: 检查 STEP_CA_URL
- **Admin 页面 404** → 确认构建时使用了 `-tags admin_embed`，且 `admin_dist/` 存在

## 八、关键文件

| 文件 | 用途 |
|------|------|
| `Dockerfile` | 多阶段构建（golang → ubuntu:24.04） |
| `Makefile` | 构建目标（server, cli, admin, release, docker） |
| `deploy/prod/deploy.sh` | 首次部署 |
| `deploy/prod/update.sh` | 日常更新（支持 buildx） |
| `deploy/prod/docker-compose.yml` | host 网络模式 compose |
| `deploy/prod/docker-compose.traefik.yml` | Traefik 集成 |
| `deploy/prod/traefik/` | Traefik 配置 |
| `deploy/prod/.env.example` | 环境变量模板 |
| `deploy/step-ca/` | step-ca SSH CA 部署 |
| `web/admin/` | Admin Dashboard 前端源码 |
| `cmd/api-server/admin_embed.go` | Admin UI 嵌入（build tag） |

## 九、注意事项

- PostgreSQL 在宿主机运行，**不在 Docker 内**（network_mode: host）
- 单容器架构，重启有 3-5 秒不可用窗口
- 生产部署应基于 `main` 分支
- `.env` 包含敏感信息，**禁止提交到 Git**
- registry 需要 `docker login registry.h2os.cloud`
- `admin_dist/` 是构建产物，已在 `.gitignore` 中排除
- CI 构建只需 `--build --push`，不需要远程服务器连接
