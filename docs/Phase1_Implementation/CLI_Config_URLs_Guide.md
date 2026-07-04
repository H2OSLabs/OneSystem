# OneSystem CLI 配置 URL 说明

**版本**: v1.1
**日期**: 2026-01-07
**状态**: ✅ 已修复

---

## 问题背景

用户发现修改 `~/.one/config.json` 中的 `oneauth_url` 后，CLI 登录时浏览器仍然跳转到错误的地址（硬编码的 `http://localhost:8080`）。

### 根本原因

1. **配置未读取**: 原代码在 flag 为空时直接使用硬编码默认值，未读取配置文件
2. **URL 混淆**: OneAuth 有两个不同的端口，原代码未区分

---

## OneAuth 双端口架构

根据 OneAuth 的 `docker-compose.yml` 配置：

```yaml
one-auth:
  ports:
    - "8080:8080"  # API Server (后端 API 调用)
    - "8081:80"    # Web Server (浏览器访问的登录页)
```

### 两个 URL 的用途

| URL | 用途 | 使用场景 | 端口 |
|-----|------|----------|------|
| **oneauth_url** (Web) | 浏览器访问的前端登录页 | OAuth2 浏览器流程 | 8081 |
| **oneauth_api_url** (API) | 后端 API 调用 | Native 静默登录、Token 验证 | 8080 |

---

## 修复内容

### 1. 配置结构更新 ([pkg/cli/config.go](../../pkg/cli/config.go))

```go
// Context represents a OneSystem context
type Context struct {
	Server         string `json:"server"`           // OneSystem API Server
	OneAuthURL     string `json:"oneauth_url"`      // OneAuth Web Server (for browser OAuth2)
	OneAuthAPIURL  string `json:"oneauth_api_url"`  // OneAuth API Server (for Native login)
	AccessToken    string `json:"access_token"`
	RefreshToken   string `json:"refresh_token"`
	User           string `json:"user"`
	ExpiresAt      int64  `json:"expires_at,omitempty"`
}
```

**变更**:
- 新增 `OneAuthAPIURL` 字段
- `OneAuthURL` 注释更新为 "Web Server"

---

### 2. CLI 命令更新 ([cmd/one/commands/login.go](../../cmd/one/commands/login.go))

#### 读取配置文件

```go
// Load existing config to get default URLs
config, err := cli.LoadConfig()
if err != nil {
	// If config doesn't exist, use hardcoded defaults
	config = &cli.Config{
		CurrentContext: "default",
		Contexts: map[string]cli.Context{
			"default": {
				Server:        "http://localhost:8090",
				OneAuthURL:    "http://localhost:8081",
				OneAuthAPIURL: "http://localhost:8080",
			},
		},
	}
}

currentCtx, err := config.GetCurrentContext()
if err != nil {
	currentCtx = &cli.Context{}
}

// Set default URLs from config or flags
if oneauthWebURL == "" {
	oneauthWebURL = currentCtx.OneAuthURL
	if oneauthWebURL == "" {
		oneauthWebURL = "http://localhost:8081"
	}
}
if oneauthAPIURL == "" {
	oneauthAPIURL = currentCtx.OneAuthAPIURL
	if oneauthAPIURL == "" {
		oneauthAPIURL = "http://localhost:8080"
	}
}
```

#### 新增命令行参数

```bash
--oneauth-web-url string   # OneAuth Web URL for browser (default: from config or http://localhost:8081)
--oneauth-api-url string   # OneAuth API URL for backend calls (default: from config or http://localhost:8080)
--server string            # OneSystem server URL (default: from config or http://localhost:8090)
```

#### OAuth2 浏览器流程使用 Web URL

```go
func performOAuth2Login(oneauthWebURL, oneauthAPIURL, onesystemURL string) error {
	// 构造 OAuth2 授权 URL（使用 Web URL）
	authURL := fmt.Sprintf("%s/oauth2/auth?%s", oneauthWebURL, authParams.Encode())

	// Token 交换也使用 Web URL（因为 /oauth2/token 在 Web 端口）
	resp, err := http.PostForm(oneauthWebURL+"/oauth2/token", tokenParams)

	// 保存配置时记录两个 URL
	config.SetContext("default", cli.Context{
		Server:        onesystemURL,
		OneAuthURL:    oneauthWebURL,
		OneAuthAPIURL: oneauthAPIURL,
		...
	})
}
```

