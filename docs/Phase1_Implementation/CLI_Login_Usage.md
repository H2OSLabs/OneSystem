# OneSystem CLI Login 使用指南

**版本**: v1.0
**日期**: 2026-01-07
**状态**: ✅ 实现完成

---

## 1. 概述

OneSystem CLI 提供两种登录方式：
1. **OAuth2 浏览器流程** (推荐) - 安全性高，支持 MFA
2. **Native 静默登录** - 适用于 CI/CD 和自动化脚本

---

## 2. 前置条件

### 2.1 OneAuth 配置

需要在 OneAuth Hydra 中注册 CLI 客户端：

```yaml
# OneAuth Hydra Client 配置
client_id: onesystem-cli
client_name: OneSystem CLI
grant_types:
  - authorization_code
  - refresh_token
response_types:
  - code
redirect_uris:
  - http://localhost:8888/callback
scope: openid profile offline
token_endpoint_auth_method: none  # 公开客户端
```

**注册命令** (在 OneAuth 服务器执行):
```bash
docker exec -it oneauth-hydra \
  hydra clients create \
    --endpoint http://localhost:4445 \
    --id onesystem-cli \
    --name "OneSystem CLI" \
    --grant-types authorization_code,refresh_token \
    --response-types code \
    --scope openid,profile,offline \
    --redirect-uris http://localhost:8888/callback \
    --token-endpoint-auth-method none
```

### 2.2 环境准备

确保以下服务运行中：
- OneAuth: `http://localhost:8080`
- OneSystem: `http://localhost:8081`

---

## 3. 登录方式

### 3.1 OAuth2 浏览器流程 (推荐)

**命令**:
```bash
one login
```

**流程**:
1. CLI 生成 PKCE 参数 (code_verifier, code_challenge)
2. CLI 启动本地 HTTP Server (`:8888`)
3. CLI 打开浏览器访问 OneAuth OAuth2 授权页面
4. 用户在浏览器完成登录 (密码/SMS/微信)
5. OneAuth 重定向回 `http://localhost:8888/callback?code=xxx`
6. CLI 接收 code，用 code + code_verifier 换取 token
7. CLI 保存 token 到 `~/.one/config`

**示例输出**:
```
$ one login
Starting OAuth2 login flow...
Opening browser for login: http://localhost:8080/oauth2/auth?client_id=onesystem-cli&...
Waiting for authentication...
Authorization code received, exchanging for token...
✓ Login successful!
✓ OneAuth: http://localhost:8080
✓ OneSystem: http://localhost:8081
✓ Context: default
✓ Token stored in ~/.one/config
```

**优势**:
- ✅ 安全性高 (PKCE 防护)
- ✅ 支持所有 OneAuth 登录方式 (密码/SMS/微信)
- ✅ 支持 MFA (多因素认证)
- ✅ Token 不暴露在命令行

**适用场景**:
- 开发者日常使用
- 交互式操作

---

### 3.2 Native 静默登录

**命令**:
```bash
one login -u <username> -p <password>
```

**示例**:
```bash
$ one login -u admin@example.com -p Admin123!
Authenticating with OneAuth...
✓ Logged in as admin@example.com
✓ OneAuth: http://localhost:8080
✓ OneSystem: http://localhost:8081
✓ Context: default
```

**流程**:
1. CLI 直接调用 OneAuth `/api/auth/login-native`
2. OneAuth 验证用户名密码
3. OneAuth 返回 access_token + refresh_token
4. CLI 保存 token 到 `~/.one/config`

**优势**:
- ✅ 无需浏览器
- ✅ 适合自动化脚本
- ✅ 支持 CI/CD

**劣势**:
- ⚠️ 凭据暴露在命令行 (shell history)
- ⚠️ 不支持 MFA
- ⚠️ 不支持微信登录

**适用场景**:
- CI/CD Pipeline
- 自动化脚本
- 服务账户

