 # OneSystem MVP CLI Reference (`one`)

本文档描述 CLI 命令及其与后端 API 的交互逻辑。

## 1. 基础命令 (Basics)

### 配置与认证 (Login)
*   **Command**: `one login`
*   **Underlying API**: **直接调用 OneAuth (不经过 OneSystem)**
    *   **模式 A (OAuth2 浏览器流程)**:
        1.  CLI 构造 OAuth2 URL，访问 `https://oneauth.corp/oauth2/auth` (Hydra Authorization Endpoint)
        2.  打开浏览器，用户在 OneAuth 页面完成登录
        3.  OneAuth 回调到 CLI 本地 HTTP Server (`http://localhost:8888/callback?code=xxx`)
        4.  CLI 用 `code` 换取 Token: `POST https://oneauth.corp/oauth2/token` (Hydra Token Endpoint)
    *   **模式 B (Native 静默登录)**:
        *   **接口**: `POST /oauth/native/cli` (OneAuth CLI Native Login API)
        *   直接提交用户名、密码和 PKCE verifier 获取 Token，无需复杂的 Kratos 流程。
*   **Response Handling**:
    *   OneAuth 返回 Token JSON (`access_token`, `refresh_token`)
    *   CLI 将 Token 写入 `~/.one/config`
*   **Architecture Note**:
    *   ✅ CLI 直接与 OneAuth 通信，获取 OAuth2 Token
    *   ✅ OneSystem 只作为 Resource Server，不参与登录流程
    *   ✅ OneSystem 通过 Middleware 验证 Token (调用 OneAuth `/oauth/token/verify`)

```bash
# 模式 A: 浏览器跳转认证 (OAuth2 Flow - 默认)
$ one login
Opening browser for login: https://oneauth.corp/oauth2/auth?client_id=onesystem-cli&...
Waiting for authentication...
Login Successful! Token stored in ~/.one/config

# 模式 B: 命令行静默认证 (Native Flow)
$ one login --username john --password 'sct!@123'
Authenticating with OneAuth...
Login Successful!
```

**实现细节**:
- CLI 需要在 OneAuth Hydra 中注册为 OAuth2 Client (client_id: `onesystem-cli`)
- 使用 PKCE (Proof Key for Code Exchange) 保证安全性
- Redirect URI: `http://localhost:8888/callback` (CLI 本地 HTTP Server)

## 2. 资源管理 (Resource Management)

### 查看资源 (Get)
*   **Command**: `one get <kind> [name] [-q query]`
*   **Query Syntax (-q)**:
    *   **Simple Filter**: `key:value` (Metadata 字段)
    *   **Label Filter**: `label.<key>:<value>`
    *   **Spec Filter**: `spec.<key>:<value>` (支持 `>` `>=` `<` `<=` `!=` 以及模糊查询 `~`)
    *   **Wildcard Kind**: `one get "*"` (查询所有资源类型)
*   **Underlying API**:
    *   **List**: `POST /resources/search`
        *   **Request**: `{ "kind": "<kind>", "q": "<query>" }`
    *   **Single**: `GET /<kind>/<name>`
*   **Response Handling**:
    *   **Table View (Default)**: 解析 API 返回的 JSON List，提取 `metadata.name`, `owner`, `status` 等关键字段制表。
    *   **YAML View (-o yaml)**: 直接将 API 返回的 JSON Data 转换为 YAML 输出。

```bash
# Table View (Derived from API JSON)
$ one get ecs
NAME            OWNER   IP              STATUS
aliyun-prod-01  admin   192.168.1.10    Running

# Wildcard Search with Filters
$ one get "*" -q "label.env:prod"

# Fuzzy Search (Spec fields only)
$ one get BareMetalServer -q "spec.user~ubu"

# YAML View (Direct Dump)
$ one get secret db-pass -o yaml
apiVersion: v1
kind: Secret
metadata: ...
data: ...
```

### 删除资源 (Delete)
*   **Command**:
    *   `one delete <kind> <name>`
    *   `one delete -f <file>` (支持 glob 通配符)