#### Native 登录使用 API URL

```go
func performNativeLogin(username, password, oneauthAPIURL, oneauthWebURL, onesystemURL string) error {
	// 调用 Native Login API（使用 API URL）
	resp, err := http.Post(
		oneauthAPIURL+"/api/auth/login-native",
		"application/json",
		bytes.NewBuffer(jsonBody),
	)

	// 保存配置时记录两个 URL
	config.SetContext("default", cli.Context{
		Server:        onesystemURL,
		OneAuthURL:    oneauthWebURL,
		OneAuthAPIURL: oneauthAPIURL,
		...
	})
}
```

---

### 3. 配置模板更新 ([.one/config.json.template](../../.one/config.json.template))

```json
{
  "current_context": "default",
  "contexts": {
    "default": {
      "server": "http://localhost:8090",
      "oneauth_url": "http://localhost:8081",
      "oneauth_api_url": "http://localhost:8080",
      "access_token": "",
      "refresh_token": "",
      "user": "",
      "expires_at": 0
    },
    "production": {
      "server": "https://api.onesystem.corp",
      "oneauth_url": "https://auth.onesystem.corp",
      "oneauth_api_url": "https://auth-api.onesystem.corp",
      "access_token": "",
      "refresh_token": "",
      "user": "",
      "expires_at": 0
    }
  }
}
```

**关键变更**:
- `server`: 修正为 `8090`（OneSystem 默认端口）
- 新增 `oneauth_api_url` 字段

---

## 使用示例

### 1. 使用配置文件（推荐）

**编辑 `~/.one/config.json`**:

```json
{
  "current_context": "default",
  "contexts": {
    "default": {
      "server": "http://localhost:8090",
      "oneauth_url": "http://localhost:8081",
      "oneauth_api_url": "http://localhost:8080"
    }
  }
}
```

**直接登录（自动读取配置）**:

```bash
# OAuth2 浏览器流程
one login

# Native 静默登录
one login -u admin@example.com -p Admin123!
```

---

### 2. 使用命令行参数覆盖

```bash
# 指定自定义 URL（覆盖配置文件）
one login \
  --oneauth-web-url http://localhost:8081 \
  --oneauth-api-url http://localhost:8080 \
  --server http://localhost:8090

# Native 登录指定自定义 URL
one login \
  -u admin@example.com \
  -p Admin123! \
  --oneauth-api-url http://localhost:8080 \
  --server http://localhost:8090
```

---

### 3. 生产环境配置

**如果生产环境的 OneAuth 部署在同一域名的不同路径**:

```json
{
  "production": {
    "server": "https://api.onesystem.corp",
    "oneauth_url": "https://auth.onesystem.corp",
    "oneauth_api_url": "https://auth.onesystem.corp/api"
  }
}
```

**如果生产环境有独立的 API 域名**:

```json
{
  "production": {
    "server": "https://api.onesystem.corp",
    "oneauth_url": "https://auth.onesystem.corp",
    "oneauth_api_url": "https://auth-api.onesystem.corp"
  }
}
```

---

## 配置优先级

```
命令行参数（最高）> 配置文件 > 硬编码默认值（最低）
```

### 示例流程

1. **执行 `one login`**:
   - 尝试读取 `~/.one/config.json`
   - 如果存在，使用 `contexts.default.oneauth_url` 和 `oneauth_api_url`
   - 如果不存在，使用硬编码默认值

2. **执行 `one login --oneauth-web-url http://custom:8081`**:
   - 命令行参数覆盖配置文件和默认值

---

## 验证配置

### 检查当前配置

```bash
cat ~/.one/config.json | jq .
```

### 测试 OAuth2 登录

```bash
one login
```

**期望输出**:

```
Starting OAuth2 login flow...
Opening browser for login: http://localhost:8081/oauth2/auth?client_id=onesystem-cli&...
Waiting for authentication...
Authorization code received, exchanging for token...
✓ Login successful!
✓ OneAuth Web: http://localhost:8081
✓ OneAuth API: http://localhost:8080
✓ OneSystem: http://localhost:8090
✓ Context: default
✓ Token stored in ~/.one/config
```

### 测试 Native 登录

