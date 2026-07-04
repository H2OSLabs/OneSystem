# OneSystem MVP API Reference

## 1. 概述 (General)

* **Base URL**: `https://api.onesystem.corp/api/v1`
* **Content-Type**: `application/json`
* **Authentication**: Bearer Token in `Authorization` header.

## 2. 核心资源接口 (Resource API)

标准资源的增删改查。

**Special Logic for Secret**:

- **Write**: 支持 `stringData` 字段写入明文。API Server 会自动调用内部加密机，将其转为 `data` 中的 SOPS 密文，并从存储对象中移除 `stringData`。
- **read**: 默认仅返回 `data` (密文)。如需明文需调用 `?decrypt=true` (仅限 Admin/Owner)。

### 2.1 资源检索 (Search)

**POST** `/resources/search`

* **Description**: 基于 OneQL 语法的高级检索接口。

* **Request Body**:

```json
{
  "kind": "Ecs",                // [Optional]Resource Kind
  "q": "owner:me env:prod",     // OneQL Query String
  "page": 1,
  "size": 20,
  "decrypt": false              // 是否尝试解密敏感字段(需权限)
}

```

* **Response (200 OK)**:

```json
{
  "items": [
    {
      "apiVersion": "v1",
      "kind": "Ecs",
      "metadata": {
        "name": "web-01",
        "owner": "john"
      },
      "spec": { ... }
    }
  ],
  "total": 5,
  "page": 1,
  "size": 20
}

```

### 2.2 获取单资源 (Get)

**GET** `/{kind}/{name}`

* **Query Params**:
   * `decrypt`: `true`/`false` (Default: false). 如果为 true，服务端尝试解密 Secret data。

* **Response (200 OK)**:

```json
{
  "apiVersion": "v1",
  "kind": "Secret",
  "metadata": { "name": "db-pass" },
  "data": {
    "password": "plain-text-if-decrypt-true"
  }
}

```

### 2.3 创建资源 (Create)

标准资源的增删改查。

**Special Logic for Secret**:

* **Write**: 支持 `stringData` 字段写入明文。API Server 会自动调用内部加密机，将其转为 `data` 中的 SOPS 密文，并从存储对象中移除 `stringData`。
* **Read**: 默认仅返回 `data` (密文)。如需明文需调用 `?decrypt=true` (仅限 Admin/Owner)。

**POST** `/{kind}`

* **Request Body**: 完整的 Resource JSON。

```json
{
  "apiVersion": "v1",
  "kind": "Ecs",
  "metadata": { "name": "web-02", "owner": "john" },
  "spec": {
    "image": "ubuntu:22.04",
    "cpu": 2
  }
}

```

* __Response (201 Created)__: 返回创建后的完整对象（含服务端生成的字段如 `id`, `created_at`）。

### 2.4 更新资源 (Update)

**PUT** `/{kind}/{name}`

* **Request Body**: 完整的 Resource JSON (Full Replace)。
* **Response (200 OK)**: 更新后的对象。

### 2.5 删除资源 (Delete)

**DELETE** `/{kind}/{name}`

* **Response (204 No Content)**: 删除成功。

### 2.6 机密工具 (Secret Utils)

提供辅助用的加解密接口，方便客户端在不了解主密钥的情况下生成合法的 SOPS 密文，或调试解密。

**POST** `/secrets/encrypt`

* **Description**: 将明文数据加密为系统可识别的 SOPS 格式。常用于 CLI `create secret` 时预处理数据。
* **Request**: `{ "algorithm": "aes", "data": "my-password" }`
* __Response__: `{ "encrypted_data": "ENC[AES256_GCM,data:...]" }`

**POST** `/secrets/decrypt`

* **Description**: 将 SOPS 密文解密回明文。**严格控制权限**，仅 Owner 或 Admin 可调用。
* __Request__: `{ "encrypted_data": "ENC[AES256_GCM,data:...]" }`
* **Response**: `{ "data": "my-password" }`

## 3. 认证接口 (Auth)

**⚠️ 重要说明**: OneSystem 作为 **OAuth2 Resource Server**，**不提供认证端点**。所有认证操作由 **OneAuth** 完成。

### 3.1 认证架构

```
┌─────────────────────────────────────────────────────────────┐
│                     OneAuth (Auth Provider)                 │
│  - OAuth2 Authorization Server (Ory Hydra)                 │
│  - Identity Provider (Ory Kratos)                          │
│                                                              │
│  Endpoints:                                                  │
│  ✅ POST /api/auth/login-native (Native Login)              │
│  ✅ GET  /oauth2/auth            (OAuth2 Authorization)     │
│  ✅ POST /oauth2/token           (Token Exchange)           │
│  ✅ POST /oauth/token/verify     (Token Verification)       │
│  ✅ POST /api/oauth/refresh      (Token Refresh)            │
│  ✅ POST /api/oauth/logout       (Logout)                   │
└─────────────────────────────────────────────────────────────┘
                          │
                          │ Bearer Token
                          ▼
┌─────────────────────────────────────────────────────────────┐
│                OneSystem (Resource Server)                   │
│  - Validates Bearer Token via OneAuth                       │
│  - Provides Business APIs                                    │
│                                                              │
│  Auth Middleware:                                            │
│  1. Extract Authorization Header                             │
│  2. Call OneAuth /oauth/token/verify                         │
│  3. Inject user context                                      │
│                                                              │
│  ❌ NO Auth Endpoints (由 OneAuth 提供)                     │
└─────────────────────────────────────────────────────────────┘
```