*   **Underlying API**: `DELETE /<kind>/<name>`
*   **Response Handling**: 输出 `Deleted <kind>/<name>`。

### 创建与更新 (Create/Apply)
*   **Command**: `one apply -f <file.yaml>`
*   **Underlying API**:
    1.  **Parse**: CLI 解析本地 YAML 为 JSON。
    2.  **Check**: `GET /<kind>/<name>` (判断是否存在)
    3.  **Action**:
        *   若存在: `PUT /<kind>/<name>` (Body: JSON)
        *   若不存在: `POST /<kind>` (Body: JSON)
*   **Response Handling**: 根据 HTTP Status Code (200/201) 输出 `created` 或 `configured`。

```bash
$ one apply -f ./my-app/
service/user-center created
ecs/web-01 unchanged
```

## 3. 运维操作 (Operations)

### 创建机密 (Create Secret)
*   **Command**: `one create secret <name> --from-literal=key=val`
*   **Underlying API**:
    1.  **Encrypt**: `POST /secrets/encrypt` (将 Value 发送给 API 进行 SOPS 加密，返回 `ENC[...]`)
    2.  **Construct**: 本地构建 `Secret` JSON (将加密后的 Value 放入 `data`)。
    3.  **Create**: `POST /secret` (提交加密后的 Payload)。
*   **Response Handling**: 输出 `secret/<name> created`。
*   **Security Note**: 敏感数据仅在 API 加密时短暂传输，存储层只存密文。

### 服务观测 (ext: log)
*   **Command**: `one logs <kind>/<name>`
*   **Capability**: `ext: log` (Dependent on Provider/Extension)
*   **Underlying API**: `GET /<kind>/<name>/logs` (Streaming)
    *   *注: 这是 MVP 规划中的 WebSocket/Stream 接口*
*   **Response Handling**: 将 HTTP Response Body (Stream) 实时打印到 Stdout。

### 远程访问 (SSH/Exec)
*   **Command**: `one ssh user@<name>`
*   **Underlying API**:
    1.  **Resolve**: `GET /resources/search?q=name:<name>` -> 获取 `spec.ip` 和 `auth_secret_ref`。
    2.  **Fetch Key**: `GET /secret/<secret_ref>?decrypt=true` -> 获取 `private_key`。
*   **Action Logic**:
    *   CLI **不调用** 后端 SSH API。
    *   CLI 使用获取到的 IP 和 Key，**在本地内存** 构建 Go SSH Client 直接连接目标服务器 22 端口。

```bash
$ one ssh user@web-01
Resolving server web-01... IP: 192.168.1.10
Fetching auth secret... [In-Memory Injected]
Connected to web-01.
```

## 4. 资源修改 (Resource Modification)

### 在线编辑 (Edit)
*   **Command**: `one edit <kind> <name> [-f file]`
*   **Behavior (Server)**:  编辑线上资源并自动提交 (`PUT`).
*   **Behavior (Local)**: `one edit -f ./deploy/svc.yaml` - 调用编辑器修改本地文件，**保留注释**。

### 快捷修改 (Patch)
*   **Command**:
    *   `one patch <kind> <name> --set spec.replicas=3`
    *   `one patch -f <file> --set spec.replicas=3`
*   **Behavior**: 使用 `--set` 修改字段。本地模式 (-f) 支持**保留注释**的修改。

### 标签管理 (Label)
*   **Command**: `one label <kind> <name> key=value [-f file]`
*   **Behavior**: 添加、更新或删除标签。本地模式 (-f) 支持**保留注释**。


## 5. 密钥管理 (Secret Management)

集成 `secret-tool` 原生功能，基于 SOPS/Age 实现。

*   **Commands**:
    *   `one secret gen-key`: 生成 Age 密钥对 (默认至 `~/.sops/age/keys.txt`)。
    *   `one secret encrypt <text>`: 加密原始字符串。
    *   `one secret decrypt <text>`: 解密密文。
    *   `one secret encrypt-file <file> -i`: 加密 YAML 文件 (SOPS)。
    *   `one secret decrypt-file <file> -i`: 解密 YAML 文件。

