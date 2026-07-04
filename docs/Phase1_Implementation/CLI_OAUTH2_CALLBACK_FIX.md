# CLI OAuth2 Callback 问题修复

**日期**: 2026-01-08
**问题**: OneSystem CLI 登录后未收到 callback

---

## 🔍 问题分析

### 症状

```bash
$ ./one login
Starting OAuth2 login flow...
Opening browser for login: http://localhost:8081/oauth2/auth?client_id=onesystem-cli&...
Waiting for authentication...
```

用户登录成功后，CLI 一直等待，未收到 callback。

### 日志分析

前端日志显示：
```javascript
📝 [checkExistingSession] 非 OAuth2 流程，初始化登录表单
```

说明登录页**没有收到 `login_challenge` 参数**。

### 根本原因

**CLI 打开的 URL 错误**：

```
❌ 错误: http://localhost:8081/oauth2/auth?client_id=...
                    ^^^^^ 这是前端地址

✅ 正确: http://localhost:4444/oauth2/auth?client_id=...
                    ^^^^^ 这是 Hydra 地址
```

### 正确的 OAuth2 流程

```
┌─────────┐                ┌─────────┐                ┌──────────────┐
│   CLI   │                │  Hydra  │                │  OneAuth UI  │
└────┬────┘                └────┬────┘                └──────┬───────┘
     │                          │                            │
     │ 1. 打开浏览器             │                            │
     │ http://localhost:4444/   │                            │
     │ oauth2/auth              │                            │
     ├─────────────────────────>│                            │
     │                          │                            │
     │                          │ 2. 重定向到登录页          │
     │                          │ http://localhost:8081/     │
     │                          │ login?login_challenge=xxx  │
     │                          ├───────────────────────────>│
     │                          │                            │
     │                          │                            │ 3. 用户登录
     │                          │ 4. Accept login            │
     │                          │<───────────────────────────┤
     │                          │                            │
     │                          │ 5. 重定向回 Consent        │
     │                          │ (或直接到 callback)        │
     │                          ├───────────────────────────>│
     │                          │                            │
     │ 6. Callback with code    │                            │
     │<─────────────────────────┤                            │
     │ http://localhost:8888/   │                            │
     │ callback?code=xxx        │                            │
     │                          │                            │
```

### 错误的流程（当前）

```
┌─────────┐                ┌──────────────┐
│   CLI   │                │  OneAuth UI  │
└────┬────┘                └──────┬───────┘
     │                            │
     │ 1. 打开浏览器 (错误URL)     │
     │ http://localhost:8081/     │
     │ oauth2/auth                │
     ├───────────────────────────>│
     │                            │
     │                            │ 2. 前端不认识此路由
     │                            │    重定向到 /login
     │                            │    ❌ 丢失所有参数!
     │                            │
     │                            │ 3. 用户登录
     │                            │    但没有 login_challenge
     │                            │    无法完成 OAuth2 流程
     │                            │
     │ ❌ 永远收不到 callback      │
     │                            │
```

---

## ✅ 解决方案

### 方案 1: 使用 OneAuth 代理 (推荐)

OneAuth 已经实现了对 Hydra 的完整代理，CLI 应该使用 OneAuth 的代理端点：

```go
// CLI 代码应该使用 OneAuth 的代理端点
func StartOAuth2Login() error {
    // ✅ 正确 - 使用 OneAuth 代理
    authURL := "http://localhost:8081/api/oauth2/auth?" + params.Encode()
    
    // 打开浏览器
    browser.OpenURL(authURL)
    
    // ... 监听 callback
}
```

**OneAuth 代理路由**:
- `/api/oauth2/*` → 代理到 Hydra Public API
- `/.well-known/openid-configuration` → 代理到 Hydra (自动重写 URL)

**优点**:
- ✅ 统一入口，所有请求通过 OneAuth
- ✅ 自动 URL 重写，客户端无需知道 Hydra 地址
- ✅ 支持日志记录和监控
- ✅ 支持未来的增强功能（如速率限制、审计等）

### 方案 2: 直接使用 Hydra (备选)

如果需要直接访问 Hydra：

```go
// 直接使用 Hydra 端点
authURL := "http://localhost:4444/oauth2/auth?" + params.Encode()
```

**缺点**:
- ❌ 客户端需要知道 Hydra 的地址
- ❌ 绕过了 OneAuth 的统一入口
- ❌ 无法利用 OneAuth 的增强功能

### 配置文件示例

**推荐配置** (使用 OIDC Discovery):