**安全建议**:
```bash
# 方案 1: 从环境变量读取
export ONEAUTH_USERNAME=admin@example.com
export ONEAUTH_PASSWORD=Admin123!
one login -u "$ONEAUTH_USERNAME" -p "$ONEAUTH_PASSWORD"

# 方案 2: 从文件读取
one login -u "$(cat ~/.one/username)" -p "$(cat ~/.one/password)"

# 方案 3: 使用 Refresh Token 持久化
# 首次浏览器登录获取 token 后，后续使用 refresh token 自动续期
```

---

## 4. 自定义服务器地址

### 4.1 指定 OneAuth 地址

```bash
one login --oneauth-url https://oneauth.corp
```

### 4.2 指定 OneSystem 地址

```bash
one login --server https://api.onesystem.corp
```

### 4.3 同时指定两者

```bash
one login \
  --oneauth-url https://oneauth.corp \
  --server https://api.onesystem.corp
```

### 4.4 Native 登录示例

```bash
one login \
  -u admin@example.com \
  -p Admin123! \
  --oneauth-url https://oneauth.corp \
  --server https://api.onesystem.corp
```

---

## 5. 配置文件

### 5.1 配置文件位置

```
~/.one/config.json
```

**Windows**: `C:\Users\<username>\.one\config.json`
**Linux/Mac**: `/home/<username>/.one/config.json`

### 5.2 配置文件格式

```json
{
  "current_context": "default",
  "contexts": {
    "default": {
      "server": "http://localhost:8081",
      "oneauth_url": "http://localhost:8080",
      "access_token": "ory_at_abc123...",
      "refresh_token": "ory_rt_xyz789...",
      "user": "admin@example.com",
      "expires_at": 1704463200
    },
    "production": {
      "server": "https://api.onesystem.corp",
      "oneauth_url": "https://oneauth.corp",
      "access_token": "ory_at_prod...",
      "refresh_token": "ory_rt_prod...",
      "user": "admin@example.com",
      "expires_at": 1704470400
    }
  }
}
```

### 5.3 查看当前配置

```bash
cat ~/.one/config.json | jq .
```

### 5.4 切换 Context

```bash
# TODO: 实现 context 切换命令
# one config use-context production
```

---

## 6. Token 管理

### 6.1 Token 过期时间

- **Access Token**: 默认 1 小时
- **Refresh Token**: 默认 30 天

### 6.2 Token 自动刷新

CLI 会自动检测 token 过期并刷新：

```bash
# 第一次请求，token 已过期
$ one get ecs
Refreshing access token...
✓ Token refreshed successfully
NAME  IP  CPU  STATUS
...

# 后续请求使用新 token
$ one get ecs
NAME  IP  CPU  STATUS
...
```

### 6.3 手动刷新 Token

```bash
# TODO: 实现手动刷新命令
# one login refresh
```

### 6.4 登出

```bash
# TODO: 实现登出命令
# one logout
```

---

## 7. 故障排查

### 7.1 浏览器未自动打开

**问题**: CLI 无法自动打开浏览器

**解决**:
```bash
$ one login
Opening browser for login: http://localhost:8080/oauth2/auth?client_id=...
Failed to open browser automatically: ...
Please manually open this URL in your browser:
http://localhost:8080/oauth2/auth?client_id=onesystem-cli&...
```

手动复制 URL 到浏览器访问。

---

### 7.2 端口 8888 已被占用

**问题**:
```
callback server error: listen tcp :8888: bind: address already in use
```

**解决**:
1. 查找占用进程:
   ```bash
   # Windows
   netstat -ano | findstr :8888

   # Linux/Mac
   lsof -i :8888
   ```

2. 关闭占用进程或修改 CLI 使用其他端口 (需代码修改)

---

### 7.3 OneAuth 连接失败

**问题**:
```
failed to connect to OneAuth: dial tcp 127.0.0.1:8080: connect: connection refused
```

**解决**:
1. 确认 OneAuth 服务运行中:
   ```bash
   curl http://localhost:8080/health
   ```