```bash
one login -u admin@example.com -p Admin123!
```

**期望输出**:

```
Authenticating with OneAuth...
✓ Logged in as admin@example.com
✓ OneAuth Web: http://localhost:8081
✓ OneAuth API: http://localhost:8080
✓ OneSystem: http://localhost:8090
✓ Context: default
```

---

## 常见问题

### Q1: 为什么需要两个 OneAuth URL？

**A**: OneAuth 的架构设计如下：

- **Web Server (8081)**: 托管静态前端资源和 OAuth2 端点（`/oauth2/auth`, `/oauth2/token`）
- **API Server (8080)**: 托管后端 API（`/api/auth/login-native`, `/api/oauth/refresh`）

这种分离使得：
- Web 服务器可以独立扩展（CDN、负载均衡）
- API 服务器可以部署在内网，仅供后端调用

### Q2: 生产环境可以只配置一个 URL 吗？

**A**: 如果生产环境部署时 Web 和 API 在同一域名下（使用 Nginx 路由），可以设置为相同值：

```json
{
  "production": {
    "oneauth_url": "https://auth.onesystem.corp",
    "oneauth_api_url": "https://auth.onesystem.corp"
  }
}
```

### Q3: 如何确认使用了正确的 URL？

**A**: 执行 `one login` 时，输出会显示使用的 URL：

```
✓ OneAuth Web: http://localhost:8081  # 浏览器跳转使用此 URL
✓ OneAuth API: http://localhost:8080  # Native 登录使用此 URL
```

### Q4: 配置文件不存在怎么办？

**A**: CLI 会自动使用硬编码的默认值并创建配置文件。首次登录后会自动生成 `~/.one/config.json`。

---

## 迁移指南

### 从旧配置迁移

**旧配置**（单个 `oneauth_url`）:

```json
{
  "default": {
    "server": "http://localhost:8081",
    "oneauth_url": "http://localhost:8080"
  }
}
```

**新配置**（分离 Web 和 API）:

```json
{
  "default": {
    "server": "http://localhost:8090",
    "oneauth_url": "http://localhost:8081",
    "oneauth_api_url": "http://localhost:8080"
  }
}
```

**注意**:
- `server` 端口从 `8081` 改为 `8090`（OneSystem 默认端口）
- `oneauth_url` 端口从 `8080` 改为 `8081`（Web 前端端口）
- 新增 `oneauth_api_url` 为 `8080`（后端 API 端口）

---

## 技术细节

### OneAuth 端口分配（Docker 部署）

| 服务 | 容器内端口 | 宿主机端口 | 用途 |
|------|-----------|-----------|------|
| OneAuth API | 8080 | 8080 | 后端 API 服务 |
| OneAuth Web | 80 | 8081 | 前端静态资源 |

### Hydra 端口分配

| 服务 | 容器内端口 | 宿主机端口 | 用途 |
|------|-----------|-----------|------|
| Hydra Public | 4444 | 4444 | OAuth2 公开端点 |
| Hydra Admin | 4445 | 4445 | Hydra 管理 API（仅内网） |

### OAuth2 流程 URL 映射

| 步骤 | URL | 端口 | 说明 |
|------|-----|------|------|
| 1. 授权请求 | `GET /oauth2/auth` | 8081 | Web 前端，浏览器访问 |
| 2. 用户登录 | `POST /api/auth/login` | 8081 | Web 前端提交 |
| 3. 授权回调 | `GET http://localhost:8888/callback` | 8888 | CLI 本地 HTTP Server |
| 4. Token 交换 | `POST /oauth2/token` | 8081 | Web 前端代理 Hydra |

### Native 登录 URL 映射

| 步骤 | URL | 端口 | 说明 |
|------|-----|------|------|
| 1. Native 登录 | `POST /api/auth/login-native` | 8080 | API 后端，CLI 直接调用 |

---

## 相关文档

- [CLI Login 实现总结](./CLI_Login_Implementation_Summary.md)
- [CLI Login 使用指南](./CLI_Login_Usage.md)
- [OneSystem-OneAuth 架构](./OneSystem_OneAuth_Architecture.md)
- [OneAuth API 文档](../../../one-auth/docs/API_DOCUMENTATION.md)

---

**维护**: OneSystem Team
**最后更新**: 2026-01-07
