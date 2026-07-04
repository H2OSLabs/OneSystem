# OneAuth OAuth2 Client 注册指南

OneSystem 需要在 OneAuth (Hydra) 中注册以下 OAuth2 Client。

---

## Client 清单

| Client ID | 用途 | 类型 | 认证方式 | 代码位置 |
|-----------|------|------|----------|----------|
| `onesystem-cli` | CLI `one login` 浏览器 OAuth2 流程 | Public | PKCE (无 secret) | `cmd/one/commands/login.go` |
| `cli-tool` | CLI `one login -u -p` 原生登录 | Public | 无 (用户名密码直传) | `pkg/auth/client.go` |
| `onesystem-server` | API Server 后端 Token 校验/刷新 | Confidential | client_secret | `internal/config/config.go` (.env `ONEAUTH_CLIENT_ID`) |

> **说明**: `onesystem-cli` 和 `cli-tool` 是两种 CLI 登录模式使用的不同 client。
> `onesystem-server` 是 API Server 用于后端服务间通信的 confidential client。

---

## 前置条件

以下命令在 **OneAuth 服务器** 上执行，需要 Hydra Admin API 访问权限：

```bash
# Hydra Admin API 地址 (不对外暴露)
HYDRA_ADMIN=http://127.0.0.1:4445
```

---

## 1. onesystem-cli (浏览器 OAuth2 登录)

用于 `one login` 命令的浏览器 OAuth2 PKCE 流程。

### 创建

```bash
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id onesystem-cli \
  --name "OneSystem CLI (Browser OAuth2)" \
  --grant-type authorization_code,refresh_token \
  --response-type code \
  --scope openid,profile,offline \
  --redirect-uri http://localhost:8888/callback \
  --token-endpoint-auth-method none
```

### 查看

```bash
hydra get oauth2-client onesystem-cli --endpoint $HYDRA_ADMIN
# 或
curl $HYDRA_ADMIN/admin/clients/onesystem-cli | jq .
```

### 更新

```bash
hydra update oauth2-client onesystem-cli \
  --endpoint $HYDRA_ADMIN \
  --name "OneSystem CLI (Browser OAuth2)" \
  --grant-type authorization_code,refresh_token \
  --response-type code \
  --scope openid,profile,offline \
  --redirect-uri http://localhost:8888/callback \
  --token-endpoint-auth-method none
```

### 删除

```bash
hydra delete oauth2-client onesystem-cli --endpoint $HYDRA_ADMIN
```

---

## 2. cli-tool (原生用户名密码登录)

用于 `one login -u <user> -p <password>` 的原生登录模式（自动化/CI 场景）。

### 创建

```bash
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id cli-tool \
  --name "OneSystem CLI (Native Login)" \
  --grant-type password,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method none
```

### 查看

```bash
hydra get oauth2-client cli-tool --endpoint $HYDRA_ADMIN
```

### 更新

```bash
hydra update oauth2-client cli-tool \
  --endpoint $HYDRA_ADMIN \
  --name "OneSystem CLI (Native Login)" \
  --grant-type password,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method none
```

### 删除

```bash
hydra delete oauth2-client cli-tool --endpoint $HYDRA_ADMIN
```

---

## 3. onesystem-server (API Server 后端)

API Server 用于 Token 校验（introspect）、刷新等后端操作。配置在 `.env` 的 `ONEAUTH_CLIENT_ID` / `ONEAUTH_CLIENT_SECRET`。

### 创建

```bash
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id onesystem-server \
  --name "OneSystem API Server" \
  --secret "YOUR_STRONG_SECRET_HERE" \
  --grant-type client_credentials,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method client_secret_post
```

> ⚠️ 记录生成的 secret，写入 `.env` 的 `ONEAUTH_CLIENT_SECRET`。

### 查看

```bash
hydra get oauth2-client onesystem-server --endpoint $HYDRA_ADMIN
```

### 更新

```bash
hydra update oauth2-client onesystem-server \
  --endpoint $HYDRA_ADMIN \
  --name "OneSystem API Server" \
  --secret "NEW_SECRET_HERE" \
  --grant-type client_credentials,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method client_secret_post
```

### 删除

```bash
hydra delete oauth2-client onesystem-server --endpoint $HYDRA_ADMIN
```

---

## 一键注册脚本

```bash
#!/bin/bash
# register-oauth-clients.sh
# 在 OneAuth 服务器上执行

set -e

HYDRA_ADMIN=${HYDRA_ADMIN:-http://127.0.0.1:4445}
SERVER_SECRET=${1:-$(openssl rand -hex 32)}

echo "=== Registering OneSystem OAuth2 Clients ==="
echo ""

# 1. onesystem-cli (Browser OAuth2 + PKCE)
echo "--- Creating onesystem-cli ---"
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id onesystem-cli \
  --name "OneSystem CLI (Browser OAuth2)" \
  --grant-type authorization_code,refresh_token \
  --response-type code \
  --scope openid,profile,offline \
  --redirect-uri http://localhost:8888/callback \
  --token-endpoint-auth-method none \
  2>/dev/null && echo "[OK] onesystem-cli created" || echo "[SKIP] onesystem-cli already exists"

# 2. cli-tool (Native Login)
echo "--- Creating cli-tool ---"
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id cli-tool \
  --name "OneSystem CLI (Native Login)" \
  --grant-type password,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method none \
  2>/dev/null && echo "[OK] cli-tool created" || echo "[SKIP] cli-tool already exists"

# 3. onesystem-server (API Server Backend)
echo "--- Creating onesystem-server ---"
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id onesystem-server \
  --name "OneSystem API Server" \
  --secret "$SERVER_SECRET" \
  --grant-type client_credentials,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method client_secret_post \
  2>/dev/null && echo "[OK] onesystem-server created" || echo "[SKIP] onesystem-server already exists"

echo ""
echo "=== Done ==="
echo ""
echo "Update your .env with:"
echo "  ONEAUTH_CLIENT_ID=onesystem-server"
echo "  ONEAUTH_CLIENT_SECRET=$SERVER_SECRET"
```

---

## 验证

```bash
# 列出所有已注册 client
curl $HYDRA_ADMIN/admin/clients | jq '.[].client_id'

# 期望输出:
# "onesystem-cli"
# "cli-tool"
# "onesystem-server"
```

---

## .env 对应关系

```env
# API Server 使用 onesystem-server
ONEAUTH_CLIENT_ID=onesystem-server
ONEAUTH_CLIENT_SECRET=<hydra 创建时的 secret>

# CLI 自动使用:
#   one login            → onesystem-cli (PKCE)
#   one login -u -p      → cli-tool (native)
```
