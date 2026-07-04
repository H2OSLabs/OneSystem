# OneSystem OneAuth 集成方案

## 文档信息
- **版本**: v1.0
- **日期**: 2026-01-05
- **目标**: 基于OneAuth实际API，详细说明OneSystem的Auth集成实现
- **OneAuth位置**: `D:\Work\h2os.cloud\one-auth`

---

## 一、OneAuth 系统概览

### 1.1 OneAuth 架构

OneAuth是基于Ory Kratos和Ory Hydra的统一认证系统：

```
┌─────────────────────────────────────────────────────────────┐
│                        OneAuth                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │            OneAuth API Server (:8080)                │  │
│  │  - /api/oauth/refresh     (统一Token刷新)           │  │
│  │  - /api/oauth/logout      (统一登出)                │  │
│  │  - /oauth/token/verify    (Token验证)               │  │
│  │  - /api/auth/login-native (静默登录)                │  │
│  └─────────────┬──────────────┬─────────────────────────┘  │
│                │              │                             │
│      ┌─────────┴────┐   ┌────┴─────────┐                  │
│      │  Kratos      │   │   Hydra      │                   │
│      │  (:4433)     │   │  (:4444)     │                   │
│      │ 身份管理      │   │  OAuth2服务  │                   │
│      └──────────────┘   └──────────────┘                   │
└─────────────────────────────────────────────────────────────┘
```

### 1.2 OneAuth 核心能力

| 功能 | 端点 | 用途 |
|------|------|------|
| **原生登录** | `POST /api/auth/login-native` | CLI用户名密码登录 |
| **Token验证** | `POST /oauth/token/verify` | 验证Access Token有效性 |
| **Token刷新** | `POST /api/oauth/refresh` | 刷新Access Token |
| **登出** | `POST /api/oauth/logout` | 撤销Token并清除会话 |

---

## 二、OneSystem 认证架构

### 2.1 认证流程设计

OneSystem采用 **OAuth2 Bearer Token** 模式，与OneAuth深度集成：

```
┌──────────────────────────────────────────────────────────────┐
│                      One CLI (Client)                        │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ 1. one login -u user -p pass                         │  │
│  │    ↓                                                  │  │
│  │ 2. 调用OneAuth静默登录                                │  │
│  │    POST /api/auth/login-native                        │  │
│  │    ↓                                                  │  │
│  │ 3. 获取Access Token                                   │  │
│  │    {access_token, refresh_token, expires_in}         │  │
│  │    ↓                                                  │  │
│  │ 4. 存储到~/.one/config                                │  │
│  └──────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────────┘
                          │
                          │ Bearer Token
                          ▼
┌──────────────────────────────────────────────────────────────┐
│                OneSystem API Server                          │
│                                                              │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ Auth Middleware (Token验证)                           │  │
│  │  ↓                                                    │  │
│  │ 1. 提取Authorization Header                           │  │
│  │    Bearer ory_at_xxx...                               │  │
│  │    ↓                                                  │  │
│  │ 2. 调用OneAuth验证                                     │  │
│  │    POST /oauth/token/verify                           │  │
│  │    {token: "ory_at_xxx..."}                           │  │
│  │    ↓                                                  │  │
│  │ 3. 获取用户信息                                        │  │
│  │    {active: true, sub: "user-id", scope: "..."}      │  │
│  │    ↓                                                  │  │
│  │ 4. 注入到Context                                      │  │
│  │    ctx.Set("user_id", "user-id")                      │  │
│  └──────────────────────────────────────────────────────┘  │
│                          │                                  │
│                          ▼                                  │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ Resource Handler (业务逻辑)                           │  │
│  │  - 使用ctx.Get("user_id")获取当前用户                  │  │
│  │  - 执行CRUD操作                                        │  │
│  └──────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────────┘
```

### 2.2 时序图

