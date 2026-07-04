# OneAuth 客户端 API 文档

**版本**: v1.1.0
**最后更新**: 2026-01-12

本文档专为外围客户端应用（Web 应用、移动应用、CLI 工具等）提供 OneAuth API 接口说明。

---

## 目录

- [快速开始](#快速开始)
- [认证方式](#认证方式)
- [OIDC Discovery](#oidc-discovery)
- [OAuth2 登录](#oauth2-登录)
  - [return_to vs redirect_uri 参数说明](#return_to-vs-redirect_uri-参数说明)
  - [Web 应用登录](#web-应用登录)
  - [小程序登录](#小程序登录)
  - [CLI 工具登录](#cli-工具登录)
- [Token 管理](#token-管理)
  - [刷新 Token](#刷新-token)
  - [验证 Token](#验证-token)
  - [登出](#登出)
- [密码恢复](#密码恢复) ✨ 新增
  - [邮箱密码恢复](#邮箱密码恢复)
  - [手机号密码恢复](#手机号密码恢复)
- [用户信息管理](#用户信息管理)
  - [修改个人信息](#修改个人信息)
  - [修改密码](#修改密码)
  - [修改邮箱](#修改邮箱)
  - [修改手机号](#修改手机号)
- [UI 定制](#ui-定制)
  - [登录页面](#登录页面)
  - [注册页面](#注册页面)
  - [自动参数传递](#自动参数传递)
  - [UI 定制最佳实践](#ui-定制最佳实践)
- [错误处理](#错误处理)
- [最佳实践](#最佳实践)

---

## 快速开始

### 基础信息

- **API 服务器**: `http://localhost:8080` (开发环境)
- **数据格式**: JSON
- **字符编码**: UTF-8
- **认证方式**: Bearer Token (OAuth2)

### 典型流程

```
1. 用户登录 → 获取 access_token 和 refresh_token
2. 使用 access_token 访问受保护资源
3. access_token 过期后，使用 refresh_token 刷新
4. 用户登出 → 撤销 tokens
```

---

## 认证方式

所有客户端应用推荐使用 **OAuth2 Access Token** 进行身份认证：

```http
Authorization: Bearer ory_at_eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...
```

**特性**:
- ✅ 标准 OAuth2/OIDC 协议
- ✅ 支持 Token 刷新 (Refresh Token)
- ✅ 跨域友好，无 Cookie 限制
- ✅ 细粒度权限控制 (Scopes)
- ✅ 可撤销，安全性高

---

## OIDC Discovery

OneAuth 完全支持 OpenID Connect Discovery 标准，客户端可以通过 Discovery 端点自动获取所有必要的配置信息。

### Discovery 端点

**接口**: `GET /.well-known/openid-configuration`

**请求示例**:
```bash
curl http://localhost:8080/.well-known/openid-configuration
```

**响应** (200 OK):
```json
{
  "issuer": "http://localhost:4444/",
  "authorization_endpoint": "http://localhost:4444/oauth2/auth",
  "token_endpoint": "http://localhost:4444/oauth2/token",
  "userinfo_endpoint": "http://localhost:4444/userinfo",
  "jwks_uri": "http://localhost:4444/.well-known/jwks.json",
  "revocation_endpoint": "http://localhost:4444/oauth2/revoke",
  "introspection_endpoint": "http://localhost:4444/admin/oauth2/introspect",
  "end_session_endpoint": "http://localhost:4444/oauth2/sessions/logout",
  "response_types_supported": [
    "code",
    "token",
    "id_token",
    "code token",
    "code id_token",
    "token id_token",
    "code token id_token"
  ],
  "subject_types_supported": ["public", "pairwise"],
  "id_token_signing_alg_values_supported": ["RS256"],
  "scopes_supported": ["openid", "profile", "email", "offline"],
  "token_endpoint_auth_methods_supported": [
    "client_secret_basic",
    "client_secret_post",
    "private_key_jwt",
    "none"
  ],
  "claims_supported": [
    "sub",
    "email",
    "email_verified",
    "name",
    "phone_number",
    "phone_number_verified"
  ],
  "code_challenge_methods_supported": ["S256", "plain"],
  "grant_types_supported": [
    "authorization_code",
    "refresh_token",
    "client_credentials",
    "implicit"
  ]
}
```

### 使用 Discovery 配置客户端

**JavaScript 示例**:
```javascript
// 1. 获取 OIDC 配置
async function getOIDCConfig() {
  const response = await fetch('http://localhost:8080/.well-known/openid-configuration');
  return response.json();
}

// 2. 使用配置初始化客户端
async function initOAuthClient() {
  const config = await getOIDCConfig();
  
  return {
    authorizationEndpoint: config.authorization_endpoint,
    tokenEndpoint: config.token_endpoint,
    userInfoEndpoint: config.userinfo_endpoint,
    revocationEndpoint: config.revocation_endpoint,
    jwksUri: config.jwks_uri,
    supportedScopes: config.scopes_supported,
    supportedGrantTypes: config.grant_types_supported
  };
}
```

**使用标准 OIDC 库**:

```javascript
// 使用 oidc-client-ts
import { UserManager } from 'oidc-client-ts';

const settings = {
  authority: 'http://localhost:8080',
  client_id: 'your-client-id',
  redirect_uri: 'http://localhost:3000/callback',
  response_type: 'code',
  scope: 'openid profile offline',
  // 库会自动从 /.well-known/openid-configuration 获取配置
};

const userManager = new UserManager(settings);
```

### JWKS 端点

**接口**: `GET /.well-known/jwks.json`

用于获取公钥，验证 ID Token 和 Access Token 的签名。

**响应示例**:
```json
{
  "keys": [
    {
      "use": "sig",
      "kty": "RSA",
      "kid": "public:hydra.openid.id-token",
      "alg": "RS256",
      "n": "xGOr-H7A...",
      "e": "AQAB"
    }
  ]
}
```

---

## OAuth2 登录

### `return_to` vs `redirect_uri` 参数说明

在使用 OneAuth 时，您可能会遇到两个看似相似的参数，但它们有不同的用途：

#### `redirect_uri` (OAuth2 标准参数)

- **用途**: OAuth2 授权流程中的回调地址
- **使用场景**: OAuth2 Authorization Code Flow
- **由谁使用**: Hydra OAuth2 服务器
- **示例**: `http://localhost:3000/callback`
- **流程**:
  ```
  Client → Hydra → OneAuth Login → Hydra → redirect_uri (with code)
  ```

#### `return_to` (OneAuth 自定义参数)

- **用途**: 登录/注册成功后的最终跳转地址
- **使用场景**: 
  - 非 OAuth2 流程：直接登录后跳转
  - OAuth2 流程：在 `redirect_uri` 处理完 token 交换后的最终跳转
- **由谁使用**: OneAuth 前端和客户端应用
- **示例**: `http://localhost:3000/dashboard`
- **流程**:
  ```
  用户登录 → OneAuth → return_to (直接跳转)
  ```

#### 使用场景对比

**场景 1: 纯 OneAuth 登录（无 OAuth2）**
```bash
# 只需要 return_to
http://localhost:8081/login?return_to=http://localhost:3000/dashboard
```
登录成功后直接跳转到 `/dashboard`

**场景 2: OAuth2 流程**
```bash
# 使用 redirect_uri (OAuth2 回调)
http://localhost:8081/api/oauth2/auth?
  client_id=my-app&
  redirect_uri=http://localhost:3000/callback&
  response_type=code&
  state=xyz
```
在 `/callback` 处理完 token 后，根据业务需求跳转

**场景 3: OAuth2 + return_to 组合**
```bash
# 同时使用两者
http://localhost:8081/login?
  login_challenge=abc123&
  return_to=http://localhost:3000/dashboard
```

**总结**:
- ✅ **不重复**：它们服务于不同的目的
- `redirect_uri`: OAuth2 协议标准，用于接收 authorization code
- `return_to`: OneAuth 扩展功能，用于用户体验优化

---

### Web 应用登录

#### 步骤 1: 发起 OAuth2 授权

**前端跳转到 OneAuth 登录页**:

```javascript
const params = new URLSearchParams({
  client_id: 'your-client-id',
  redirect_uri: 'http://localhost:3000/callback',
  response_type: 'code',
  scope: 'openid profile offline',
  state: 'random-state-string',
  code_challenge: 'your-pkce-challenge',
  code_challenge_method: 'S256'
});

window.location.href = `http://localhost:8080/oauth2/auth?${params}`;
```

#### 步骤 2: 处理回调并交换 Token

**接口**: `POST /api/oauth/web/exchange`

**请求体**:
```json
{
  "code": "authorization_code_from_callback",
  "code_verifier": "your-pkce-verifier",
  "redirect_uri": "http://localhost:3000/callback"
}
```

**响应** (200 OK):
```json
{
  "access_token": "ory_at_abc123...",
  "refresh_token": "ory_rt_xyz789...",
  "id_token": "eyJhbGciOiJSUzI1NiIs...",
  "token_type": "bearer",
  "expires_in": 3599,
  "scope": "openid profile offline"
}
```

---

### 小程序登录

**接口**: `POST /oauth/native/wechat`

**请求体**:
```json
{
  "client_id": "your-client-id",
  "js_code": "微信小程序 wx.login() 返回的 code",
  "phone_code": "微信手机号授权 code",
  "code_verifier": "your-pkce-verifier",
  "scope": "openid profile offline"
}
```

**响应** (200 OK):
```json
{
  "access_token": "ory_at_abc123...",
  "refresh_token": "ory_rt_xyz789...",
  "id_token": "eyJhbGciOiJSUzI1NiIs...",
  "token_type": "bearer",
  "expires_in": 3599,
  "scope": "openid profile offline",
  "wechat_unionid": "unionid_abc123",
  "wechat_openid": "openid_xyz789",
  "phone_number": "+8613800138000"
}
```

---

### CLI 工具登录

**接口**: `POST /oauth/native/cli`

**请求体**:
```json
{
  "client_id": "cli-tool",
  "username": "user@example.com",
  "password": "mypassword",
  "code_verifier": "your-pkce-verifier",
  "scope": "openid profile offline"
}
```

**响应** (200 OK):
```json
{
  "access_token": "ory_at_abc123...",
  "refresh_token": "ory_rt_xyz789...",
  "id_token": "eyJhbGciOiJSUzI1NiIs...",
  "token_type": "bearer",
  "expires_in": 3599,
  "scope": "openid profile offline",
  "subject": "550e8400-e29b-41d4-a716-446655440000",
  "username": "user@example.com"
}
```

**安全注意**:
- ⚠️ 仅在安全环境下使用密码认证
- ⚠️ 必须使用 PKCE 保护
- ⚠️ 建议使用 HTTPS

---

## Token 管理

### 刷新 Token

**接口**: `POST /api/oauth/refresh`

**请求体**:
```json
{
  "refresh_token": "ory_rt_xyz789...",
  "client_id": "your-client-id"
}
```

**响应** (200 OK):
```json
{
  "access_token": "ory_at_new123...",
  "refresh_token": "ory_rt_new789...",
  "token_type": "bearer",
  "expires_in": 3599,
  "scope": "openid profile offline"
}
```

**错误响应** (401 Unauthorized):
```json
{
  "error": {
    "code": 2002,
    "message": "Invalid or expired refresh token",
    "details": "invalid_token"
  }
}
```

---

### 验证 Token

**接口**: `POST /oauth/token/verify`

**请求体**:
```json
{
  "token": "ory_at_abc123..."
}
```

**响应** (200 OK):
```json
{
  "active": true,
  "scope": "openid profile offline",
  "client_id": "your-client-id",
  "sub": "550e8400-e29b-41d4-a716-446655440000",
  "exp": 1732012345,
  "iat": 1732008745
}
```

---

### 登出

**接口**: `POST /api/oauth/logout`

**功能**: 统一登出服务 - 撤销 OAuth2 Tokens + 清除 Kratos Session

OneAuth 支持同域和跨域两种登出场景，客户端可以选择最适合的方式传递session信息。

**请求头**:
```http
Content-Type: application/json
Cookie: ory_kratos_session=xxx  (可选，用于同域场景)
```

**请求体**:
```json
{
  "access_token": "ory_at_abc123...",
  "refresh_token": "ory_rt_xyz789...",
  "session_token": "kratos_session_token",
  "client_id": "your-client-id"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| access_token | string | 否 | OAuth2 Access Token |
| refresh_token | string | 否 | OAuth2 Refresh Token |
| session_token | string | 否 | Kratos Session Token (用于跨域场景) |
| client_id | string | 否 | OAuth2 客户端ID (通常不需要) |

**Session Token 传递方式**:
- **跨域场景**: 在请求体中传递 `session_token` (推荐)
- **同域场景**: 通过 Cookie 传递 `ory_kratos_session` (自动)
- **优先级**: `session_token` (请求体) > `ory_kratos_session` (Cookie)

**响应** (200 OK):
```json
{
  "success": true,
  "message": "Logout successful"
}
```

**部分成功响应** (200 OK with warnings):
```json
{
  "success": true,
  "message": "Logout completed with warnings",
  "warnings": [
    "access_token revocation failed",
    "session revocation failed"
  ]
}
```

**使用示例**:

*同域场景* (Cookie方式):
```javascript
// 浏览器会自动携带 Cookie
await fetch('http://localhost:8080/api/oauth/logout', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  credentials: 'include', // 携带 Cookie
  body: JSON.stringify({
    access_token: localStorage.getItem('access_token'),
    refresh_token: localStorage.getItem('refresh_token')
  })
});

// 清除本地存储
localStorage.removeItem('access_token');
localStorage.removeItem('refresh_token');
```

*跨域场景* (session_token方式):
```javascript
// 外部client需要在请求体中传递 session_token
await fetch('https://auth.example.com/api/oauth/logout', {
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  // 注意: 不需要 credentials: 'include'
  body: JSON.stringify({
    access_token: localStorage.getItem('access_token'),
    refresh_token: localStorage.getItem('refresh_token'),
    session_token: localStorage.getItem('kratos_session') // 从登录时保存
  })
});

// 清除本地存储
localStorage.removeItem('access_token');
localStorage.removeItem('refresh_token');
localStorage.removeItem('kratos_session');
```

**重要提示**:

1. **登录时保存 session_token**: 
   - 在OAuth2登录回调时,需要保存 `session_token` 到本地存储
   - 示例: `localStorage.setItem('kratos_session', response.session_token)`

2. **安全考虑**:
   - Session token 应该像 access token 一样被保护
   - 建议存储在 localStorage 或 sessionStorage
   - 不应该暴露在 URL 中或日志中
   - 生产环境必须使用 HTTPS

3. **容错处理**:
   - 即使部分操作失败,登出仍会继续执行其他操作
   - 建议客户端无论响应如何都清除本地存储

---

## 密码恢复

OneAuth 提供邮箱和手机号两种密码恢复方式。

### 邮箱密码恢复

**方式**: 使用 Kratos 原生 Recovery Flow

邮箱密码恢复通过 Kratos 原生 API 实现。

**完整流程**:

```bash
# Step 1: 初始化 Recovery Flow
curl http://localhost:4433/self-service/recovery/browser

# Step 2: 提交邮箱地址
curl -X POST http://localhost:4433/self-service/recovery?flow=<flow_id> \
  -H "Content-Type: application/json" \
  -d '{
    "method": "code",
    "email": "user@example.com"
  }'

# Step 3: 用户收到验证码邮件

# Step 4: 提交验证码
curl -X POST http://localhost:4433/self-service/recovery?flow=<flow_id> \
  -H "Content-Type: application/json" \
  -d '{
    "method": "code",
    "code": "123456"
  }'

# Step 5: 验证成功后，重定向到 Settings 页面设置新密码
```

**前端集成示例**:
```javascript
// 初始化恢复流程
async function initRecovery() {
  const response = await fetch('http://localhost:4433/self-service/recovery/browser', {
    credentials: 'include'
  });
  const flow = await response.json();
  return flow.id;
}

// 发送恢复邮件
async function sendRecoveryEmail(flowId, email) {
  const response = await fetch(`http://localhost:4433/self-service/recovery?flow=${flowId}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'include',
    body: JSON.stringify({
      method: 'code',
      email: email
    })
  });
  return response.json();
}

// 验证恢复码
async function verifyRecoveryCode(flowId, code) {
  const response = await fetch(`http://localhost:4433/self-service/recovery?flow=${flowId}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    credentials: 'include',
    body: JSON.stringify({
      method: 'code',
      code: code
    })
  });
  return response.json();
}
```

---

### 手机号密码恢复

**方式**: 使用 OneAuth 安全 API

由于 Kratos Recovery Code API 仅支持邮箱格式，手机号密码恢复通过 OneAuth 后端安全 API 实现。

#### 步骤 1: 发送验证码

**接口**: `POST /api/recovery/phone/send`

**请求体**:
```json
{
  "phone": "+8613800138000"
}
```

**响应** (200 OK):
```json
{
  "success": true,
  "message": "验证码已发送",
  "expires_in": 300
}
```

**错误响应**:

*404 Not Found* - 手机号未注册:
```json
{
  "error": {
    "code": "phone_not_found",
    "message": "该手机号未注册"
  }
}
```

*429 Too Many Requests* - 速率限制:
```json
{
  "error": {
    "code": "rate_limit_exceeded",
    "message": "请求过于频繁，请稍后再试"
  }
}
```

---

#### 步骤 2: 验证并重置密码

**接口**: `POST /api/recovery/phone/verify`

**请求体**:
```json
{
  "phone": "+8613800138000",
  "code": "123456",
  "new_password": "NewPassword123!"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| phone | string | 是 | 手机号 (E.164格式) |
| code | string | 是 | 6位验证码 |
| new_password | string | 是 | 新密码 (至少8位) |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "密码重置成功"
}
```

**错误响应**:

*401 Unauthorized* - 验证码错误:
```json
{
  "error": {
    "code": "invalid_code",
    "message": "验证码错误或已过期"
  }
}
```

*400 Bad Request* - 密码强度不足:
```json
{
  "error": {
    "code": "password_weak",
    "message": "密码至少需要8位字符"
  }
}
```

---

**完整流程示例**:

```javascript
// 手机号密码恢复
async function phonePasswordRecovery(phone, newPassword) {
  try {
    // Step 1: 发送验证码
    const sendResponse = await fetch('http://localhost:8080/api/recovery/phone/send', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ phone })
    });

    if (!sendResponse.ok) {
      const error = await sendResponse.json();
      throw new Error(error.error.message);
    }

    const sendData = await sendResponse.json();
    console.log('验证码已发送，有效期:', sendData.expires_in, '秒');

    // Step 2: 等待用户输入验证码
    const code = prompt('请输入收到的验证码:');

    // Step 3: 验证并重置密码
    const verifyResponse = await fetch('http://localhost:8080/api/recovery/phone/verify', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        phone,
        code,
        new_password: newPassword
      })
    });

    if (!verifyResponse.ok) {
      const error = await verifyResponse.json();
      throw new Error(error.error.message);
    }

    const verifyData = await verifyResponse.json();
    console.log('密码重置成功:', verifyData.message);

    return true;
  } catch (error) {
    console.error('密码恢复失败:', error.message);
    throw error;
  }
}

// 使用
phonePasswordRecovery('+8613800138000', 'NewPassword123!')
  .then(() => console.log('可以使用新密码登录了'))
  .catch(err => console.error(err));
```

**安全特性**:
- ✅ 验证码仅能使用一次
- ✅ 验证码 5 分钟后自动过期
- ✅ 密码通过 Kratos Admin API 安全更新
- ✅ 不暴露内部 SMS API
- ✅ 完整的速率限制保护

**速率限制**:
- 同一手机号间隔至少 60 秒
- 每小时最多 10 次请求
- 验证码有效期 5 分钟

---

## 用户信息管理

### 修改个人信息

**接口**: `POST /api/settings/profile`

**认证**: 需要 Bearer Token

**请求头**:
```http
Authorization: Bearer ory_at_abc123...
Content-Type: application/json
```

**请求体**:
```json
{
  "flow_id": "settings-flow-id",
  "username": "john.doe",
  "display_name": "John Doe",
  "name": {
    "first": "John",
    "last": "Doe"
  }
}
```

**响应** (200 OK):
```json
{
  "success": true,
  "message": "个人信息修改成功"
}
```

---

### 修改密码

**接口**: `POST /api/settings/password`

**认证**: 需要 Bearer Token

**请求体**:
```json
{
  "flow_id": "settings-flow-id",
  "password": "NewPassword123!"
}
```

**响应** (200 OK):
```json
{
  "success": true,
  "message": "密码修改成功"
}
```

---

### 修改邮箱

**步骤 1**: 更新邮箱

**接口**: `POST /api/settings/email`

**请求体**:
```json
{
  "flow_id": "settings-flow-id",
  "email": "newemail@example.com"
}
```

**步骤 2**: 发送验证码

**接口**: `POST /api/settings/email/verify/send`

**请求体**:
```json
{
  "email": "newemail@example.com"
}
```

**步骤 3**: 验证邮箱

**接口**: `POST /api/settings/email/verify`

**请求体**:
```json
{
  "flow_id": "verification-flow-id",
  "code": "123456"
}
```

---

### 修改手机号

**步骤 1**: 更新手机号

**接口**: `POST /api/settings/phone`

**请求体**:
```json
{
  "flow_id": "settings-flow-id",
  "phone": "+8613800138000"
}
```

**步骤 2**: 发送验证码

**接口**: `POST /api/settings/phone/verify/send`

**请求体**:
```json
{
  "phone": "+8613800138000"
}
```

**步骤 3**: 验证手机号

**接口**: `POST /api/settings/phone/verify`

**请求体**:
```json
{
  "flow_id": "verification-flow-id",
  "code": "123456"
}
```

---

## UI 定制

OneAuth 提供可定制的登录和注册页面，支持通过 URL 参数控制 UI 显示内容。

### 登录页面

**URL**: `GET /login`

显示登录页面，支持多种登录方式和 UI 定制。

**URL 参数**:

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `login_challenge` | string | 否 | - | Hydra OAuth2 登录挑战码（OAuth2 流程必需） |
| `return_to` | string | 否 | `/` | 登录成功后跳转地址 |
| `mode` | string | 否 | `normal` | 显示模式：`normal` / `popup` |
| `login_methods` | string | 否 | `password,phone,email` | 启用的登录方式（逗号分隔） |
| `enable_social` | boolean | 否 | `true` | 是否显示社交登录 |
| `default_method` | string | 否 | `password` | 默认选中的登录方式 |

**`login_methods` 可选值**:
- `password` - 密码登录（用户名/邮箱/手机号 + 密码）
- `phone` - 手机验证码登录
- `email` - 邮箱验证码登录

**示例**:

```bash
# 示例 1: 只显示手机验证码登录
http://localhost:8081/login?login_methods=phone&enable_social=false

# 示例 2: 显示密码和邮箱验证码登录，默认选中邮箱
http://localhost:8081/login?login_methods=password,email&default_method=email&enable_social=false

# 示例 3: OAuth2 流程 + 自定义登录方式
http://localhost:8081/login?login_challenge=abc123&login_methods=phone&return_to=http://localhost:3000/callback
```

---

### 注册页面

**URL**: `GET /register`

显示注册页面，支持字段显示控制和验证方式定制。

**URL 参数**:

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `flow` | string | 否 | - | Kratos 注册流程 ID（自动初始化） |
| `return_to` | string | 否 | `/` | 注册成功后跳转地址 |
| `mode` | string | 否 | `normal` | 显示模式：`normal` / `popup` |
| `email` | string | 否 | - | 预填充邮箱地址 |
| `phone` | string | 否 | - | 预填充手机号 |
| `require_username` | boolean | 否 | `true` | 是否显示用户名字段 |
| `verify_method` | string | 否 | `both` | 验证方式：`email` / `phone` / `both` |
| `confirm_password` | boolean | 否 | `true` | 是否需要确认密码 |
| `require_name` | boolean | 否 | `true` | 是否显示姓名字段（姓、名） |

**`verify_method` 可选值**:
- `email` - 仅邮箱验证
- `phone` - 仅手机验证
- `both` - 邮箱和手机都支持（用户可选择）

**示例**:

```bash
# 示例 1: 简化注册（只需邮箱+密码，不需要确认密码）
http://localhost:8081/register?verify_method=email&confirm_password=false&require_username=false&require_name=false

# 示例 2: 完整注册（用户名+邮箱/手机+确认密码+姓名）
http://localhost:8081/register?require_username=true&verify_method=both&confirm_password=true&require_name=true

# 示例 3: 仅手机号注册（无用户名，无确认密码）
http://localhost:8081/register?verify_method=phone&confirm_password=false&require_username=false

# 示例 4: 从登录页跳转过来（预填充邮箱，保留 UI 参数）
http://localhost:8081/register?email=user@example.com&verify_method=email&confirm_password=false&return_to=http://localhost:3000/dashboard
```

---

### 自动参数传递

当用户从登录页跳转到注册页时（例如输入未注册的账号），系统会自动保留以下 UI 定制参数：

- `verify_method` - 验证方式
- `confirm_password` - 是否需要确认密码
- `require_username` - 是否显示用户名字段
- `require_name` - 是否显示姓名字段
- `return_to` - 注册成功后跳转地址
- `mode` - 显示模式

**示例流程**:

```
1. 用户访问登录页：
   http://localhost:8081/login?verify_method=email&confirm_password=false

2. 用户输入未注册的邮箱：user@example.com

3. 系统自动跳转到注册页（保留 UI 参数）：
   http://localhost:8081/register?email=user@example.com&verify_method=email&confirm_password=false
```

---

### UI 定制最佳实践

#### 1. 简化流程（推荐用于 C 端产品）

```bash
# 登录页：仅手机验证码
/login?login_methods=phone&enable_social=false

# 注册页：仅手机号+密码，无确认密码
/register?verify_method=phone&confirm_password=false&require_username=false&require_name=false
```

#### 2. 完整流程（推荐用于 B 端产品）

```bash
# 登录页：所有登录方式
/login?login_methods=password,phone,email&enable_social=true&default_method=password

# 注册页：完整字段
/register?require_username=true&verify_method=both&confirm_password=true&require_name=true
```

#### 3. OAuth2 集成

```bash
# 登录页：OAuth2 流程 + 自定义 UI
/login?login_challenge=abc123&login_methods=phone&enable_social=false&return_to=http://localhost:3000/callback

# 注册页会自动继承 return_to 参数
/register?phone=+8613800138000&verify_method=phone&confirm_password=false&return_to=http://localhost:3000/callback
```

---

## 错误处理

### 通用错误码

| HTTP 状态码 | 错误码 | 说明 |
|------------|--------|------|
| 400 | 4001-4999 | 客户端请求错误 |
| 401 | 2001-2999 | 认证失败 |
| 403 | 3001-3999 | 权限不足 |
| 500 | 5001-5999 | 服务器错误 |

### 错误响应格式

```json
{
  "error": {
    "code": 2002,
    "message": "Invalid or expired refresh token",
    "details": "invalid_token"
  }
}
```

---

## 最佳实践

### 1. Token 管理

```javascript
// 存储 tokens (建议使用 secure storage)
localStorage.setItem('access_token', response.access_token);
localStorage.setItem('refresh_token', response.refresh_token);

// 自动刷新 token
async function refreshTokenIfNeeded() {
  const expiresAt = localStorage.getItem('token_expires_at');
  if (Date.now() >= expiresAt - 60000) { // 提前 1 分钟刷新
    const refreshToken = localStorage.getItem('refresh_token');
    const response = await fetch('/api/oauth/refresh', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refreshToken })
    });
    const data = await response.json();
    localStorage.setItem('access_token', data.access_token);
    localStorage.setItem('refresh_token', data.refresh_token);
  }
}
```

### 2. PKCE 实现

```javascript
// 生成 code_verifier
function generateCodeVerifier() {
  const array = new Uint8Array(32);
  crypto.getRandomValues(array);
  return base64URLEncode(array);
}

// 生成 code_challenge
async function generateCodeChallenge(verifier) {
  const encoder = new TextEncoder();
  const data = encoder.encode(verifier);
  const hash = await crypto.subtle.digest('SHA-256', data);
  return base64URLEncode(new Uint8Array(hash));
}
```

### 3. 错误处理

```javascript
async function apiCall(url, options) {
  try {
    const response = await fetch(url, options);
    
    if (response.status === 401) {
      // Token 过期，尝试刷新
      await refreshTokenIfNeeded();
      // 重试请求
      return fetch(url, options);
    }
    
    if (!response.ok) {
      const error = await response.json();
      throw new Error(error.error.message);
    }
    
    return response.json();
  } catch (error) {
    console.error('API call failed:', error);
    throw error;
  }
}
```

### 4. 安全建议

- ✅ 始终使用 HTTPS
- ✅ 使用 PKCE 保护授权码流程
- ✅ 安全存储 tokens (避免 localStorage，使用 httpOnly cookies 或 secure storage)
- ✅ 定期轮换 refresh_token
- ✅ 实现自动 token 刷新机制
- ✅ 登出时撤销所有 tokens
- ❌ 不要在 URL 中传递 tokens
- ❌ 不要在日志中记录 tokens

---

## 相关文档

- [完整 API 文档](./API_DOCUMENTATION.md)
- [客户端集成指南](./CLIENT_INTEGRATION_GUIDE.md)
- [Web 页面 UI 定制](./CUSTOMIZABLE_LOGIN_REGISTER_DESIGN.md)

---

**维护团队**: OneAuth Team @ H2OS Labs  
**技术支持**: [GitHub Issues](https://github.com/h2os/one-auth/issues)
