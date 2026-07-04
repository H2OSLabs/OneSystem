# OneAuth API 接口文档

**版本**: v3.8.0
**最后更新**: 2026-01-12

## 目录

- [概述](#概述)
- [认证方式](#认证方式)
- [API 端点](#api-端点)
  - [健康检查](#健康检查)
  - [OIDC Discovery](#oidc-discovery) ✨ 新增
  - [SMS 短信服务](#sms-短信服务)
  - [Kratos 扩展](#kratos-扩展)
  - [用户设置管理](#用户设置管理)
  - [密码恢复](#密码恢复) ✨ 新增
  - [WeChat OAuth 集成](#wechat-oauth-集成)
  - [Native OAuth (小程序)](#native-oauth-小程序)
  - [Web OAuth (Web端)](#web-oauth-web端)
  - [统一 OAuth2 Token 管理](#统一-oauth2-token-管理)
  - [Token 验证](#token-验证)
  - [Hydra OIDC Broker](#hydra-oidc-broker)
  - [前端集成功能](#前端集成功能)
  - [UI 配置 API](#ui-配置-api) ✨ 新增
- [错误码](#错误码)
- [使用示例](#使用示例)

---

## 概述

OneAuth 是基于 Ory Kratos 和 Ory Hydra 的统一身份认证系统，提供以下核心功能：

- **OAuth2/OIDC**：标准 OAuth2 授权码流程 + PKCE（推荐）
- **短信验证码**：手机号注册、登录
- **密码认证**：传统用户名/密码登录
- **社交登录**：微信网页版、微信小程序
- **多端支持**：Web 端、小程序端统一使用 OAuth2 Token

### 基础信息

- **API 服务器**: 默认监听 `:8080`
- **Web 服务器**: 默认监听 `:80`
- **数据格式**: JSON
- **字符编码**: UTF-8
- **时区**: UTC
- **超时设置**:
  - 读取超时: 10 秒
  - 写入超时: 10 秒
  - 空闲超时: 120 秒
  - HTTP 客户端超时: 10 秒
- **CORS**: 已启用跨域资源共享

---

## 认证方式

### 1. Bearer Token - OAuth2 (推荐)

**适用场景**：Web 端、小程序端、移动应用

所有客户端应用推荐使用 OAuth2 Access Token 进行身份认证：

```http
Authorization: Bearer ory_at_eyJhbGciOiJSUzI1NiIsInR5cCI6IkpXVCJ9...
```

**特性**:
- ✅ 标准 OAuth2/OIDC 协议
- ✅ 支持 Token 刷新 (Refresh Token)
- ✅ 跨域友好，无 Cookie 限制
- ✅ 细粒度权限控制 (Scopes)
- ✅ 可撤销，安全性高

**获取方式**：
- **Web 端**：Authorization Code + PKCE 流程
- **小程序**：Native OAuth API (`/oauth/native/wechat`)
- **刷新**：使用 Refresh Token 自动刷新

**Token 验证**：
- 后端通过 Token Introspection (`/oauth/token/verify`) 验证
- 或调用 Hydra Admin API 验证

---

### 2. Session Cookie (兼容)

**适用场景**：传统 Web 应用（同域部署）

Kratos Session Cookie 认证方式（兼容旧版）：

```http
Cookie: ory_kratos_session=MTY5ODc2...
```

**特性**:
- HttpOnly, Secure, SameSite 保护
- 自动随请求发送
- 受 SameSite 跨域限制
- ⚠️ 推荐迁移到 OAuth2 模式

---

### 3. API Key (内部服务)

**适用场景**：Kratos Courier 等内部服务间调用

```http
X-API-Key: internal-kratos-courier-key
```

**说明**：仅用于 OneAuth 内部组件通信，不对外开放

---

## API 端点

### 健康检查

#### `GET /health`

检查服务健康状态。

**请求**:
```http
GET /health HTTP/1.1
Host: localhost:8080
```

**响应** (200 OK):
```
OK
```

---

### OIDC Discovery

OneAuth 完全支持 OpenID Connect Discovery 标准，客户端可以通过 Discovery 端点自动获取所有必要的配置信息。

#### `GET /.well-known/openid-configuration`

获取 OIDC Discovery 配置信息。

**请求**:
```http
GET /.well-known/openid-configuration HTTP/1.1
Host: localhost:8080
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

**说明**:
- 客户端可以使用此端点自动配置 OIDC/OAuth2 客户端库
- 所有标准 OIDC 库都支持通过 Discovery 自动配置
- 配置信息包含所有必要的端点和支持的功能

---

#### `GET /.well-known/jwks.json`

获取 JSON Web Key Set (JWKS)，用于验证 ID Token 和 Access Token 签名。

**请求**:
```http
GET /.well-known/jwks.json HTTP/1.1
Host: localhost:8080
```

**响应** (200 OK):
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

**使用示例**:

*JavaScript - 使用标准 OIDC 库*:
```javascript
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

*手动获取配置*:
```javascript
async function getOIDCConfig() {
  const response = await fetch('http://localhost:8080/.well-known/openid-configuration');
  return response.json();
}

async function initOAuthClient() {
  const config = await getOIDCConfig();

  return {
    authorizationEndpoint: config.authorization_endpoint,
    tokenEndpoint: config.token_endpoint,
    userInfoEndpoint: config.userinfo_endpoint,
    revocationEndpoint: config.revocation_endpoint,
    jwksUri: config.jwks_uri
  };
}
```

---

### SMS 短信服务

#### `POST /api/sms/send`

发送短信验证码。

**请求头**:
```http
Content-Type: application/json
```

**请求体**:
```json
{
  "phone": "+8613800138000",
  "purpose": "login"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| phone | string | 是 | 手机号 (E.164格式，如 +8613800138000) |
| purpose | string | 否 | 用途：login, register, reset_password (默认: login) |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "Verification code sent successfully"
}
```

**错误响应** (400 Bad Request):
```json
{
  "success": false,
  "message": "Phone number is required"
}
```

**速率限制**:
- 每小时最多 10 次
- 同一手机号间隔至少 60 秒

---

#### `POST /api/sms/verify`

验证短信验证码（仅验证，不创建会话）。

**请求体**:
```json
{
  "phone": "+8613800138000",
  "code": "123456",
  "purpose": "login"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| phone | string | 是 | 手机号 |
| code | string | 是 | 6位数验证码 |
| purpose | string | 否 | 用途 (默认: login) |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "Verification successful"
}
```

**错误响应** (400 Bad Request):
```json
{
  "success": false,
  "message": "Invalid verification code"
}
```

---

### Kratos 扩展

#### `POST /api/kratos/courier`

**内部接口** - Kratos Courier HTTP 集成，用于发送 SMS 验证码。

**请求头**:
```http
Content-Type: application/json
X-API-Key: internal-kratos-courier-key
```

**请求体**:
```json
{
  "to": "+8613800138000",
  "template_type": "verification",
  "code": "123456"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| to | string | 是 | 接收者（手机号或邮箱） |
| template_type | string | 否 | 模板类型（保留字段） |
| code | string | 是 | 验证码 |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "SMS sent successfully"
}
```

**处理逻辑**:
- 如果 `to` 包含 `@`，视为邮箱，委托 Kratos SMTP 处理
- 否则视为手机号，调用阿里云 SMS API 发送

---

#### `POST /api/kratos/set-password`

为当前登录用户设置或更新密码。

**认证**: 需要 Kratos Session Cookie 或 X-Session-Token

**请求体**:
```json
{
  "identityId": "550e8400-e29b-41d4-a716-446655440000",
  "password": "NewPassword123!"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| identityId | string | 否 | 身份ID（可选，用于验证） |
| password | string | 是 | 新密码 (最少8位，包含大小写字母和数字) |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "密码已更新"
}
```

**错误响应**:

*401 Unauthorized* - 未登录或会话过期:
```json
{
  "success": false,
  "message": "会话无效或已过期"
}
```

*403 Forbidden* - 身份不匹配:
```json
{
  "success": false,
  "message": "身份信息不匹配"
}
```

---

### 用户设置管理

OneAuth 提供完整的用户设置管理 API，支持用户修改个人信息、密码、邮箱和手机号。

#### `POST /api/settings/profile`

更新用户个人信息（用户名、显示名称、姓名）。

**认证**: 需要 Kratos Session Cookie 或 X-Session-Token

**请求头**:
```http
Content-Type: application/json
Cookie: ory_kratos_session=MTY5ODc2...
```

**请求体**:
```json
{
  "flow_id": "550e8400-e29b-41d4-a716-446655440000",
  "username": "john.doe",
  "display_name": "John Doe",
  "name": {
    "first": "John",
    "last": "Doe"
  }
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| flow_id | string | 是 | Settings Flow ID（通过前端初始化获取） |
| username | string | 否 | 用户名（3-30字符，支持字母、数字、点、下划线、连字符） |
| display_name | string | 否 | 显示名称（1-50字符，支持中文、Emoji） |
| name.first | string | 否 | 名 |
| name.last | string | 否 | 姓 |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "个人信息修改成功"
}
```

**错误响应**:

*400 Bad Request* - 参数错误:
```json
{
  "error": {
    "code": "validation_error",
    "message": "用户名格式不正确"
  }
}
```

*401 Unauthorized* - 未登录:
```json
{
  "error": {
    "code": "unauthorized",
    "message": "会话无效或已过期"
  }
}
```

---

#### `POST /api/settings/password`

修改用户密码。

**认证**: 需要 Kratos Session Cookie

**请求体**:
```json
{
  "flow_id": "550e8400-e29b-41d4-a716-446655440000",
  "password": "NewPassword123!"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| flow_id | string | 是 | Settings Flow ID |
| password | string | 是 | 新密码（至少8位） |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "密码修改成功"
}
```

**错误响应**:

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

#### `POST /api/settings/email`

修改用户邮箱（第一步：更新 traits.email）。

**认证**: 需要 Kratos Session Cookie

**请求体**:
```json
{
  "flow_id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "newemail@example.com"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| flow_id | string | 是 | Settings Flow ID |
| email | string | 是 | 新邮箱地址 |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "邮箱已更新，请验证新邮箱"
}
```

**说明**:
- 调用此 API 后，需要立即调用 `/api/settings/email/verify/send` 发送验证码
- 邮箱地址会立即更新到 `traits.email`
- 但需要验证后才会添加到 `verified_addresses` 列表

---

#### `POST /api/settings/email/verify/send`

发送邮箱验证码。

**认证**: 需要 Kratos Session Cookie

**请求体**:
```json
{
  "email": "newemail@example.com"
}
```

**响应** (200 OK):
```json
{
  "flow_id": "abc-123-verification-flow-id",
  "success": true,
  "message": "验证码已发送到邮箱"
}
```

**说明**: 返回的 `flow_id` 用于下一步验证

---

#### `POST /api/settings/email/verify`

验证邮箱验证码。

**认证**: 需要 Kratos Session Cookie

**请求体**:
```json
{
  "flow_id": "abc-123-verification-flow-id",
  "code": "123456"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| flow_id | string | 是 | Verification Flow ID（从发送接口返回） |
| code | string | 是 | 6位验证码 |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "邮箱验证成功"
}
```

**错误响应**:

*400 Bad Request* - 验证码错误:
```json
{
  "error": {
    "code": "invalid_code",
    "message": "验证码错误或已过期"
  }
}
```

---

#### `POST /api/settings/phone`

修改用户手机号（第一步：更新 traits.phone）。

**认证**: 需要 Kratos Session Cookie

**请求体**:
```json
{
  "flow_id": "550e8400-e29b-41d4-a716-446655440000",
  "phone": "+8613800138000"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| flow_id | string | 是 | Settings Flow ID |
| phone | string | 是 | 新手机号（E.164格式） |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "手机号已更新，请验证新手机号"
}
```

---

#### `POST /api/settings/phone/verify/send`

发送手机验证码。

**认证**: 需要 Kratos Session Cookie

**请求体**:
```json
{
  "phone": "+8613800138000"
}
```

**响应** (200 OK):
```json
{
  "flow_id": "abc-123-verification-flow-id",
  "success": true,
  "message": "验证码已发送到手机"
}
```

**速率限制**: 60秒内只能发送一次

---

#### `POST /api/settings/phone/verify`

验证手机验证码。

**认证**: 需要 Kratos Session Cookie

**请求体**:
```json
{
  "flow_id": "abc-123-verification-flow-id",
  "code": "123456"
}
```

**响应** (200 OK):
```json
{
  "success": true,
  "message": "手机号验证成功"
}
```

---

### 用户设置完整流程示例

#### 修改邮箱完整流程

```bash
# Step 1: 初始化 Settings Flow（前端执行）
curl http://localhost:4433/self-service/settings/browser

# Step 2: 更新邮箱
curl -X POST http://localhost:8080/api/settings/email \
  -H "Content-Type: application/json" \
  -H "Cookie: ory_kratos_session=MTY5ODc2..." \
  -d '{
    "flow_id": "550e8400-e29b-41d4-a716-446655440000",
    "email": "newemail@example.com"
  }'

# Step 3: 发送验证码
curl -X POST http://localhost:8080/api/settings/email/verify/send \
  -H "Content-Type: application/json" \
  -H "Cookie: ory_kratos_session=MTY9ODc2..." \
  -d '{
    "email": "newemail@example.com"
  }'

# Step 4: 验证邮箱
curl -X POST http://localhost:8080/api/settings/email/verify \
  -H "Content-Type: application/json" \
  -H "Cookie: ory_kratos_session=MTY5ODc2..." \
  -d '{
    "flow_id": "abc-123-verification-flow-id",
    "code": "123456"
  }'
```

#### 修改手机号完整流程

```bash
# Step 1: 初始化 Settings Flow（前端执行）
curl http://localhost:4433/self-service/settings/browser

# Step 2: 更新手机号
curl -X POST http://localhost:8080/api/settings/phone \
  -H "Content-Type: application/json" \
  -H "Cookie: ory_kratos_session=MTY5ODc2..." \
  -d '{
    "flow_id": "550e8400-e29b-41d4-a716-446655440000",
    "phone": "+8613900139000"
  }'

# Step 3: 发送验证码
curl -X POST http://localhost:8080/api/settings/phone/verify/send \
  -H "Content-Type: application/json" \
  -H "Cookie: ory_kratos_session=MTY5ODc2..." \
  -d '{
    "phone": "+8613900139000"
  }'

# Step 4: 验证手机号
curl -X POST http://localhost:8080/api/settings/phone/verify \
  -H "Content-Type: application/json" \
  -H "Cookie: ory_kratos_session=MTY5ODc2..." \
  -d '{
    "flow_id": "abc-123-verification-flow-id",
    "code": "123456"
  }'
```

---

### 密码恢复

OneAuth 提供邮箱和手机号两种密码恢复方式。

#### 邮箱密码恢复

**方式**: 使用 Kratos 原生 Recovery Flow

邮箱密码恢复通过 Kratos 原生 API 实现，详见 [Kratos Recovery 文档](https://www.ory.sh/docs/kratos/self-service/flows/account-recovery-password-reset)。

**流程**:
1. 初始化 Recovery Flow: `GET /self-service/recovery/browser`
2. 提交邮箱地址: `POST /self-service/recovery?flow=<flow_id>`
3. 接收验证码邮件
4. 提交验证码: `POST /self-service/recovery?flow=<flow_id>`
5. 设置新密码: 重定向到 Settings 页面

**配置要求**:
- Identity Schema 中需要配置 `email.recovery.via: email`
- Kratos 配置中需要配置 SMTP 服务

---

#### 手机号密码恢复

**方式**: 使用 OneAuth 安全 API

由于 Kratos v25.4.0 的 Recovery Code API 仅支持邮箱格式，手机号密码恢复通过 OneAuth 后端安全 API 实现。

##### `POST /api/recovery/phone/send`

发送手机号密码恢复验证码。

**请求头**:
```http
Content-Type: application/json
```

**请求体**:
```json
{
  "phone": "+8613800138000"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| phone | string | 是 | 手机号 (E.164格式，如 +8613800138000) |

**响应** (200 OK):
```json
{
  "success": true,
  "message": "验证码已发送",
  "expires_in": 300
}
```

**错误响应**:

*400 Bad Request* - 手机号格式错误:
```json
{
  "error": {
    "code": "invalid_phone",
    "message": "手机号格式不正确"
  }
}
```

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

**速率限制**:
- 同一手机号间隔至少 60 秒
- 每小时最多 10 次
- 验证码有效期 5 分钟

---

##### `POST /api/recovery/phone/verify`

验证手机号密码恢复验证码并重置密码。

**请求头**:
```http
Content-Type: application/json
```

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

*400 Bad Request* - 参数错误:
```json
{
  "error": {
    "code": "invalid_request",
    "message": "请求参数错误"
  }
}
```

*401 Unauthorized* - 验证码错误或过期:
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

**处理流程**:
1. 验证验证码是否正确且未过期
2. 查找手机号对应的 Kratos Identity
3. 通过 Kratos Admin API 更新密码
4. 清除验证码缓存
5. 返回成功响应

**安全说明**:
- ✅ 验证码仅能使用一次
- ✅ 验证码 5 分钟后自动过期
- ✅ 密码通过 Kratos Admin API 安全更新
- ✅ 不暴露 SMS API 给前端
- ✅ 后端验证所有参数

**完整流程示例**:

```bash
# Step 1: 发送验证码
curl -X POST http://localhost:8080/api/recovery/phone/send \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "+8613800138000"
  }'

# Step 2: 验证验证码并重置密码
curl -X POST http://localhost:8080/api/recovery/phone/verify \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "+8613800138000",
    "code": "123456",
    "new_password": "NewPassword123!"
  }'
```

**相关文档**: [PHONE_RECOVERY_SECURITY_FIX.md](../PHONE_RECOVERY_SECURITY_FIX.md)

---

### WeChat OAuth 集成

#### `GET /wechat/auth`

发起微信网页版 OAuth 授权（扫码登录）。

**参数**:
```
login_challenge: Hydra 登录挑战码
```

**处理流程**:
1. 构造微信 OAuth URL
2. 重定向用户到微信二维码页面
3. 用户扫码授权后回调到 `/wechat/callback`

**请求示例**:
```http
GET /wechat/auth?login_challenge=abc123 HTTP/1.1
Host: localhost:8080
```

**响应**: 302 重定向到微信授权页面

---

#### `GET /wechat/callback`

处理微信 OAuth 回调。

**参数**:
| 字段 | 类型 | 说明 |
|------|------|------|
| code | string | 微信授权码 |
| state | string | login_challenge (原样传回) |

**处理流程**:
1. 用微信授权码交换 access_token
2. 获取用户信息 (openid, unionid, nickname, headimgurl)
3. 接受 Hydra 登录请求
4. 重定向到 Hydra 同意页面

**响应**: 302 重定向

---

### Native OAuth (小程序)

#### `POST /oauth/native/wechat`

微信小程序代理授权登录（完整 OAuth2 流程）。

**请求体**:
```json
{
  "client_id": "oneauth-wechat-mini",
  "js_code": "061abc2w3xyz789",
  "phone_code": "abcd1234xyz",
  "code_verifier": "dBjftJeZ292sAKC4v...dGGxJZT_cHhE",
  "code_challenge": "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
  "scope": "openid profile offline",
  "device_info": "{\"model\":\"iPhone 13\",\"system\":\"iOS 15.0\"}"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| client_id | string | 否 | OAuth2 客户端ID (默认配置值) |
| js_code | string | 是 | 微信小程序 wx.login() 返回的 code |
| phone_code | string | 是 | 微信手机号授权 code |
| code_verifier | string | 是 | PKCE verifier (43-128字符) |
| code_challenge | string | 否 | PKCE challenge (自动计算) |
| scope | string | 否 | OAuth2 scopes (默认配置值) |
| device_info | string | 否 | 设备信息 JSON |

**响应** (200 OK):
```json
{
  "access_token": "ory_at_abc123...",
  "token_type": "bearer",
  "expires_in": 3599,
  "refresh_token": "ory_rt_xyz789...",
  "id_token": "eyJhbGciOiJSUzI1NiIs...",
  "scope": "openid profile offline",
  "subject": "wechat-mini:unionid_abc123",
  "wechat_unionid": "unionid_abc123",
  "wechat_openid": "openid_xyz789",
  "phone_number": "+8613800138000",
  "phone_country_code": "86",
  "phone_pure_number": "13800138000"
}
```

**处理流程**:
1. 用 js_code 换取微信 session (openid, unionid)
2. 用 phone_code 获取手机号
3. 发起 Hydra OAuth2 授权流程（PKCE）
4. 接受登录 + 同意
5. 用授权码换取 Token
6. 返回完整 OAuth2 Token 响应

---

#### `POST /oauth/native/cli`

CLI 工具密码登录（完整 OAuth2 流程）。

**请求体**:
```json
{
  "client_id": "cli-tool",
  "username": "user@example.com",
  "password": "mypassword",
  "code_verifier": "dBjftJeZ292sAKC4v...dGGxJZT_cHhE",
  "scope": "openid profile offline"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| client_id | string | 否 | OAuth2 客户端ID (默认: cli-tool) |
| username | string | 是 | 用户名（邮箱/手机号/用户名） |
| password | string | 是 | 密码 |
| code_verifier | string | 是 | PKCE verifier (43-128字符) |
| scope | string | 否 | OAuth2 scopes (默认: openid profile offline) |

**响应** (200 OK):
```json
{
  "access_token": "ory_at_abc123...",
  "token_type": "bearer",
  "expires_in": 3599,
  "refresh_token": "ory_rt_xyz789...",
  "id_token": "eyJhbGciOiJSUzI1NiIs...",
  "scope": "openid profile offline",
  "subject": "550e8400-e29b-41d4-a716-446655440000",
  "username": "user@example.com"
}
```

**错误响应**:

*401 Unauthorized* - 认证失败:
```json
{
  "error": "authentication failed"
}
```

*400 Bad Request* - 参数错误:
```json
{
  "error": "missing username/password/code_verifier"
}
```

**处理流程**:
1. 通过 Kratos 验证用户名和密码
2. 获取用户身份信息
3. 发起 Hydra OAuth2 授权流程（PKCE）
4. 自动接受登录 + 同意
5. 用授权码换取 Token
6. 返回完整 OAuth2 Token 响应

**使用场景**:
- CLI 工具静默登录
- 后端服务间认证
- 自动化脚本
- 无浏览器环境的应用

**安全注意事项**:
- 必须使用 PKCE 保护授权码
- 仅在安全环境下使用密码认证
- 建议使用 HTTPS
- 定期轮换 refresh_token

---

#### `GET /oauth/native/session`

通过 Access Token 查询当前身份信息。

**认证**: 需要 Bearer Token

**请求头**:
```http
Authorization: Bearer ory_at_abc123...
```

**响应** (200 OK):
```json
{
  "active": true,
  "scope": "openid profile offline",
  "client_id": "oneauth-wechat-mini",
  "sub": "wechat-mini:unionid_abc123",
  "exp": 1732012345,
  "iat": 1732008745,
  "wechat_openid": "openid_xyz789",
  "wechat_unionid": "unionid_abc123",
  "channel": "wechat_mini",
  "phone_number": "+8613800138000"
}
```

**错误响应** (401 Unauthorized):
```json
{
  "active": false
}
```

---

### Web OAuth (Web端)

#### `PUT /api/hydra/login/accept`

**Web 端专用** - 接受 Hydra 登录挑战（Web OAuth2 流程）。

Web 端使用 Authorization Code + PKCE 流程，当用户在 OneAuth 统一登录页完成认证后（密码/SMS/微信），前端调用此接口接受 Hydra 登录挑战。

**HTTP 方法**: PUT 或 POST（推荐使用 PUT）

**认证**: 需要 Kratos Session Cookie（用户已在 Kratos 登录）

**请求头**:
```http
Content-Type: application/json
Cookie: ory_kratos_session=MTY5ODc2...
```

**请求体**:
```json
{
  "login_challenge": "abc123xyz789..."
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| login_challenge | string | 是 | Hydra 登录挑战码（从 URL 参数获取） |

**响应** (200 OK):
```json
{
  "success": true,
  "redirect_to": "http://localhost:4444/oauth2/auth?client_id=oneauth-web&..."
}
```

**错误响应**:

*400 Bad Request* - 缺少 login_challenge:
```json
{
  "success": false,
  "message": "Missing login_challenge parameter"
}
```

*401 Unauthorized* - 未登录或会话过期:
```json
{
  "success": false,
  "message": "User not authenticated with Kratos"
}
```

**处理流程**:
1. 检查 Kratos Session Cookie，获取 Identity ID
2. 调用 Hydra Admin API 接受登录请求
3. 返回 redirect_to URL（前端跳转到此 URL 继续 OAuth2 流程）

---

#### `PUT /api/hydra/consent/accept`

**Web 端专用** - 自动接受 Hydra 授权同意（Web OAuth2 流程）。

Web 端为同一组织内的应用，自动授予所有请求的权限，无需用户手动点击同意。

**HTTP 方法**: PUT 或 POST（推荐使用 PUT）

**请求头**:
```http
Content-Type: application/json
```

**请求体**:
```json
{
  "consent_challenge": "xyz789abc123..."
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| consent_challenge | string | 是 | Hydra 授权挑战码（从 URL 参数获取） |

**响应** (200 OK):
```json
{
  "success": true,
  "redirect_to": "http://localhost:3000/callback?code=ory_ac_xxx&state=..."
}
```

**错误响应**:

*400 Bad Request* - 缺少 consent_challenge:
```json
{
  "success": false,
  "message": "Missing consent_challenge parameter"
}
```

  **处理流程**:
  1. 调用 Hydra Admin API 获取 consent request 信息
  2. 自动接受，授予所有 requested_scope
  3. 返回 redirect_to URL（前端跳转到 callback，拿到授权码）

  ---

  #### `POST /api/oauth/web/exchange`

  **Web 端专用** - 基于 Kratos Session Cookie 的静默 Token Exchange（无需跳转回调页面）。

  **认证**: 需要 Kratos Session Cookie（用户已在 OneAuth 登录）

  **请求头**:
  ```http
  Content-Type: application/json
  Cookie: ory_kratos_session=MTY5ODc2...
  ```

  **请求体**:
  ```json
  {
    "client_id": "oneauth-web",
    "redirect_uri": "http://localhost:3000/callback",
    "scope": "openid profile email offline",
    "code_verifier": "pkce_verifier",
    "code_challenge": "pkce_challenge_optional"
  }
  ```

  **参数说明**:
  | 字段 | 类型 | 必填 | 说明 |
  |------|------|------|------|
  | client_id | string | 是 | Hydra OAuth2 Client ID |
  | redirect_uri | string | 是 | 客户端回调地址（需与 Hydra 客户端配置一致） |
  | scope | string | 否 | OAuth2 scope，默认 `openid profile email offline` |
  | code_verifier | string | 是 | PKCE code_verifier |
  | code_challenge | string | 否 | PKCE code_challenge，不传将由服务端计算 |

  **响应** (200 OK):
  ```json
  {
    "access_token": "ory_at_abc123...",
    "refresh_token": "ory_rt_xyz789...",
    "expires_in": 3600,
    "token_type": "Bearer",
    "id_token": "eyJhbGciOiJSUzI1NiIs...",
    "subject": "kratos_identity_id"
  }
  ```

  **处理流程**:
  1. 校验 Kratos Session，获取 Identity ID
  2. 通过 Hydra Admin API 自动完成 login/consent
  3. 由 OneAuth 后端完成 code → token 交换并返回

  ---

  #### `PUT /api/hydra/consent/reject`

**Web 端专用** - 拒绝 Hydra 授权同意（异常情况使用）。

**HTTP 方法**: PUT 或 POST（推荐使用 PUT）

**请求体**:
```json
{
  "consent_challenge": "xyz789abc123...",
  "error": "access_denied",
  "error_description": "User denied the request"
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| consent_challenge | string | 是 | Hydra 授权挑战码 |
| error | string | 否 | OAuth2 错误码（默认: access_denied） |
| error_description | string | 否 | 错误描述 |

**响应** (200 OK):
```json
{
  "success": true,
  "redirect_to": "http://localhost:3000/callback?error=access_denied&..."
}
```

---

### 统一 OAuth2 Token 管理

#### `POST /api/oauth/refresh`

**统一 Token 刷新服务** - 所有产品（Web、小程序）统一使用。

**请求头**:
```http
Content-Type: application/json
```

**请求体**:
```json
{
  "refresh_token": "ory_rt_xyz789..."
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| refresh_token | string | 是 | OAuth2 Refresh Token (必须以 "ory_rt_" 开头) |

**响应** (200 OK):
```json
{
  "access_token": "ory_at_new_abc123...",
  "refresh_token": "ory_rt_new_xyz789...",
  "expires_in": 3600,
  "token_type": "Bearer",
  "scope": "openid profile offline"
}
```

**错误响应**:

*400 Bad Request* - 格式错误:
```json
{
  "error": {
    "code": 4004,
    "message": "Invalid refresh_token format"
  }
}
```

*401 Unauthorized* - Token 无效或已过期:
```json
{
  "error": {
    "code": 2002,
    "message": "Invalid or expired refresh token",
    "details": "invalid_token"
  }
}
```

*500 Internal Server Error* - 服务器错误:
```json
{
  "error": {
    "code": 5001,
    "message": "Token refresh failed"
  }
}
```

**特性**:
- ✅ 自动刷新 access_token
- ✅ 返回新的 refresh_token (rotation)
- ✅ 支持所有 OAuth2 客户端
- ✅ 统一接口，简化客户端实现

---

#### `POST /api/oauth/logout`

**统一登出服务** - 撤销 OAuth2 Tokens + 清除 Kratos Session。

支持同域和跨域两种场景，客户端可以选择最适合的方式传递session信息。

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

**错误响应**:

*400 Bad Request* - 请求格式错误:
```json
{
  "error": {
    "code": 4002,
    "message": "Invalid request format"
  }
}
```

*405 Method Not Allowed* - 方法不允许:
```json
{
  "error": {
    "code": 4001,
    "message": "Method not allowed"
  }
}
```

**处理流程**:
1. 撤销 OAuth2 Access Token (如果提供)
2. 撤销 OAuth2 Refresh Token (如果提供)
3. 撤销 Kratos Session (优先使用 session_token，回退到 Cookie)
4. 清除 Kratos Session Cookie
5. 返回统一结果

**特性**:
- ✅ 完整登出 (Tokens + Session)
- ✅ 支持跨域场景
- ✅ 容错处理 (部分失败不影响其他操作)
- ✅ 统一接口，所有客户端使用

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

**相关文档**: [UNIFIED_LOGOUT_IMPLEMENTATION.md](../UNIFIED_LOGOUT_IMPLEMENTATION.md)

---

### Token 验证
```

**应用场景**:
- ✅ Web 端自动刷新 Access Token
- ✅ 小程序后台刷新 Token
- ✅ 移动应用 Token 续期

**优势**:
- 统一 API，所有产品使用相同端点
- OneAuth 代理 Hydra Token Endpoint
- 零代码重复
- 集中监控和管理

**相关文档**: [ONEAUTH_TOKEN_REFRESH_SUMMARY.md](./ONEAUTH_TOKEN_REFRESH_SUMMARY.md)

---
{
  "success": true,
  "message": "Logout successful"
}
```

**响应** (200 OK) - 部分失败 (有警告):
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

**操作内容**:
1. ✅ 撤销 Hydra Access Token
2. ✅ 撤销 Hydra Refresh Token
3. ✅ 清除 Kratos Session
4. ✅ 清除 Session Cookie

**应用场景**:
- ✅ Web 端用户登出
- ✅ 小程序用户登出
- ✅ 完全清除所有会话和 Token

**优势**:
- 一次 API 调用完成所有操作
- 完整登出 (Tokens + Session)
- 容错处理 (部分失败也继续)
- 与 Token 刷新服务架构一致

**相关文档**: [UNIFIED_LOGOUT_IMPLEMENTATION.md](./UNIFIED_LOGOUT_IMPLEMENTATION.md)

---

### Token 验证

#### `POST /oauth/token/verify`

业务后端验证 Access Token（Token Introspection）。

**请求体**:
```json
{
  "token": "ory_at_abc123..."
}
```

**参数说明**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| token | string | 是 | OAuth2 Access Token |

**响应** (200 OK):
```json
{
  "active": true,
  "scope": "openid profile offline",
  "client_id": "oneauth-wechat-mini",
  "sub": "wechat-mini:unionid_abc123",
  "exp": 1732012345,
  "iat": 1732008745,
  "wechat_openid": "openid_xyz789",
  "wechat_unionid": "unionid_abc123",
  "phone_number": "+8613800138000"
}
```

**Token 无效时**:
```json
{
  "active": false
}
```

**应用场景**:
- 业务后端验证小程序请求
- API Gateway Token 校验
- 服务间鉴权

---

### Hydra OIDC Broker

#### `GET /hydra/login`

展示自定义登录页面（Hydra Login Flow）。

**参数**:
```
login_challenge: Hydra 登录挑战码
```

**响应**: HTML 登录页面

---

#### `POST /hydra/login/accept`

接受登录并重定向到微信授权。

**表单参数**:
```
login_challenge: Hydra 登录挑战码
```

**处理**: 重定向到 `/wechat/auth?login_challenge=...`

---

#### `GET /hydra/consent`

展示授权同意页面（Hydra Consent Flow）。

**参数**:
```
consent_challenge: Hydra 同意挑战码
```

**响应**: HTML 同意页面

---

#### `POST /hydra/consent/accept`

接受授权同意。

**表单参数**:
```
consent_challenge: Hydra 同意挑战码
```

**处理流程**:
1. 调用 Hydra Admin API 接受同意
2. 授予 `openid`, `profile` scopes
3. 注入 ID Token claims (nickname, picture)
4. 重定向回客户端

**响应**: 302 重定向到客户端 redirect_uri

---

### 前端集成功能

OneAuth 提供了灵活的前端集成功能，支持多种登录场景和用户体验优化。

#### URL 参数支持

OneAuth 的登录页和注册页支持以下 URL 参数：

##### `return_to` - 登录后跳转

**功能**: 指定用户完成认证后应跳转回的页面地址。

**支持页面**:
- `/login` - 登录页
- `/register` - 注册页

**使用示例**:
```
http://localhost:8081/login?return_to=http://localhost:5173/dashboard
```

**JavaScript 示例**:
```javascript
// 获取当前页面 URL 作为返回地址
const currentUrl = window.location.href;

// 构造 OneAuth 登录地址
const oneAuthUrl = 'http://localhost:8081/login';

// 跳转并携带 return_to 参数
window.location.href = `${oneAuthUrl}?return_to=${encodeURIComponent(currentUrl)}`;
```

**特性**:
- ✅ 支持跨域跳转
- ✅ 自动 URL 编码处理
- ✅ 登录和注册之间自动传递
- ✅ 安全的白名单校验（视配置而定）

**交互流程**:
1. 用户点击登录，前端构造带 `return_to` 的 URL
2. 用户在 OneAuth 完成登录或注册
3. 认证成功后，OneAuth 自动重定向回 `return_to` 指定的地址

**注意事项**:
- 始终对 `return_to` 的值进行 `encodeURIComponent` 编码
- 确保 `return_to` 的地址是可信的
- 支持页面间参数自动传递（登录页 → 注册页）

##### 弹窗模式支持 (开发中)

**状态**: 基础功能已实现，自动关闭功能待完善

OneAuth 支持以弹窗形式打开登录页，适用于以下场景：
- 单页应用（SPA）中避免页面完全跳转
- 保持主应用状态
- 更流畅的用户体验

**相关资源**:
- 实现文档: [FRONTEND_REDIRECT_GUIDE.md](./FRONTEND_REDIRECT_GUIDE.md)
- 最新提交: `3bbfb3d` (2025-12-26)

**当前限制**:
- ⚠️ 弹窗自动关闭功能尚未完成
- ⚠️ 需要手动处理登录成功后的窗口关闭

---

#### 自定义登录/注册页面 (设计中)

**状态**: 设计阶段

OneAuth 将支持通过 URL 参数动态定制登录和注册页面的显示内容，满足不同业务系统的需求。

##### 登录页自定义参数

| 参数名 | 类型 | 默认值 | 说明 |
|--------|------|--------|------|
| `login_methods` | string | `password,phone,email` | 启用的登录方式（逗号分隔） |
| `enable_social` | boolean | `true` | 是否显示社交登录 |
| `default_method` | enum | `password` | 默认选中的登录方式 |

**`login_methods` 可选值**:
- `password` - 密码登录（用户名/邮箱/手机号 + 密码）
- `phone` - 手机验证码登录
- `email` - 邮箱验证码登录

**使用示例**:
```
# 仅显示手机验证码登录
http://localhost:8081/login?login_methods=phone&enable_social=false&return_to=http://localhost:3000/dashboard

# 显示密码和邮箱登录，默认选中邮箱
http://localhost:8081/login?login_methods=password,email&default_method=email
```

##### 注册页自定义参数

| 参数名 | 类型 | 默认值 | 说明 |
|--------|------|--------|------|
| `require_username` | boolean | `false` | 是否显示用户名字段 |
| `verify_method` | enum | `email` | 验证方式（email/phone/both） |
| `confirm_password` | boolean | `true` | 是否需要确认密码 |
| `require_name` | boolean | `false` | 是否显示姓名字段（姓、名） |

**使用示例**:
```
# 简化注册（邮箱+密码，无确认密码）
http://localhost:8081/register?verify_method=email&confirm_password=false&return_to=http://localhost:3000/welcome

# 完整注册（用户名+邮箱/手机+确认密码+姓名）
http://localhost:8081/register?require_username=true&verify_method=both&confirm_password=true&require_name=true
```

**约束条件**:
- ⚠️ 登录页至少启用一种登录方式（password/phone/email）
- ⚠️ 注册页至少启用一种验证方式（email/phone）
- ⚠️ 如果 `confirm_password=false`，系统自动填充确认密码字段

**配置优先级**:
```
URL 参数（最高）> Hydra Client 配置（中）> 系统默认配置（最低）
```

**相关资源**:
- 详细设计文档: [CUSTOMIZABLE_LOGIN_REGISTER_DESIGN.md](./CUSTOMIZABLE_LOGIN_REGISTER_DESIGN.md)
- 状态: 设计阶段，计划实施

**Synnovator 集成示例**:
```javascript
// Synnovator 前端代码 - 简化登录（仅手机验证码）
export function redirectToLogin() {
  const returnUrl = window.location.href;
  const params = new URLSearchParams({
    login_methods: 'phone',
    enable_social: 'false',
    return_to: returnUrl,
  });
  window.location.href = `http://localhost:8081/login?${params}`;
}

// Synnovator 前端代码 - 简化注册（邮箱+密码，无确认）
export function redirectToRegister() {
  const returnUrl = window.location.href;
  const params = new URLSearchParams({
    verify_method: 'email',
    confirm_password: 'false',
    require_username: 'false',
    return_to: returnUrl,
  });
  window.location.href = `http://localhost:8081/register?${params}`;
}
```

---

### UI 配置 API

OneAuth 提供 UI 配置 API，支持基于客户端 ID 的多租户 UI 定制。

#### `GET /api/public/ui-config`

获取客户端 UI 配置。

**请求头**:
```http
Accept: application/json
```

**Query 参数**:
| 字段 | 类型 | 必填 | 说明 |
|------|------|------|------|
| client_id | string | 否 | OAuth2 客户端 ID（不传则返回默认配置） |

**请求示例**:
```bash
# 获取默认配置
curl http://localhost:8080/api/public/ui-config

# 获取特定客户端配置
curl http://localhost:8080/api/public/ui-config?client_id=synnovator-web
```

**响应** (200 OK):
```json
{
  "ui": {
    "title": "Synnovator",
    "logo_url": "https://example.com/logo.png",
    "background_url": "https://example.com/bg.jpg",
    "theme_color": "#1677ff",
    "primary_color": "#1677ff",
    "success_color": "#52c41a",
    "error_color": "#ff4d4f"
  },
  "features": {
    "login_methods": ["password", "phone"],
    "default_method": "phone",
    "enable_social": false,
    "enable_remember_me": true,
    "enable_register_link": true,
    "enable_recovery_link": true
  },
  "register": {
    "require_username": false,
    "verify_method": "phone",
    "confirm_password": false,
    "require_name": false
  },
  "social_providers": []
}
```

**配置字段说明**:

**UI 配置** (`ui`):
| 字段 | 类型 | 说明 |
|------|------|------|
| title | string | 页面标题 |
| logo_url | string | Logo 图片 URL |
| background_url | string | 背景图片 URL |
| theme_color | string | 主题颜色 |
| primary_color | string | 主要按钮颜色 |
| success_color | string | 成功提示颜色 |
| error_color | string | 错误提示颜色 |

**功能配置** (`features`):
| 字段 | 类型 | 说明 |
|------|------|------|
| login_methods | string[] | 启用的登录方式 (password/phone/email) |
| default_method | string | 默认登录方式 |
| enable_social | boolean | 是否启用社交登录 |
| enable_remember_me | boolean | 是否显示"记住我" |
| enable_register_link | boolean | 是否显示注册链接 |
| enable_recovery_link | boolean | 是否显示密码恢复链接 |

**注册配置** (`register`):
| 字段 | 类型 | 说明 |
|------|------|------|
| require_username | boolean | 是否需要用户名 |
| verify_method | string | 验证方式 (email/phone/both) |
| confirm_password | boolean | 是否需要确认密码 |
| require_name | boolean | 是否需要姓名 |

**默认配置示例** (client_id 未提供或未找到):
```json
{
  "ui": {
    "title": "OneAuth",
    "theme_color": "#1677ff"
  },
  "features": {
    "login_methods": ["password", "phone", "email"],
    "default_method": "password",
    "enable_social": true,
    "enable_remember_me": true,
    "enable_register_link": true,
    "enable_recovery_link": true
  },
  "register": {
    "require_username": true,
    "verify_method": "both",
    "confirm_password": true,
    "require_name": true
  },
  "social_providers": ["google", "github", "wechat"]
}
```

**配置优先级**:
```
URL 参数 (最高) > UI Config API 配置 (中) > 系统默认配置 (最低)
```

**前端集成示例**:

*React*:
```javascript
import { useEffect, useState } from 'react';

function useUIConfig(clientId) {
  const [config, setConfig] = useState(null);

  useEffect(() => {
    async function fetchConfig() {
      const url = clientId
        ? `/api/public/ui-config?client_id=${clientId}`
        : '/api/public/ui-config';
      const response = await fetch(url);
      const data = await response.json();
      setConfig(data);
    }
    fetchConfig();
  }, [clientId]);

  return config;
}

// 使用
function LoginPage() {
  const config = useUIConfig('synnovator-web');

  if (!config) return <div>Loading...</div>;

  return (
    <div style={{ backgroundColor: config.ui.theme_color }}>
      <h1>{config.ui.title}</h1>
      {/* 根据 config.features 渲染登录方式 */}
    </div>
  );
}
```

*Vue*:
```javascript
import { ref, onMounted } from 'vue';

export function useUIConfig(clientId) {
  const config = ref(null);

  onMounted(async () => {
    const url = clientId
      ? `/api/public/ui-config?client_id=${clientId}`
      : '/api/public/ui-config';
    const response = await fetch(url);
    config.value = await response.json();
  });

  return { config };
}
```

**配置文件位置**:
- 配置文件: `config/ui-config.json`
- Docker 挂载: `/app/config/ui-config.json`

**相关文档**:
- [MULTI_THEME_UI_IMPLEMENTATION.md](../MULTI_THEME_UI_IMPLEMENTATION.md)
- [CONFIG_SYNC_SUMMARY.md](../CONFIG_SYNC_SUMMARY.md)

---

## 错误码

### HTTP 状态码

| 状态码 | 说明 |
|--------|------|
| 200 OK | 请求成功 |
| 201 Created | 资源创建成功 |
| 400 Bad Request | 请求参数错误 |
| 401 Unauthorized | 未授权或会话过期 |
| 403 Forbidden | 权限不足 |
| 404 Not Found | 资源不存在 |
| 405 Method Not Allowed | HTTP 方法不允许 |
| 429 Too Many Requests | 速率限制 |
| 500 Internal Server Error | 服务器内部错误 |
| 502 Bad Gateway | 上游服务错误 (Kratos/Hydra/WeChat) |
| 503 Service Unavailable | 服务不可用 |

### 业务错误码

**SMS 相关**:
- `PHONE_REQUIRED`: 手机号必填
- `CODE_REQUIRED`: 验证码必填
- `INVALID_CODE`: 验证码错误或已过期
- `RATE_LIMIT_EXCEEDED`: 超过速率限制
- `SMS_SEND_FAILED`: 短信发送失败

**认证相关**:
- `SESSION_INVALID`: 会话无效或已过期
- `IDENTITY_MISMATCH`: 身份信息不匹配
- `PASSWORD_WEAK`: 密码强度不足
- `OAUTH_ERROR`: OAuth 流程错误

**系统相关**:
- `CONFIG_ERROR`: 配置错误
- `KRATOS_ERROR`: Kratos API 错误
- `HYDRA_ERROR`: Hydra API 错误
- `WECHAT_ERROR`: 微信 API 错误

---

## 使用示例

### 示例 1: 手机号验证码登录

**Step 1: 发送验证码**
```bash
curl -X POST http://localhost:8080/api/sms/send \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "+8613800138000",
    "purpose": "login"
  }'
```

**Step 2: 验证码登录（通过 Kratos）**

通过 Kratos Native Login Flow:
```bash
# 1. 初始化登录流程
curl http://localhost:4433/self-service/login/api

# 2. 提交手机号和验证码
curl -X POST http://localhost:4433/self-service/login?flow=<flow_id> \
  -H "Content-Type: application/json" \
  -d '{
    "method": "code",
    "identifier": "+8613800138000",
    "code": "123456"
  }'
```

---

### 示例 2: 设置密码

```bash
curl -X POST http://localhost:8080/api/kratos/set-password \
  -H "Content-Type: application/json" \
  -H "Cookie: ory_kratos_session=MTY5ODc2..." \
  -d '{
    "password": "NewPassword123!"
  }'
```

---

### 示例 3: 微信小程序登录

```bash
curl -X POST http://localhost:8080/oauth/native/wechat \
  -H "Content-Type: application/json" \
  -d '{
    "js_code": "061abc2w3xyz789",
    "phone_code": "abcd1234xyz",
    "code_verifier": "dBjftJeZ292sAKC4v...dGGxJZT_cHhE"
  }'
```

**响应**:
```json
{
  "access_token": "ory_at_abc123...",
  "refresh_token": "ory_rt_xyz789...",
  "id_token": "eyJhbGciOiJSUzI1NiIs...",
  "expires_in": 3599,
  "subject": "wechat-mini:unionid_abc123",
  "phone_number": "+8613800138000"
}
```

---

### 示例 4: 验证 Access Token

**业务后端验证小程序 Token**:
```bash
curl -X POST http://localhost:8080/oauth/token/verify \
  -H "Content-Type: application/json" \
  -d '{
    "token": "ory_at_abc123..."
  }'
```

**响应**:
```json
{
  "active": true,
  "sub": "wechat-mini:unionid_abc123",
  "phone_number": "+8613800138000",
  "exp": 1732012345
}
```

---

### 示例 5: 查询会话信息

```bash
curl -X GET http://localhost:8080/oauth/native/session \
  -H "Authorization: Bearer ory_at_abc123..."
```

**响应**:
```json
{
  "active": true,
  "sub": "wechat-mini:unionid_abc123",
  "wechat_openid": "openid_xyz789",
  "phone_number": "+8613800138000",
  "channel": "wechat_mini"
}
```

---

### 示例 6: Web 端 OAuth2 登录流程 (✅ 已实现)

**完整的 Web 端 OAuth2 Authorization Code + PKCE 流程**，已在 Synnovator Frontend 中完整实现:

**Step 1: 业务前端发起 OAuth2 授权请求**
```javascript
// oauth2Service.js - initiateOAuth2Login()
// 前端生成 PKCE 参数
const codeVerifier = generateRandomString(64)
const codeChallenge = await sha256Base64Url(codeVerifier)
const state = generateRandomString(32)

// 保存到 sessionStorage
sessionStorage.setItem('oauth_code_verifier', codeVerifier)
sessionStorage.setItem('oauth_state', state)
sessionStorage.setItem('oauth_return_url', returnUrl)

// 跳转到 Hydra 授权端点
const params = new URLSearchParams({
  client_id: 'synnovator-web',  // 使用业务系统的 client_id
  redirect_uri: 'http://localhost:3000/callback',
  response_type: 'code',
  scope: 'openid profile email offline',
  state: state,
  code_challenge: codeChallenge,
  code_challenge_method: 'S256'
})

window.location.href = `http://localhost:4444/oauth2/auth?${params}`
```

**Step 2: Hydra 重定向到 OneAuth 登录页**

Hydra 会自动重定向到:
```
http://localhost:8081/login?login_challenge=abc123xyz789...
```

**Step 3: 用户在 OneAuth 页面登录**

用户选择登录方式（密码/SMS/邮箱验证码/微信），完成 Kratos 认证，获得 Session Cookie。

**Step 4: OneAuth 登录页自动处理 OAuth2 流程**

OneAuth `LoginForm` 组件检测到 URL 中的 `login_challenge` 参数，登录成功后自动调用后端 API：

```javascript
// OneAuth 前端自动执行
const loginAcceptResponse = await fetch(
  `/api/hydra/login/accept?login_challenge=${loginChallenge}`,
  {
    method: 'POST',
    credentials: 'include'  // 自动发送 Kratos Session Cookie
  }
)

const loginData = await loginAcceptResponse.json()

// 跳转回 Hydra
window.location.href = loginData.redirect_to
```

后端 API 处理（`/api/hydra/login/accept`）：
```bash
# 后端自动执行的逻辑（前端只需调用此 API）
curl -X POST http://localhost:8080/api/hydra/login/accept?login_challenge=abc123 \
  -H "Cookie: ory_kratos_session=MTY5ODc2..."
```

**响应**:
```json
{
  "redirect_to": "http://localhost:4444/oauth2/auth?client_id=synnovator-web&..."
}
```

**Step 5: Hydra 自动跳过 Consent（skip_consent: true）**

由于 Hydra 客户端配置了 `skip_consent: true`，Hydra 会：
1. 跳过同意页面
2. 自动生成授权码
3. 直接回调到业务前端

回调 URL:
```
http://localhost:3000/callback?code=ory_ac_xxx&state=...
```

**Step 6: 业务前端用授权码交换 Token (通过 Backend API)**

**重要变更**: Synnovator 实现中，前端不直接调用 Hydra Token 端点，而是通过 Backend API 进行 Token 交换：

```javascript
// OAuth2Callback.jsx - handleOAuth2Callback()
// 1. 验证 state (防止 CSRF)
const savedState = sessionStorage.getItem('oauth_state')
if (state !== savedState) throw new Error('Invalid state')

// 2. 获取 code_verifier
const codeVerifier = sessionStorage.getItem('oauth_code_verifier')

// 3. 调用 Backend API (包含 PKCE)
  method: 'POST',
  headers: { 'Content-Type': 'application/json' },
  credentials: 'include',
  body: JSON.stringify({
    code: code,
    state: state,
    code_verifier: codeVerifier  // ✅ PKCE 验证
  })
})

const data = await response.json()
// Backend 返回: { access_token, refresh_token, user, ... }
```

Backend API (Elixir) 处理:
```bash
# Backend 用 code + code_verifier 向 Hydra 交换 Token
curl -X POST http://localhost:4444/oauth2/token \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "grant_type=authorization_code" \
  -d "code=ory_ac_xxx" \
  -d "redirect_uri=http://localhost:3000/callback" \
  -d "client_id=synnovator-web" \
  -d "code_verifier=<从前端接收>"  # ✅ PKCE

# Backend 同时调用 Hydra Userinfo 获取用户详情
curl http://localhost:4444/userinfo \
  -H "Authorization: Bearer <access_token>"

# Backend 返回完整信息给前端
{
  "access_token": "ory_at_xxx...",
  "refresh_token": "ory_rt_xxx...",
  "expires_in": 3599,
  "token_type": "Bearer",
  "user": {
    "id": "...",
    "email": "...",
    "name": "..."
  }
}
```

**Step 7: 存储 Token 并跳转**

```javascript
// oauth2Service.js - handleOAuth2Callback()
// 保存 Token
localStorage.setItem('syntrust_access_token', data.access_token)
localStorage.setItem('syntrust_refresh_token', data.refresh_token)

// 保存用户信息
localStorage.setItem('syntrust_user', JSON.stringify(data.user))
localStorage.setItem('syntrust_login_status', 'true')

// 清理 PKCE 数据
sessionStorage.removeItem('oauth_code_verifier')
sessionStorage.removeItem('oauth_state')

// 跳转到原始 URL
const returnUrl = sessionStorage.getItem('oauth_return_url') || '/'
sessionStorage.removeItem('oauth_return_url')
window.location.href = returnUrl
```

**关键改进点**:
- ✅ **Backend 代理模式**: Token 交换由 Backend 完成，前端无需直接访问 Hydra
- ✅ **PKCE 安全**: Frontend 生成 code_verifier，Backend 验证
- ✅ **完整用户信息**: Backend 调用 Userinfo 端点，返回完整用户数据
- ✅ **Token 管理**: Backend 可选择性地管理 Token 刷新和会话

---

## 附录

### PKCE (Proof Key for Code Exchange)

**生成 Code Verifier**:
```javascript
// 43-128 字符的随机字符串
const codeVerifier = base64url(crypto.randomBytes(32))
```

**生成 Code Challenge**:
```javascript
const codeChallenge = base64url(sha256(codeVerifier))
```

### 电话号码格式

OneAuth 使用 E.164 国际标准格式：

```
+[国家码][号码]

示例:
+8613800138000  (中国)
+14155552671    (美国)
+442071234567   (英国)
```

自动转换规则：
- 中国11位手机号（1开头）自动添加 `+86` 前缀
- 已有 `+` 前缀保持不变
- 其他格式添加 `+` 前缀

---

## Web 页面

OneAuth 提供可定制的登录和注册页面，支持通过 URL 参数控制 UI 显示内容。

### 登录页面

#### `GET /login`

显示登录页面，支持多种登录方式和 UI 定制。

**URL 参数**:

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `login_challenge` | string | 否 | - | Hydra OAuth2 登录挑战码（OAuth2 流程必需） |
| `return_to` | string | 否 | `/` | 登录成功后跳转地址 |
| `mode` | string | 否 | `normal` | 显示模式：`normal` / `popup` |
| `login_methods` | string | 否 | `password,phone,email` | 启用的登录方式（逗号分隔）：`password` / `phone` / `email` |
| `enable_social` | boolean | 否 | `true` | 是否显示社交登录（Google、GitHub 等） |
| `default_method` | string | 否 | `password` | 默认选中的登录方式 |

**`login_methods` 可选值**:
- `password` - 密码登录（用户名/邮箱/手机号 + 密码）
- `phone` - 手机验证码登录
- `email` - 邮箱验证码登录

**示例 URL**:

```bash
# 示例 1: 只显示手机验证码登录
http://localhost:8081/login?login_methods=phone&enable_social=false

# 示例 2: 显示密码和邮箱验证码登录，默认选中邮箱
http://localhost:8081/login?login_methods=password,email&default_method=email&enable_social=false

# 示例 3: OAuth2 流程 + 自定义登录方式
http://localhost:8081/login?login_challenge=abc123&login_methods=phone&return_to=http://localhost:3000/callback
```

**参数传递规则**:
- 当用户在登录页输入未注册的账号时，系统会自动跳转到注册页
- **所有 UI 定制参数会自动传递到注册页**，确保用户体验一致
- 传递的参数包括：`verify_method`、`confirm_password`、`require_username`、`require_name`、`return_to`、`mode`

---

### 注册页面

#### `GET /register`

显示注册页面，支持字段显示控制和验证方式定制。

**URL 参数**:

| 参数名 | 类型 | 必填 | 默认值 | 说明 |
|--------|------|------|--------|------|
| `flow` | string | 否 | - | Kratos 注册流程 ID（自动初始化） |
| `return_to` | string | 否 | `/` | 注册成功后跳转地址 |
| `mode` | string | 否 | `normal` | 显示模式：`normal` / `popup` |
| `email` | string | 否 | - | 预填充邮箱地址 |
| `phone` | string | 否 | - | 预填充手机号 |
| `require_username` | boolean | 否 | `false` | 是否显示用户名字段 |
| `verify_method` | string | 否 | `email` | 验证方式：`email` / `phone` / `both` |
| `confirm_password` | boolean | 否 | `true` | 是否需要确认密码 |
| `require_name` | boolean | 否 | `false` | 是否显示姓名字段（姓、名） |

**`verify_method` 可选值**:
- `email` - 仅邮箱验证
- `phone` - 仅手机验证
- `both` - 邮箱和手机都支持（用户可选择）

**示例 URL**:

```bash
# 示例 1: 简化注册（只需邮箱+密码，不需要确认密码）
http://localhost:8081/register?verify_method=email&confirm_password=false

# 示例 2: 完整注册（用户名+邮箱/手机+确认密码+姓名）
http://localhost:8081/register?require_username=true&verify_method=both&confirm_password=true&require_name=true

# 示例 3: 仅手机号注册（无用户名，无确认密码）
http://localhost:8081/register?verify_method=phone&confirm_password=false&require_username=false

# 示例 4: 从登录页跳转过来（预填充邮箱，保留 UI 参数）
http://localhost:8081/register?email=user@example.com&verify_method=email&confirm_password=false&return_to=http://localhost:3000/dashboard
```

**自动参数传递**:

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
/register?verify_method=phone&confirm_password=false&require_username=false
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

## 更新记录

| 版本 | 日期 | 说明 |
|------|------|------|
| v3.8.0 | 2026-01-12 | 新增 OIDC Discovery 端点、手机号密码恢复 API、UI Config API 端点；完善 Logout API 说明；同步最新 UI 定制功能 |
| v3.7.0 | 2026-01-09 | 新增 CLI Native OAuth 端点（`/oauth/native/cli`），支持 CLI 工具通过用户名密码静默登录 |
| v3.6.0 | 2026-01-08 | 新增 Web 页面 UI 定制参数文档（登录页、注册页 URL 参数及自动参数传递） |
| v3.5.0 | 2026-01-07 | 新增前端集成功能文档（return_to 参数、弹窗模式支持）；同步最新 API 实现状态 |
| v3.4.0 | 2025-12-05 | 新增用户设置管理 API（个人信息、密码、邮箱、手机号修改） |
| v3.3.0 | 2025-12-01 | 新增统一 Token 刷新和登出服务 |
| v3.2.0 | 2025-11-30 | 更新 Web OAuth2 流程为已实现状态 (Backend 代理 + PKCE) |
| v3.1.0 | 2025-11-26 | 新增 Web OAuth2 端点和流程示例 |
| v3.0.0 | 2025-11-19 | 初始版本，完整 API 文档 |

---

**维护团队**: OneAuth Team @ H2OS Labs
**技术支持**: [GitHub Issues](https://github.com/h2os/one-auth/issues)