### 3.2 CLI 登录流程

**CLI 直接与 OneAuth 交互，不经过 OneSystem**:

#### 方式 A: OAuth2 浏览器流程 (推荐)

```bash
$ one login
# 1. CLI 构造 OAuth2 URL
#    https://oneauth.corp/oauth2/auth?
#      client_id=onesystem-cli
#      redirect_uri=http://localhost:8888/callback
#      response_type=code
#      scope=openid profile offline
#      code_challenge=xxx (PKCE)
#      code_challenge_method=S256

# 2. 打开浏览器，用户在 OneAuth 完成登录

# 3. OneAuth 回调到 CLI: http://localhost:8888/callback?code=xxx

# 4. CLI 用 code 换 token
curl -X POST https://oneauth.corp/oauth2/token \
  -d "grant_type=authorization_code" \
  -d "code=xxx" \
  -d "client_id=onesystem-cli" \
  -d "redirect_uri=http://localhost:8888/callback" \
  -d "code_verifier=yyy" # PKCE

# 5. 保存 Token 到 ~/.one/config
```

#### 方式 B: Native 静默登录

```bash
$ one login -u user@example.com -p pass123
# CLI 直接调用 OneAuth API
curl -X POST https://oneauth.corp/api/auth/login-native \
  -H "Content-Type: application/json" \
  -d '{"username": "user@example.com", "password": "pass123"}'

# Response:
{
  "access_token": "ory_at_xxx...",
  "refresh_token": "ory_rt_xxx...",
  "expires_in": 3600,
  "user_info": { "sub": "user-id", "role": "developer" }
}
```

### 3.3 OneSystem API 使用 Token

所有 OneSystem API 请求需要携带 Bearer Token:

```bash
# CLI 从 ~/.one/config 读取 access_token
curl https://api.onesystem.corp/api/v1/ecs \
  -H "Authorization: Bearer ory_at_xxx..."

# OneSystem Middleware 验证流程:
# 1. Extract Bearer Token
# 2. Call OneAuth: POST /oauth/token/verify
# 3. Get user info (sub, role, scope)
# 4. Inject to context
# 5. Execute business logic
```

### 3.4 Token 刷新

CLI 自动刷新过期 Token (调用 OneAuth):

```bash
# CLI 检测到 Token 即将过期
curl -X POST https://oneauth.corp/api/oauth/refresh \
  -H "Content-Type: application/json" \
  -d '{"refresh_token": "ory_rt_xxx..."}'

# Response:
{
  "access_token": "ory_at_new...",
  "refresh_token": "ory_rt_new...",
  "expires_in": 3600
}
```

### 3.5 OneAuth API 文档

完整的 OneAuth API 文档，请参考:
- **OneAuth API Reference**: `D:\Work\h2os.cloud\one-auth\docs\API_DOCUMENTATION.md`
- **OneAuth Client Integration Guide**: `D:\Work\h2os.cloud\one-auth\docs\CLIENT_INTEGRATION_GUIDE.md`

### 3.6 Web 终端 (Cloud Shell)

提供基于容器的云端命令行环境，预装 `one` CLI。

**POST** `/terminal/session`

* **Description**: 启动一个临时的 Cloud Shell Pod。
* __Response__: `{ "session_id": "pod-xyz-123", "status": "Pending" }`

**GET** `/terminal/socket`

* **Protocol**: WebSocket (`wss://`)
* **Query Params**:
   * `session_id`: `POST` 返回的会话 ID。
   * `token`: Access Token。

* **Behavior**: 建立到 Cloud Shell Pod 的 `stdin/stdout` 管道。用户在 Web 终端中使用 `one ssh` 连接目标服务器。

## 4. 扩展机制接口 (Internal/Extension)

### 4.1 发布事件 (Publish Event)

**POST** `/events/publish`

* **Description**: Git Syncer 等组件向 Event Bus 发布信号。

* **Request**:

```json
{
  "type": "GitPush",
  "payload": {
    "commit_sha": "abc1234",
    "changed_dirs": ["infra/aws"]
  }
}

```

* **Response (202 Accepted)**: 事件已入列。

## 5. 客户端组合逻辑 (Client-Side Composition)

部分 CLI 高级命令是基于基础 API 的 **组合调用**，服务端不提供单一接口。

### 5.1 SSH 访问 (`one ssh user@host`)

该功能为 **纯客户端逻辑**，服务端不代理 SSH 流量。

* **Logic**:
   1. __Resolve__: 调用 `POST /resources/search` 查询目标 Host (获取 IP 和 `auth_secret_ref`)。
   2. **Fetch Creds**: 调用 `GET /secret/{ref}?decrypt=true` 获取私钥/密码。
   3. **Connect**: 客户端使用 Native SSH Client (Direct TCP) 直连目标 IP。

* **Security Note**: 私钥在内存中处理，不落地。