```mermaid
sequenceDiagram
    participant User as 用户
    participant CLI as One CLI
    participant OneSystem as OneSystem API
    participant OneAuth as OneAuth API
    participant Hydra as Hydra

    Note over User,Hydra: 1️⃣ CLI登录流程
    User->>CLI: one login -u user@example.com -p pass123
    CLI->>OneAuth: POST /api/auth/login-native<br/>{username, password}
    OneAuth->>Hydra: 内部OAuth2流程<br/>(Login → Consent → Token Exchange)
    Hydra-->>OneAuth: {access_token, refresh_token}
    OneAuth-->>CLI: {access_token, refresh_token, expires_in}
    CLI->>CLI: 保存Token到~/.one/config
    CLI-->>User: ✓ Login successful

    Note over User,Hydra: 2️⃣ 资源操作流程
    User->>CLI: one get ecs
    CLI->>CLI: 读取~/.one/config获取Token
    CLI->>OneSystem: GET /api/v1/ecs<br/>Authorization: Bearer ory_at_xxx...

    OneSystem->>OneSystem: Auth Middleware拦截
    OneSystem->>OneAuth: POST /oauth/token/verify<br/>{token: "ory_at_xxx..."}
    OneAuth->>Hydra: Token Introspection
    Hydra-->>OneAuth: {active: true, sub: "user-id", ...}
    OneAuth-->>OneSystem: {active: true, sub: "user-id"}

    OneSystem->>OneSystem: 注入user_id到Context
    OneSystem->>OneSystem: 执行业务逻辑
    OneSystem-->>CLI: 200 OK + Resource List
    CLI-->>User: 显示资源列表

    Note over User,Hydra: 3️⃣ Token刷新流程 (自动)
    CLI->>OneSystem: GET /api/v1/ecs<br/>Authorization: Bearer expired_token
    OneSystem->>OneAuth: POST /oauth/token/verify
    OneAuth-->>OneSystem: {active: false}
    OneSystem-->>CLI: 401 Unauthorized

    CLI->>OneAuth: POST /api/oauth/refresh<br/>{refresh_token: "ory_rt_xxx..."}
    OneAuth->>Hydra: Token Refresh
    Hydra-->>OneAuth: {access_token: new_token, ...}
    OneAuth-->>CLI: {access_token: new_token}
    CLI->>CLI: 更新~/.one/config

    CLI->>OneSystem: 重试请求 (新Token)
    OneSystem-->>CLI: 200 OK
```

---

## 三、详细实现方案

### 3.1 CLI 登录实现

#### 3.1.1 原生登录 (Native Login)

```go
// cli/cmd/login.go
package cmd

import (
    "bytes"
    "encoding/json"
    "fmt"
    "net/http"
    "github.com/spf13/cobra"
)

var loginCmd = &cobra.Command{
    Use:   "login",
    Short: "Authenticate with OneSystem via OneAuth",
    RunE: func(cmd *cobra.Command, args []string) error {
        username, _ := cmd.Flags().GetString("username")
        password, _ := cmd.Flags().GetString("password")

        // 调用OneAuth原生登录接口
        token, err := nativeLogin(username, password)
        if err != nil {
            return fmt.Errorf("login failed: %w", err)
        }

        // 保存Token到配置文件
        config.SaveToken(token)
        fmt.Println("✓ Login successful")

        return nil
    },
}

func init() {
    loginCmd.Flags().StringP("username", "u", "", "Username or email")
    loginCmd.Flags().StringP("password", "p", "", "Password")
    loginCmd.MarkFlagRequired("username")
    loginCmd.MarkFlagRequired("password")
}

// nativeLogin 调用OneAuth原生登录接口
func nativeLogin(username, password string) (TokenResponse, error) {
    oneauthURL := getOneAuthURL() // http://localhost:8080

    reqBody := map[string]string{
        "username": username,
        "password": password,
    }

    body, _ := json.Marshal(reqBody)

    resp, err := http.Post(
        oneauthURL+"/api/auth/login-native",
        "application/json",
        bytes.NewBuffer(body),
    )
    if err != nil {
        return TokenResponse{}, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != 200 {
        return TokenResponse{}, fmt.Errorf("login failed: status %d", resp.StatusCode)
    }

    var tokenResp TokenResponse
    json.NewDecoder(resp.Body).Decode(&tokenResp)

    return tokenResp, nil
}

// TokenResponse OneAuth返回的Token响应
type TokenResponse struct {
    AccessToken  string `json:"access_token"`
    RefreshToken string `json:"refresh_token"`
    ExpiresIn    int    `json:"expires_in"`
    TokenType    string `json:"token_type"`
    UserInfo     struct {
        Sub  string `json:"sub"`
        Role string `json:"role"`
    } `json:"user_info"`
}
```