2. 指定正确的 OneAuth 地址:
   ```bash
   one login --oneauth-url http://oneauth.corp
   ```

---

### 7.4 Client 未注册

**问题**:
```
token exchange failed (HTTP 400): {"error":"invalid_client"}
```

**解决**:
1. 确认 Hydra 中已注册 `onesystem-cli` 客户端:
   ```bash
   docker exec -it oneauth-hydra \
     hydra clients get onesystem-cli \
     --endpoint http://localhost:4445
   ```

2. 如果不存在，按照 [2.1 OneAuth 配置](#21-oneauth-配置) 注册客户端

---

### 7.5 Native 登录 401 错误

**问题**:
```
login failed (HTTP 401): {"error":"invalid_credentials"}
```

**解决**:
1. 确认用户名密码正确
2. 确认用户在 OneAuth 中存在
3. 确认 OneAuth 支持密码登录 (Kratos password strategy)

---

## 8. API 参考

### 8.1 OAuth2 浏览器流程调用链

```
1. CLI → OneAuth Hydra
   GET /oauth2/auth?client_id=onesystem-cli&redirect_uri=...&code_challenge=xxx

2. 用户浏览器 → OneAuth 登录页
   完成认证 (密码/SMS/微信)

3. OneAuth → CLI Callback
   GET http://localhost:8888/callback?code=abc123&state=xxx

4. CLI → OneAuth Hydra
   POST /oauth2/token
   Body: grant_type=authorization_code&code=abc123&code_verifier=yyy

5. OneAuth → CLI
   Response: {access_token, refresh_token, ...}
```

### 8.2 Native 登录调用链

```
1. CLI → OneAuth
   POST /api/auth/login-native
   Body: {username, password}

2. OneAuth → CLI
   Response: {access_token, refresh_token, user_info}
```

### 8.3 API 请求认证

```
CLI → OneSystem API
GET /api/v1/ecs
Authorization: Bearer ory_at_xxx...

OneSystem → OneAuth (验证)
POST /oauth/token/verify
Body: {token: "ory_at_xxx..."}

OneAuth → OneSystem
Response: {active: true, sub: "user-id", role: "admin"}
```

---

## 9. 最佳实践

### 9.1 推荐工作流

**开发环境**:
```bash
# 第一次登录使用浏览器
one login

# 后续 CLI 自动使用 stored token
one get ecs
one apply -f resource.yaml
```

**生产环境**:
```bash
# 使用服务账户 + Native 登录
one login \
  -u service-account@corp \
  -p $(vault read -field=password secret/onesystem/sa) \
  --oneauth-url https://oneauth.corp \
  --server https://api.onesystem.corp
```

**CI/CD Pipeline**:
```yaml
# .gitlab-ci.yml
deploy:
  script:
    - one login -u $SERVICE_ACCOUNT_USER -p $SERVICE_ACCOUNT_PASSWORD
    - one apply -f deploy/
```

### 9.2 安全建议

1. **生产环境使用 HTTPS**:
   ```bash
   one login \
     --oneauth-url https://oneauth.corp \
     --server https://api.onesystem.corp
   ```

2. **不要在 shell history 中暴露密码**:
   ```bash
   # ❌ 不要这样做
   one login -u user -p plaintext_password

   # ✅ 使用环境变量
   one login -u user -p "$PASSWORD"
   ```

3. **定期轮换凭据**:
   - 建议每 30-90 天轮换密码
   - 使用 Refresh Token 自动续期

4. **保护配置文件**:
   ```bash
   chmod 600 ~/.one/config.json
   ```

---

## 10. 参考文档

- [OneSystem API Reference](./OneSystem_API_Reference.md)
- [OneSystem CLI Reference](./OneSystem_CLI_Reference.md)
- [OneSystem-OneAuth Architecture](./OneSystem_OneAuth_Architecture.md)
- [OneAuth API Documentation](D:\Work\h2os.cloud\one-auth\docs\API_DOCUMENTATION.md)

---

**文档维护**: OneSystem Team
**最后更新**: 2026-01-07
