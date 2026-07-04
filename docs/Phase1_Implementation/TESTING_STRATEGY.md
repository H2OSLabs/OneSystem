# OneSystem 自动化测试方案

**版本**: v1.0
**日期**: 2026-01-06
**状态**: 设计完成，待实施

---

## 目录

1. [测试策略概述](#测试策略概述)
2. [测试层级](#测试层级)
3. [测试工具链](#测试工具链)
4. [单元测试方案](#单元测试方案)
5. [集成测试方案](#集成测试方案)
6. [端到端测试方案](#端到端测试方案)
7. [性能测试方案](#性能测试方案)
8. [CI/CD集成](#cicd集成)
9. [测试数据管理](#测试数据管理)
10. [测试覆盖率目标](#测试覆盖率目标)

---

## 测试策略概述

### 测试金字塔

```
        /\
       /E2E\        端到端测试（10%）- 完整用户场景
      /------\
     /  集成  \      集成测试（30%）- API + 数据库
    /----------\
   /   单元测试  \   单元测试（60%）- 核心业务逻辑
  /--------------\
```

### 测试原则

1. **快速反馈** - 单元测试 < 100ms，集成测试 < 5s
2. **独立性** - 每个测试相互独立，可并行运行
3. **可重复** - 测试结果稳定，不受环境影响
4. **可维护** - 测试代码清晰，易于理解和修改
5. **自动化** - CI/CD自动运行，开发本地可快速执行

---

## 测试层级

### 1. 单元测试 (Unit Tests) - 60%

**目标**: 测试单个函数/方法的逻辑正确性

**范围**:
- OneQL解析器
- Secret Manager（加密/解密）
- 认证Token处理
- 数据模型转换
- 工具函数

**特点**:
- 无外部依赖（数据库、HTTP）
- 使用Mock/Stub
- 运行速度快（< 100ms）
- 覆盖率目标：80%+

### 2. 集成测试 (Integration Tests) - 30%

**目标**: 测试模块间交互和数据库操作

**范围**:
- API Handler + Repository
- Repository + Database
- Auth中间件 + OneAuth客户端
- CLI + API Server

**特点**:
- 使用测试数据库
- 真实HTTP调用
- 事务回滚清理
- 覆盖率目标：70%+

### 3. 端到端测试 (E2E Tests) - 10%

**目标**: 测试完整用户场景

**范围**:
- 用户登录 → 创建资源 → 查询 → 删除
- CLI完整工作流
- Secret加密存储流程

**特点**:
- 完整环境（数据库、OneAuth）
- 真实用户操作
- 较慢但高价值
- 覆盖率目标：关键场景100%

---

## 测试工具链

### Go测试框架

| 工具 | 用途 | 版本 |
|------|------|------|
| **testing** | Go标准测试库 | stdlib |
| **testify** | 断言和Mock | latest |
| **go-sqlmock** | 数据库Mock | latest |
| **httptest** | HTTP测试 | stdlib |
| **gomock** | 接口Mock生成 | latest |

### 安装测试依赖

```bash
# 测试框架
go get github.com/stretchr/testify/assert
go get github.com/stretchr/testify/mock
go get github.com/stretchr/testify/suite

# 数据库Mock
go get github.com/DATA-DOG/go-sqlmock

# Mock生成工具
go install github.com/golang/mock/mockgen@latest

# 测试覆盖率工具
go install github.com/axw/gocov/gocov@latest
go install github.com/matm/gocov-html@latest
```

---

## 单元测试方案

### 目录结构

```
pkg/
├── oneql/
│   ├── parser.go
│   └── parser_test.go          ✅ 已完成
├── secret/
│   ├── manager.go
│   └── manager_test.go         🚧 待实现
├── auth/
│   ├── client.go
│   └── client_test.go          🚧 待实现
├── cli/
│   ├── config.go
│   └── config_test.go          🚧 待实现
└── models/
    ├── resource.go
    └── resource_test.go        🚧 待实现
```

### 1. OneQL解析器测试 ✅

**文件**: `pkg/oneql/parser_test.go`

**测试用例**:
```go
func TestParser_Parse(t *testing.T) {
    tests := []struct {
        name    string
        query   string
        want    *Query
        wantErr bool
    }{
        {
            name:  "simple owner filter",
            query: "owner:me",
            want: &Query{
                Filters: map[string]string{"owner": "me"},
            },
        },
        // ... 更多测试用例
    }
}
```

**覆盖场景**:
- ✅ 简单过滤（owner:john）
- ✅ 标签过滤（label.env:prod）
- ✅ Spec过滤（spec.cpu>4）
- ✅ 比较运算符（>, >=, <, <=, !=）
- ✅ 字段选择（--fields）
- ✅ 组合查询
- ✅ 空查询
- ✅ 非法格式

**运行**:
```bash
go test ./pkg/oneql/... -v -cover
```

### 2. Secret Manager测试 🚧

**文件**: `pkg/secret/manager_test.go`

**测试用例**:

```go
package secret

import (
    "testing"
    "github.com/stretchr/testify/assert"
)

func TestManager_Encrypt_Decrypt(t *testing.T) {
    // 生成测试密钥对
    publicKey, privateKey, err := GenerateKeyPair()
    assert.NoError(t, err)

    manager, err := NewManager(publicKey, privateKey)
    assert.NoError(t, err)

    tests := []struct {
        name      string
        plaintext string
    }{
        {"simple password", "my-password"},
        {"empty string", ""},
        {"long text", strings.Repeat("a", 1000)},
        {"special chars", "p@ssw0rd!#$%"},
        {"unicode", "密码🔐"},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // 加密
            encrypted, err := manager.Encrypt(tt.plaintext)
            assert.NoError(t, err)
            assert.Contains(t, encrypted, "ENC[AGE,")

            // 解密
            decrypted, err := manager.Decrypt(encrypted)
            assert.NoError(t, err)
            assert.Equal(t, tt.plaintext, decrypted)
        })
    }
}

func TestManager_EncryptMap(t *testing.T) {
    publicKey, privateKey, _ := GenerateKeyPair()
    manager, _ := NewManager(publicKey, privateKey)

    data := map[string]string{
        "username": "admin",
        "password": "secret123",
        "api_key":  "sk-1234567890",
    }

    // 批量加密
    encrypted, err := manager.EncryptMap(data)
    assert.NoError(t, err)
    assert.Len(t, encrypted, 3)

    // 批量解密
    decrypted, err := manager.DecryptMap(encrypted)
    assert.NoError(t, err)
    assert.Equal(t, data, decrypted)
}

func TestNoOpManager(t *testing.T) {
    manager := NewNoOpManager()

    plaintext := "test-password"
    encrypted, err := manager.Encrypt(plaintext)
    assert.NoError(t, err)
    assert.Contains(t, encrypted, "ENC[NOOP,")

    decrypted, err := manager.Decrypt(encrypted)
    assert.NoError(t, err)
    assert.Equal(t, plaintext, decrypted)
}
```

**覆盖场景**:
- 加密/解密基本流程
- 空字符串处理
- 特殊字符和Unicode
- Map批量操作
- NoOp Manager（测试模式）
- 错误处理（非法密文）

**文件**: `pkg/secret/manager_test.go`

### 3. 认证客户端测试 🚧

**文件**: `pkg/auth/client_test.go`

**测试用例**:

```go
package auth

import (
    "net/http"
    "net/http/httptest"
    "testing"
    "github.com/stretchr/testify/assert"
)

func TestClient_NativeLogin(t *testing.T) {
    // Mock OneAuth服务器
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        assert.Equal(t, "/api/auth/login-native", r.URL.Path)
        assert.Equal(t, "POST", r.Method)

        w.WriteHeader(http.StatusOK)
        w.Write([]byte(`{
            "access_token": "token123",
            "refresh_token": "refresh456",
            "expires_in": 3600
        }`))
    }))
    defer server.Close()

    client := NewClient(server.URL)
    resp, err := client.NativeLogin("admin", "password")

    assert.NoError(t, err)
    assert.Equal(t, "token123", resp.AccessToken)
    assert.Equal(t, "refresh456", resp.RefreshToken)
    assert.Equal(t, 3600, resp.ExpiresIn)
}

func TestClient_VerifyToken_WithCache(t *testing.T) {
    callCount := 0
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        callCount++
        w.WriteHeader(http.StatusOK)
        w.Write([]byte(`{
            "active": true,
            "user_info": {
                "sub": "user123",
                "username": "admin"
            }
        }`))
    }))
    defer server.Close()

    client := NewClient(server.URL)

    // 第一次调用
    userInfo1, err := client.VerifyToken("token123")
    assert.NoError(t, err)
    assert.Equal(t, "user123", userInfo1.Sub)
    assert.Equal(t, 1, callCount)

    // 第二次调用（应使用缓存）
    userInfo2, err := client.VerifyToken("token123")
    assert.NoError(t, err)
    assert.Equal(t, "user123", userInfo2.Sub)
    assert.Equal(t, 1, callCount, "应使用缓存，不应增加调用次数")
}
```

**覆盖场景**:
- 原生登录成功/失败
- Token验证
- Token缓存机制
- Token刷新
- 网络错误处理
- 非法响应处理

### 4. CLI配置测试 🚧

**文件**: `pkg/cli/config_test.go`

**测试用例**:

```go
package cli

import (
    "os"
    "path/filepath"
    "testing"
    "github.com/stretchr/testify/assert"
)

func TestConfig_SaveAndLoad(t *testing.T) {
    // 使用临时目录
    tmpDir := t.TempDir()
    configPath := filepath.Join(tmpDir, ".one", "config.json")

    // 保存配置
    config := &Config{
        CurrentContext: "test",
        Contexts: map[string]Context{
            "test": {
                Server:      "http://localhost:8080",
                AccessToken: "token123",
                User:        "admin",
            },
        },
    }

    err := SaveConfig(config)
    assert.NoError(t, err)

    // 加载配置
    loaded, err := LoadConfig()
    assert.NoError(t, err)
    assert.Equal(t, config.CurrentContext, loaded.CurrentContext)
    assert.Equal(t, config.Contexts["test"], loaded.Contexts["test"])
}

func TestConfig_GetCurrentContext(t *testing.T) {
    config := &Config{
        CurrentContext: "prod",
        Contexts: map[string]Context{
            "prod": {Server: "https://api.prod.com"},
        },
    }

    ctx, err := config.GetCurrentContext()
    assert.NoError(t, err)
    assert.Equal(t, "https://api.prod.com", ctx.Server)
}

func TestConfig_SetContext(t *testing.T) {
    config := &Config{
        Contexts: make(map[string]Context),
    }

    config.SetContext("dev", Context{
        Server: "http://localhost:8080",
        User:   "admin",
    })

    assert.Equal(t, "dev", config.CurrentContext)
    assert.Contains(t, config.Contexts, "dev")
}
```

**覆盖场景**:
- 配置保存/加载
- Context切换
- 多Context管理
- 文件权限（0600）
- 不存在的配置文件
- 损坏的配置文件

---

## 集成测试方案

### 目录结构

```
tests/
├── integration/
│   ├── api_test.go             🚧 API集成测试
│   ├── repository_test.go      🚧 Repository测试
│   ├── auth_middleware_test.go 🚧 认证中间件测试
│   └── cli_integration_test.go 🚧 CLI集成测试
└── fixtures/
    ├── resources.json          测试数据
    └── secrets.json            测试密钥
```

### 1. API集成测试 🚧

**文件**: `tests/integration/api_test.go`

**测试框架**:

```go
package integration

import (
    "testing"
    "net/http/httptest"
    "github.com/stretchr/testify/suite"
    "github.com/h2os/onesystem/pkg/db"
    "github.com/h2os/onesystem/pkg/handlers"
)

type APITestSuite struct {
    suite.Suite
    server *httptest.Server
    dbConn *gorm.DB
}

func (suite *APITestSuite) SetupSuite() {
    // 连接测试数据库
    testDB, err := db.InitTestDB()
    suite.Require().NoError(err)
    suite.dbConn = testDB

    // 运行迁移
    err = db.AutoMigrate()
    suite.Require().NoError(err)

    // 初始化Handler
    repo := db.NewResourceRepository(suite.dbConn)
    handler := handlers.NewResourceHandler(repo)

    // 创建测试服务器
    router := setupTestRouter(handler)
    suite.server = httptest.NewServer(router)
}

func (suite *APITestSuite) TearDownSuite() {
    suite.server.Close()
    db.CloseTestDB(suite.dbConn)
}

func (suite *APITestSuite) SetupTest() {
    // 每个测试前清空数据库
    suite.dbConn.Exec("TRUNCATE TABLE resources")
}

func (suite *APITestSuite) TestCreateResource() {
    // 测试创建ECS资源
    resource := map[string]interface{}{
        "apiVersion": "v1",
        "kind":       "ECS",
        "metadata": map[string]interface{}{
            "name":  "test-ecs",
            "owner": "admin",
        },
        "spec": map[string]interface{}{
            "provider": "aws",
            "region":   "us-west-2",
        },
    }

    resp := suite.PostJSON("/api/v1/ECS", resource)
    suite.Equal(201, resp.StatusCode)

    var result map[string]interface{}
    suite.NoError(json.NewDecoder(resp.Body).Decode(&result))
    suite.Equal("test-ecs", result["metadata"].(map[string]interface{})["name"])
}

func (suite *APITestSuite) TestGetResource() {
    // 先创建资源
    suite.createTestResource("test-ecs")

    // 获取资源
    resp := suite.Get("/api/v1/ECS/test-ecs")
    suite.Equal(200, resp.StatusCode)
}

func (suite *APITestSuite) TestSearchWithOneQL() {
    // 创建多个测试资源
    suite.createTestResource("ecs-1", map[string]string{"env": "prod"})
    suite.createTestResource("ecs-2", map[string]string{"env": "dev"})

    // OneQL查询
    req := map[string]interface{}{
        "kind": "ECS",
        "q":    "label.env:prod",
        "page": 1,
        "size": 10,
    }

    resp := suite.PostJSON("/api/v1/resources/search", req)
    suite.Equal(200, resp.StatusCode)

    var result map[string]interface{}
    suite.NoError(json.NewDecoder(resp.Body).Decode(&result))
    suite.Equal(1, int(result["total"].(float64)))
}

func TestAPITestSuite(t *testing.T) {
    suite.Run(t, new(APITestSuite))
}
```

**覆盖场景**:
- 资源CRUD完整流程
- OneQL查询（各种过滤条件）
- 分页功能
- 错误处理（404、409、400）
- 并发创建资源
- 大批量数据查询

### 2. 认证中间件集成测试 🚧

**文件**: `tests/integration/auth_middleware_test.go`

**测试用例**:

```go
func TestAuthMiddleware_RequireAuth(t *testing.T) {
    // Mock OneAuth服务器
    mockOneAuth := setupMockOneAuth(t)
    defer mockOneAuth.Close()

    authClient := auth.NewClient(mockOneAuth.URL)
    middleware := middleware.NewAuthMiddleware(authClient)

    // 创建测试路由
    router := gin.New()
    router.GET("/protected", middleware.RequireAuth(), func(c *gin.Context) {
        user, _ := c.Get("user")
        c.JSON(200, gin.H{"user": user})
    })

    // 测试：无Token - 应返回401
    req := httptest.NewRequest("GET", "/protected", nil)
    w := httptest.NewRecorder()
    router.ServeHTTP(w, req)
    assert.Equal(t, 401, w.Code)

    // 测试：有效Token - 应返回200
    req = httptest.NewRequest("GET", "/protected", nil)
    req.Header.Set("Authorization", "Bearer valid-token")
    w = httptest.NewRecorder()
    router.ServeHTTP(w, req)
    assert.Equal(t, 200, w.Code)
}
```

**覆盖场景**:
- 无Token访问保护资源
- 过期Token
- 非法Token格式
- Token缓存命中
- 角色权限检查
- 资源所有权检查

### 3. Repository集成测试 🚧

**文件**: `tests/integration/repository_test.go`

**测试用例**:

```go
func TestRepository_CRUD(t *testing.T) {
    db := setupTestDB(t)
    defer cleanupTestDB(db)

    repo := db.NewResourceRepository(db)

    // Create
    resource := &models.Resource{
        Kind: "ECS",
        Metadata: models.JSONB{
            "name":  "test-ecs",
            "owner": "admin",
        },
        Spec: models.JSONB{
            "provider": "aws",
        },
    }

    err := repo.Create(resource)
    assert.NoError(t, err)
    assert.NotEmpty(t, resource.ID)

    // Read
    found, err := repo.GetByKindAndName("ECS", "test-ecs")
    assert.NoError(t, err)
    assert.Equal(t, resource.ID, found.ID)

    // Update
    found.Spec["region"] = "us-west-2"
    err = repo.Update(found)
    assert.NoError(t, err)

    // Delete
    err = repo.Delete("ECS", "test-ecs")
    assert.NoError(t, err)

    // Verify deleted
    _, err = repo.GetByKindAndName("ECS", "test-ecs")
    assert.Error(t, err)
}
```

**覆盖场景**:
- CRUD基本操作
- JSONB索引查询
- 复杂过滤条件
- 分页和排序
- 事务处理
- 并发写入

---

## 端到端测试方案

### 1. 用户场景测试 🚧

**文件**: `tests/e2e/user_workflow_test.go`

**完整场景**:

```go
func TestE2E_UserWorkflow(t *testing.T) {
    // 场景：用户从登录到管理资源的完整流程

    // Step 1: 用户登录
    loginCmd := exec.Command("./bin/one", "login",
        "-u", "admin",
        "-p", "password",
        "-s", "http://localhost:8080")
    err := loginCmd.Run()
    require.NoError(t, err)

    // Step 2: 创建ECS资源
    applyCmd := exec.Command("./bin/one", "apply",
        "-f", "tests/fixtures/ecs-test.yaml")
    output, err := applyCmd.CombinedOutput()
    require.NoError(t, err)
    assert.Contains(t, string(output), "Created ECS/test-ecs")

    // Step 3: 查询资源
    getCmd := exec.Command("./bin/one", "get", "ECS", "test-ecs")
    output, err = getCmd.CombinedOutput()
    require.NoError(t, err)
    assert.Contains(t, string(output), "test-ecs")

    // Step 4: 使用OneQL查询
    queryCmd := exec.Command("./bin/one", "get", "ECS",
        "-q", "owner:admin")
    output, err = queryCmd.CombinedOutput()
    require.NoError(t, err)
    assert.Contains(t, string(output), "test-ecs")

    // Step 5: 删除资源
    deleteCmd := exec.Command("./bin/one", "delete", "ECS", "test-ecs")
    err = deleteCmd.Run()
    require.NoError(t, err)

    // Step 6: 验证已删除
    getCmd = exec.Command("./bin/one", "get", "ECS", "test-ecs")
    err = getCmd.Run()
    assert.Error(t, err, "资源应已被删除")
}
```

### 2. Secret管理场景测试 🚧

**测试场景**:

```go
func TestE2E_SecretManagement(t *testing.T) {
    // 场景：创建Secret，在资源中引用，验证加密存储

    // Step 1: 创建Secret资源
    secret := `
apiVersion: v1
kind: Secret
metadata:
  name: db-password
stringData:
  username: admin
  password: super-secret-123
`
    applySecret(t, secret)

    // Step 2: 验证Secret已加密存储
    stored := getResourceFromDB(t, "Secret", "db-password")
    assert.Contains(t, stored.Data["password"], "ENC[AGE,")

    // Step 3: 创建引用Secret的Service
    service := `
apiVersion: v1
kind: Service
metadata:
  name: web-app
spec:
  env:
    - name: DB_PASSWORD
      valueFrom:
        secretKeyRef:
          name: db-password
          key: password
`
    applyService(t, service)

    // Step 4: 验证Secret引用正确
    // (这里需要Driver实现才能完整测试)
}
```

---

## 性能测试方案

### 1. 基准测试 (Benchmarks)

**文件**: `pkg/oneql/parser_bench_test.go`

```go
func BenchmarkParser_Parse(b *testing.B) {
    parser := NewParser()
    query := "owner:john label.env:prod spec.cpu>4"

    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        parser.Parse(query)
    }
}

func BenchmarkRepository_List(b *testing.B) {
    db := setupBenchDB(b)
    repo := db.NewResourceRepository(db)

    // 插入1000条测试数据
    insertTestData(repo, 1000)

    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        repo.List("ECS", nil, 1, 20)
    }
}
```

**运行**:
```bash
go test -bench=. -benchmem ./...
```

### 2. 负载测试

**工具**: `hey` 或 `k6`

**测试脚本**: `tests/load/load_test.js`

```javascript
import http from 'k6/http';
import { check, sleep } from 'k6';

export let options = {
    stages: [
        { duration: '30s', target: 20 },  // 30秒内增加到20用户
        { duration: '1m', target: 20 },   // 保持20用户1分钟
        { duration: '30s', target: 0 },   // 30秒降到0
    ],
    thresholds: {
        http_req_duration: ['p(95)<500'], // 95%请求<500ms
        http_req_failed: ['rate<0.01'],   // 错误率<1%
    },
};

export default function() {
    // 创建资源
    let createRes = http.post('http://localhost:8080/api/v1/ECS', JSON.stringify({
        apiVersion: 'v1',
        kind: 'ECS',
        metadata: { name: `ecs-${__VU}-${__ITER}` },
        spec: { provider: 'aws' },
    }), {
        headers: { 'Content-Type': 'application/json' },
    });

    check(createRes, {
        'create status is 201': (r) => r.status === 201,
    });

    sleep(1);

    // 查询资源
    let getRes = http.get('http://localhost:8080/api/v1/ECS');
    check(getRes, {
        'list status is 200': (r) => r.status === 200,
    });
}
```

**运行**:
```bash
k6 run tests/load/load_test.js
```

---

## CI/CD集成

### GitHub Actions配置

**文件**: `.github/workflows/test.yml`

```yaml
name: Tests

on:
  push:
    branches: [ main, develop ]
  pull_request:
    branches: [ main ]

jobs:
  test:
    name: Unit & Integration Tests
    runs-on: ubuntu-latest

    services:
      postgres:
        image: postgres:15
        env:
          POSTGRES_USER: onesystem
          POSTGRES_PASSWORD: test123
          POSTGRES_DB: onesystem_test
        options: >-
          --health-cmd pg_isready
          --health-interval 10s
          --health-timeout 5s
          --health-retries 5
        ports:
          - 5432:5432

    steps:
      - uses: actions/checkout@v3

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'

      - name: Install dependencies
        run: go mod download

      - name: Run unit tests
        run: |
          go test -v -race -coverprofile=coverage.out ./pkg/...
          go tool cover -func=coverage.out

      - name: Run integration tests
        env:
          DB_HOST: localhost
          DB_PORT: 5432
          DB_USER: onesystem
          DB_PASSWORD: test123
          DB_NAME: onesystem_test
        run: go test -v ./tests/integration/...

      - name: Upload coverage to Codecov
        uses: codecov/codecov-action@v3
        with:
          file: ./coverage.out
          flags: unittests
          name: codecov-umbrella

  e2e:
    name: E2E Tests
    runs-on: ubuntu-latest
    needs: test

    steps:
      - uses: actions/checkout@v3

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'

      - name: Build binaries
        run: make all

      - name: Start services
        run: docker-compose up -d

      - name: Run E2E tests
        run: go test -v ./tests/e2e/...

      - name: Stop services
        run: docker-compose down

  lint:
    name: Lint
    runs-on: ubuntu-latest

    steps:
      - uses: actions/checkout@v3

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: '1.21'

      - name: golangci-lint
        uses: golangci/golangci-lint-action@v3
        with:
          version: latest
```

---

## 测试数据管理

### Fixtures管理

**目录结构**:
```
tests/fixtures/
├── resources/
│   ├── ecs.json
│   ├── service.json
│   └── secret.json
├── users/
│   └── test-users.json
└── helpers.go
```

**Helper函数**:

```go
// tests/fixtures/helpers.go
package fixtures

import (
    "encoding/json"
    "os"
)

func LoadResource(t *testing.T, filename string) map[string]interface{} {
    data, err := os.ReadFile(filepath.Join("tests/fixtures/resources", filename))
    require.NoError(t, err)

    var resource map[string]interface{}
    err = json.Unmarshal(data, &resource)
    require.NoError(t, err)

    return resource
}

func CreateTestDB(t *testing.T) *gorm.DB {
    // 创建测试数据库连接
    // 返回隔离的测试数据库
}

func CleanupTestDB(t *testing.T, db *gorm.DB) {
    // 清理测试数据库
}
```

---

## 测试覆盖率目标

### 目标设定

| 层级 | 覆盖率目标 | 当前状态 |
|------|-----------|---------|
| **总体** | 70%+ | 🚧 ~5% |
| **核心业务逻辑** | 80%+ | 🚧 ~10% |
| **API Handlers** | 70%+ | 🚧 0% |
| **Repository** | 80%+ | 🚧 0% |
| **OneQL解析器** | 90%+ | ✅ 100% |
| **Secret Manager** | 80%+ | 🚧 0% |
| **Auth客户端** | 70%+ | 🚧 0% |
| **CLI** | 60%+ | 🚧 0% |

### 覆盖率报告

**生成报告**:
```bash
# 生成覆盖率报告
go test -coverprofile=coverage.out ./...

# HTML报告
go tool cover -html=coverage.out -o coverage.html

# 命令行查看
go tool cover -func=coverage.out

# 上传到Codecov
bash <(curl -s https://codecov.io/bash)
```

---

## 实施计划

### Phase 1: 单元测试 (Week 2, Day 10)

**优先级**: 高

- [x] OneQL解析器测试（已完成）
- [ ] Secret Manager测试
- [ ] Auth客户端测试
- [ ] CLI配置测试
- [ ] Models测试

**预计工时**: 0.5天

### Phase 2: 集成测试 (Week 3, Day 1-2)

**优先级**: 高

- [ ] API集成测试
- [ ] Repository测试
- [ ] 认证中间件测试

**预计工时**: 1天

### Phase 3: E2E测试 (Week 3, Day 3)

**优先级**: 中

- [ ] 用户工作流测试
- [ ] CLI集成测试
- [ ] Secret管理场景测试

**预计工时**: 0.5天

### Phase 4: CI/CD集成 (Week 3, Day 4)

**优先级**: 中

- [ ] GitHub Actions配置
- [ ] 覆盖率报告集成
- [ ] 自动化测试流程

**预计工时**: 0.5天

---

## 测试最佳实践

### 1. 测试命名规范

```go
// 格式: Test<StructName>_<MethodName>_<Scenario>
func TestParser_Parse_SimpleFilter(t *testing.T) {}
func TestManager_Encrypt_EmptyString(t *testing.T) {}
func TestClient_VerifyToken_InvalidToken(t *testing.T) {}
```

### 2. 表驱动测试

```go
tests := []struct {
    name    string
    input   string
    want    string
    wantErr bool
}{
    {"valid input", "test", "TEST", false},
    {"empty input", "", "", true},
}

for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        got, err := Process(tt.input)
        if tt.wantErr {
            assert.Error(t, err)
        } else {
            assert.NoError(t, err)
            assert.Equal(t, tt.want, got)
        }
    })
}
```

### 3. Mock使用原则

- 仅Mock外部依赖（HTTP、数据库、文件系统）
- 不Mock被测试的模块
- 使用接口Mock，而非具体实现

### 4. 测试隔离

- 每个测试独立运行
- 使用`SetupTest`和`TearDownTest`
- 避免全局状态
- 使用测试数据库

---

## 附录

### A. 测试工具安装

```bash
# 安装所有测试依赖
go get github.com/stretchr/testify/assert
go get github.com/stretchr/testify/mock
go get github.com/stretchr/testify/suite
go get github.com/DATA-DOG/go-sqlmock
go install github.com/golang/mock/mockgen@latest
go install github.com/axw/gocov/gocov@latest
go install github.com/matm/gocov-html@latest

# 安装k6负载测试工具
brew install k6  # macOS
# or
sudo snap install k6  # Linux
```

### B. 常用测试命令

```bash
# 运行所有测试
go test ./...

# 运行单元测试
go test ./pkg/...

# 运行集成测试
go test ./tests/integration/...

# 运行特定包的测试
go test ./pkg/oneql/...

# 带覆盖率
go test -cover ./...

# 详细输出
go test -v ./...

# 竞态检测
go test -race ./...

# 基准测试
go test -bench=. ./...

# 生成覆盖率HTML报告
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### C. Mock示例

```go
// 生成Mock
//go:generate mockgen -source=client.go -destination=mock_client.go -package=auth

// 使用Mock
mockClient := auth.NewMockClient(ctrl)
mockClient.EXPECT().
    VerifyToken("token123").
    Return(&auth.UserInfo{Sub: "user123"}, nil)
```

---

**文档维护**: OneSystem Test Team
**更新频率**: 每次测试策略变更时更新
**问题反馈**: GitHub Issues