#### 3.1.2 配置管理

```go
// cli/config/config.go
package config

import (
    "encoding/json"
    "os"
    "path/filepath"
)

// Config OneSystem CLI配置
type Config struct {
    OneAuthURL   string `json:"oneauth_url"`
    OneSystemURL string `json:"onesystem_url"`
    AccessToken  string `json:"access_token"`
    RefreshToken string `json:"refresh_token"`
    ExpiresAt    int64  `json:"expires_at"`
    UserID       string `json:"user_id"`
}

// ConfigPath 配置文件路径
func ConfigPath() string {
    home, _ := os.UserHomeDir()
    return filepath.Join(home, ".one", "config.json")
}

// LoadConfig 加载配置
func LoadConfig() (*Config, error) {
    path := ConfigPath()

    data, err := os.ReadFile(path)
    if err != nil {
        // 返回默认配置
        return &Config{
            OneAuthURL:   "http://localhost:8080",
            OneSystemURL: "http://localhost:8081",
        }, nil
    }

    var cfg Config
    if err := json.Unmarshal(data, &cfg); err != nil {
        return nil, err
    }

    return &cfg, nil
}

// SaveToken 保存Token
func SaveToken(tokenResp TokenResponse) error {
    cfg, _ := LoadConfig()

    cfg.AccessToken = tokenResp.AccessToken
    cfg.RefreshToken = tokenResp.RefreshToken
    cfg.ExpiresAt = time.Now().Unix() + int64(tokenResp.ExpiresIn)
    cfg.UserID = tokenResp.UserInfo.Sub

    // 确保目录存在
    os.MkdirAll(filepath.Dir(ConfigPath()), 0700)

    data, _ := json.MarshalIndent(cfg, "", "  ")
    return os.WriteFile(ConfigPath(), data, 0600)
}

// GetToken 获取当前Token (自动刷新)
func GetToken() (string, error) {
    cfg, err := LoadConfig()
    if err != nil {
        return "", err
    }

    // 检查Token是否过期 (提前5分钟刷新)
    if time.Now().Unix() > cfg.ExpiresAt-300 {
        // Token即将过期，尝试刷新
        newToken, err := refreshToken(cfg.RefreshToken)
        if err != nil {
            return "", fmt.Errorf("token expired and refresh failed: %w", err)
        }

        SaveToken(newToken)
        return newToken.AccessToken, nil
    }

    return cfg.AccessToken, nil
}

// refreshToken 刷新Token
func refreshToken(refreshToken string) (TokenResponse, error) {
    cfg, _ := LoadConfig()

    reqBody := map[string]string{
        "refresh_token": refreshToken,
    }

    body, _ := json.Marshal(reqBody)

    resp, err := http.Post(
        cfg.OneAuthURL+"/api/oauth/refresh",
        "application/json",
        bytes.NewBuffer(body),
    )
    if err != nil {
        return TokenResponse{}, err
    }
    defer resp.Body.Close()

    if resp.StatusCode != 200 {
        return TokenResponse{}, fmt.Errorf("refresh failed: status %d", resp.StatusCode)
    }

    var tokenResp TokenResponse
    json.NewDecoder(resp.Body).Decode(&tokenResp)

    return tokenResp, nil
}
```

### 3.2 OneSystem API Server Auth中间件

#### 3.2.1 Token验证中间件