```yaml
# ~/.oneauth-cli/config.yaml
oauth2:
  # 使用 OneAuth 作为 OIDC Issuer
  issuer: http://localhost:8081
  
  # 客户端配置
  client_id: onesystem-cli
  redirect_uri: http://localhost:8888/callback
  
  # PKCE
  use_pkce: true
```

CLI 会自动从 `http://localhost:8081/.well-known/openid-configuration` 获取所有端点配置。

**手动配置** (不使用 Discovery):

```yaml
# ~/.oneauth-cli/config.yaml
oauth2:
  # 使用 OneAuth 代理端点
  authorization_endpoint: http://localhost:8081/api/oauth2/auth
  token_endpoint: http://localhost:8081/api/oauth2/token
  revocation_endpoint: http://localhost:8081/api/oauth2/revoke
  
  # 客户端配置
  client_id: onesystem-cli
  redirect_uri: http://localhost:8888/callback
  
  # PKCE
  use_pkce: true
```

### 方案 2: 前端转发 (临时方案，已实现)

在前端添加 `/oauth2/*` 路由，自动转发到 Hydra：

**已创建文件**:
- `web/src/pages/OAuth2Redirect.tsx` - 重定向组件
- `web/src/router.tsx` - 添加了 `/oauth2/*` 路由

**工作原理**:
```javascript
// 当 CLI 错误地打开 http://localhost:8081/oauth2/auth 时
// 前端自动转发到 http://localhost:4444/oauth2/auth
window.location.href = `http://localhost:4444${location.pathname}${location.search}`;
```

**优点**:
- 无需修改 CLI 即可使用
- 向后兼容

**缺点**:
- 多一次重定向
- 临时解决方案

---

## 🧪 验证方法

### 1. 测试 Hydra OAuth2 端点

```bash
# 应该重定向到登录页，并带有 login_challenge 参数
curl -I "http://localhost:4444/oauth2/auth?client_id=onesystem-cli&code_challenge=test&code_challenge_method=S256&redirect_uri=http://localhost:8888/callback&response_type=code&scope=openid+profile+offline&state=test12345678"
```

**预期结果**:
```
HTTP/1.1 302 Found
Location: http://localhost:8081/login?login_challenge=xxx...
```

### 2. 测试前端转发（方案2）

打开浏览器访问：
```
http://localhost:8081/oauth2/auth?client_id=onesystem-cli&response_type=code&redirect_uri=http://localhost:8888/callback&scope=openid+profile+offline&state=test12345678&code_challenge=test&code_challenge_method=S256
```

**预期结果**: 自动重定向到 Hydra，然后再重定向到登录页

### 3. 完整 CLI 测试

```bash
# 如果实现了方案1，CLI 应该能正常工作
./one login

# 如果实现了方案2，即使 CLI 有问题，也能通过前端转发正常工作
```

---

## 📊 Hydra 配置验证

确认 Hydra 配置正确：

```yaml
# deploy/dev/config/hydra.yml
urls:
  self:
    issuer: http://localhost:4444
  consent: http://localhost:8081/consent
  login: http://localhost:8081/login      # ✅ 登录页地址
  logout: http://localhost:8081/logout
  error: http://localhost:8081/error
```

---

## 🔧 CLI 配置示例

如果 CLI 使用配置文件，应该类似：

```yaml
# OneSystem CLI 配置
server:
  # OAuth2/OIDC 配置
  issuer: http://localhost:4444

  # 或者明确指定端点
  authorization_endpoint: http://localhost:4444/oauth2/auth
  token_endpoint: http://localhost:4444/oauth2/token

  # 客户端配置
  client_id: onesystem-cli
  redirect_uri: http://localhost:8888/callback

  # PKCE
  use_pkce: true
```

---

## 📝 相关链接

- Hydra OAuth2 文档: https://www.ory.sh/docs/hydra/concepts/oauth2
- Hydra Login Flow: https://www.ory.sh/docs/hydra/concepts/login
- PKCE Flow: https://oauth.net/2/pkce/

---

## 🎯 总结

**问题**: CLI 打开错误的 OAuth2 端点（前端地址而非 Hydra 地址）

**影响**: 登录成功后无法完成 OAuth2 流程，CLI 收不到 authorization code

**解决**:
1. ✅ **推荐**: 修改 CLI，打开 `http://localhost:4444/oauth2/auth`
2. ✅ **临时**: 已在前端添加自动转发（无需修改 CLI）

**后续**: 建议修改 CLI 代码或配置，直接使用正确的 Hydra 端点

---

**维护者**: OneAuth Team
**最后更新**: 2026-01-08