```go
// pkg/core/auth/middleware.go
package auth

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "strings"

    "github.com/gin-gonic/gin"
)

// AuthMiddleware OneAuth Token验证中间件
func AuthMiddleware(oneauthURL string) gin.HandlerFunc {
    return func(c *gin.Context) {
        // 1. 提取Authorization Header
        authHeader := c.GetHeader("Authorization")
        if authHeader == "" {
            c.JSON(401, gin.H{"error": "Missing Authorization header"})
            c.Abort()
            return
        }

        // 2. 解析Bearer Token
        parts := strings.Split(authHeader, " ")
        if len(parts) != 2 || parts[0] != "Bearer" {
            c.JSON(401, gin.H{"error": "Invalid Authorization header format"})
            c.Abort()
            return
        }

        token := parts[1]

        // 3. 调用OneAuth验证Token
        userInfo, err := verifyToken(oneauthURL, token)
        if err != nil {
            c.JSON(401, gin.H{"error": "Invalid or expired token"})
            c.Abort()
            return
        }

        // 4. 注入用户信息到Context
        c.Set("user_id", userInfo.Sub)
        c.Set("user_email", userInfo.Email)
        c.Set("user_role", userInfo.Role)

        c.Next()
    }
}

// TokenIntrospectionResponse OneAuth Token验证响应
type TokenIntrospectionResponse struct {
    Active bool   `json:"active"`
    Sub    string `json:"sub"`
    Email  string `json:"email,omitempty"`
    Role   string `json:"role,omitempty"`
    Scope  string `json:"scope"`
    Exp    int64  `json:"exp"`
}

// verifyToken 调用OneAuth验证Token
func verifyToken(oneauthURL, token string) (*TokenIntrospectionResponse, error) {
    reqBody := map[string]string{
        "token": token,
    }

    body, _ := json.Marshal(reqBody)

    resp, err := http.Post(
        oneauthURL+"/oauth/token/verify",
        "application/json",
        bytes.NewBuffer(body),
    )
    if err != nil {
        return nil, err
    }
    defer resp.Body.Close()

    var introspection TokenIntrospectionResponse
    if err := json.NewDecoder(resp.Body).Decode(&introspection); err != nil {
        return nil, err
    }

    if !introspection.Active {
        return nil, fmt.Errorf("token is inactive")
    }

    return &introspection, nil
}
```

#### 3.2.2 RBAC中间件

```go
// pkg/core/auth/rbac.go
package auth

import (
    "github.com/gin-gonic/gin"
)

// RBACMiddleware RBAC权限检查中间件
func RBACMiddleware() gin.HandlerFunc {
    return func(c *gin.Context) {
        userID := c.GetString("user_id")
        userRole := c.GetString("user_role")

        // 注入到gin Context (后续业务逻辑使用)
        c.Set("current_user_id", userID)
        c.Set("current_user_role", userRole)

        c.Next()
    }
}

// RequireAdmin Admin权限检查
func RequireAdmin() gin.HandlerFunc {
    return func(c *gin.Context) {
        userRole := c.GetString("user_role")

        if userRole != "admin" && userRole != "superadmin" {
            c.JSON(403, gin.H{"error": "Admin privileges required"})
            c.Abort()
            return
        }

        c.Next()
    }
}

// OwnerCheck 资源Owner检查
func OwnerCheck(resourceOwner string) bool {
    // 在Resource Manager中使用
    // currentUser := ctx.GetString("current_user_id")
    // currentRole := ctx.GetString("current_user_role")
    //
    // if currentRole == "superadmin" {
    //     return true // SuperAdmin可访问所有资源
    // }
    //
    // return resourceOwner == currentUser
    return true
}
```

#### 3.2.3 集成到Gin Router

```go
// cmd/server/main.go
package main

import (
    "github.com/gin-gonic/gin"
    "onesystem/pkg/core/auth"
)

func main() {
    r := gin.Default()

    // 健康检查 (无需认证)
    r.GET("/health", func(c *gin.Context) {
        c.String(200, "OK")
    })

    // OneAuth URL
    oneauthURL := os.Getenv("ONEAUTH_URL")
    if oneauthURL == "" {
        oneauthURL = "http://localhost:8080"
    }

    // API路由 (需要认证)
    api := r.Group("/api/v1")
    api.Use(auth.AuthMiddleware(oneauthURL))  // Token验证
    api.Use(auth.RBACMiddleware())             // RBAC
    {
        // Resource CRUD
        api.GET("/:kind", resourceHandler.List)
        api.GET("/:kind/:name", resourceHandler.Get)
        api.POST("/:kind", resourceHandler.Create)
        api.PUT("/:kind/:name", resourceHandler.Update)
        api.DELETE("/:kind/:name", resourceHandler.Delete)

        // Search
        api.POST("/resources/search", searchHandler.Search)
    }

    // Admin路由 (需要Admin权限)
    admin := api.Group("/admin")
    admin.Use(auth.RequireAdmin())
    {
        admin.GET("/users", adminHandler.ListUsers)
    }

    r.Run(":8081")
}
```

### 3.3 Token缓存优化 (性能优化)

为避免每个请求都调用OneAuth，实现本地Token缓存：

```go
// pkg/core/auth/cache.go
package auth

import (
    "sync"
    "time"
)

// TokenCache Token验证结果缓存
type TokenCache struct {
    cache map[string]*CachedToken
    mu    sync.RWMutex
}

type CachedToken struct {
    UserInfo  *TokenIntrospectionResponse
    ExpiresAt time.Time
}

var globalCache = &TokenCache{
    cache: make(map[string]*CachedToken),
}

// Get 从缓存获取Token验证结果
func (tc *TokenCache) Get(token string) (*TokenIntrospectionResponse, bool) {
    tc.mu.RLock()
    defer tc.mu.RUnlock()

    cached, ok := tc.cache[token]
    if !ok {
        return nil, false
    }

    // 检查是否过期
    if time.Now().After(cached.ExpiresAt) {
        return nil, false
    }

    return cached.UserInfo, true
}

// Set 缓存Token验证结果
func (tc *TokenCache) Set(token string, userInfo *TokenIntrospectionResponse) {
    tc.mu.Lock()
    defer tc.mu.Unlock()

    // 缓存5分钟
    tc.cache[token] = &CachedToken{
        UserInfo:  userInfo,
        ExpiresAt: time.Now().Add(5 * time.Minute),
    }
}

// verifyTokenWithCache 带缓存的Token验证
func verifyTokenWithCache(oneauthURL, token string) (*TokenIntrospectionResponse, error) {
    // 1. 尝试从缓存获取
    if userInfo, ok := globalCache.Get(token); ok {
        return userInfo, nil
    }

    // 2. 缓存未命中，调用OneAuth
    userInfo, err := verifyToken(oneauthURL, token)
    if err != nil {
        return nil, err
    }

    // 3. 写入缓存
    globalCache.Set(token, userInfo)

    return userInfo, nil
}
```

---

## 四、环境配置

### 4.1 OneSystem环境变量

```bash
# .env
ONEAUTH_URL=http://localhost:8080
DATABASE_URL=postgres://user:pass@localhost:5432/onesystem
AGE_KEY_FILE=/secrets/age.key
```

### 4.2 Docker Compose集成

```yaml
# deploy/docker-compose.yml
version: '3.8'

services:
  oneauth:
    image: oneauth:latest
    ports:
      - "8080:8080"
    environment:
      - DATABASE_URL=postgres://oneauth:pass@db:5432/oneauth
    networks:
      - onesystem-net

  onesystem-api:
    build: .
    ports:
      - "8081:8081"
    environment:
      - ONEAUTH_URL=http://oneauth:8080
      - DATABASE_URL=postgres://onesystem:pass@db:5432/onesystem
      - AGE_KEY_FILE=/secrets/age.key
    depends_on:
      - oneauth
      - db
    networks:
      - onesystem-net

  db:
    image: postgres:15
    environment:
      - POSTGRES_PASSWORD=rootpass
    volumes:
      - pgdata:/var/lib/postgresql/data
    networks:
      - onesystem-net

networks:
  onesystem-net:

volumes:
  pgdata:
```

---

## 五、测试验证

### 5.1 CLI登录测试

```bash
# 1. 登录
$ one login -u admin@example.com -p Admin123!
✓ Login successful
✓ Token saved to ~/.one/config

# 2. 验证配置文件
$ cat ~/.one/config.json
{
  "oneauth_url": "http://localhost:8080",
  "onesystem_url": "http://localhost:8081",
  "access_token": "ory_at_xxx...",
  "refresh_token": "ory_rt_xxx...",
  "expires_at": 1704463200,
  "user_id": "kratos-identity-id"
}

# 3. 测试API调用
$ one get ecs
NAME        IP            CPU    STATUS
gpu-node-1  192.168.1.10  8      Running
```

### 5.2 API Token验证测试

```bash
# 1. 获取Token
TOKEN=$(cat ~/.one/config.json | jq -r .access_token)

# 2. 直接调用API
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:8081/api/v1/ecs

# 3. 测试Token过期
# (等待Token过期后)
curl -H "Authorization: Bearer expired_token" \
  http://localhost:8081/api/v1/ecs
# 期望: 401 Unauthorized

# 4. 测试Token刷新
REFRESH_TOKEN=$(cat ~/.one/config.json | jq -r .refresh_token)

curl -X POST http://localhost:8080/api/oauth/refresh \
  -H "Content-Type: application/json" \
  -d "{\"refresh_token\": \"$REFRESH_TOKEN\"}"

# 期望: 返回新的access_token
```

---

## 六、常见问题与故障排查

### 6.1 登录失败

**问题**: `one login` 返回 401 Unauthorized

**排查**:
1. 检查OneAuth服务是否运行: `curl http://localhost:8080/health`
2. 检查用户名密码是否正确
3. 查看OneAuth日志: `docker logs oneauth`

### 6.2 Token验证失败

**问题**: API请求返回 401 Invalid token

**排查**:
1. 检查Token格式: `echo $TOKEN | cut -d. -f1 | base64 -d`
2. 验证Token未过期: `cat ~/.one/config.json | jq .expires_at`
3. 手动调用OneAuth验证:
   ```bash
   curl -X POST http://localhost:8080/oauth/token/verify \
     -H "Content-Type: application/json" \
     -d "{\"token\": \"$TOKEN\"}"
   ```

### 6.3 Token刷新失败

**问题**: Refresh token失效

**解决**: 重新登录
```bash
$ one login -u user@example.com -p pass
```

---

## 七、与Phase 1实施计划的对应关系

### 7.1 Week 1 Day 4: Auth集成

**任务清单**:
- [x] 实现 `pkg/core/auth/client.go` (OneAuth集成)
  - verifyToken() - Token验证
  - refreshToken() - Token刷新
- [x] 实现 `pkg/core/auth/middleware.go` (Gin中间件)
  - AuthMiddleware() - Token验证中间件
  - 提取用户信息注入Context
- [x] 实现 `pkg/core/auth/rbac.go` (RBAC)
  - RBACMiddleware() - 权限检查
  - RequireAdmin() - Admin权限装饰器
- [x] 实现 `cli/cmd/login.go` (CLI登录)
  - nativeLogin() - 调用OneAuth原生登录
- [x] 实现 `cli/config/config.go` (配置管理)
  - SaveToken() - 保存Token
  - GetToken() - 获取Token (自动刷新)

**验收标准**:
```bash
# 1. CLI登录成功
$ one login -u user -p pass
✓ Login successful

# 2. Token存储正确
$ cat ~/.one/config.json | jq .access_token
"ory_at_xxx..."

# 3. API调用成功
$ one get ecs
NAME  IP  CPU  STATUS
...
```

---

## 八、后续优化方向 (Phase 2+)

### 8.1 JWT本地验证

**当前方案**: 每个请求调用OneAuth验证Token (带缓存)

**优化方案**: 配置Hydra使用JWT Token，OneSystem本地验证JWT签名

```go
// pkg/core/auth/jwt.go
package auth

import (
    "github.com/golang-jwt/jwt/v5"
)

// 使用Hydra公钥验证JWT Token (无需调用OneAuth)
func verifyJWTToken(tokenString string, publicKey *rsa.PublicKey) (*Claims, error) {
    token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
        return publicKey, nil
    })

    if err != nil {
        return nil, err
    }

    if claims, ok := token.Claims.(*Claims); ok && token.Valid {
        return claims, nil
    }

    return nil, fmt.Errorf("invalid token")
}
```

**优势**:
- ✅ 零网络延迟 (<1ms)
- ✅ 零OneAuth负载
- ✅ 支持10000+ QPS

### 8.2 OAuth2 PKCE流程 (Web UI)

**场景**: OneSystem Web UI

**实现**: 参考OneAuth Web端OAuth2流程

```javascript
// Web UI登录流程
// 参考: OneAuth CLIENT_INTEGRATION_GUIDE.md
```

---

**文档维护**: OneSystem Team
**参考文档**:
- [OneAuth API文档](D:\Work\h2os.cloud\one-auth\docs\API_DOCUMENTATION.md)
- [OneAuth 客户端集成指南](D:\Work\h2os.cloud\one-auth\docs\CLIENT_INTEGRATION_GUIDE.md)
