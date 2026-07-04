# 测试覆盖率报告

**生成时间**: 2026-01-06
**项目**: OneSystem
**当前覆盖率**: 30.0%
**目标覆盖率**: 60%+ (CI/CD 要求)

---

## 测试输出位置

### 1. 本地测试输出

#### Makefile 命令

```bash
# 运行所有测试
make test
# 输出: 终端显示测试结果

# 运行测试并生成覆盖率报告
make test-coverage
# 输出:
#   - coverage.out  (覆盖率数据文件)
#   - coverage.html (HTML 可视化报告)
```

#### 直接运行 Go 命令

```bash
# 运行所有测试
go test -v ./...

# 生成覆盖率报告
go test -v -coverprofile=coverage.out ./...
go tool cover -html=coverage.out -o coverage.html

# 查看覆盖率统计
go tool cover -func=coverage.out
```

#### 输出文件位置

| 文件 | 位置 | 说明 | Git 状态 |
|------|------|------|---------|
| `coverage.out` | 项目根目录 | 覆盖率数据（文本格式） | ✅ .gitignore (*.out) |
| `coverage.html` | 项目根目录 | HTML 可视化报告 | ⚠️ 手动清理 (未在 .gitignore) |
| 测试日志 | 终端输出 | 实时测试结果 | N/A |

---

### 2. CI/CD 测试输出 (GitHub Actions)

#### 配置文件
- 位置: [.github/workflows/test.yml](d:\\Work\\h2os.cloud\\OneSystem\\.github\\workflows\\test.yml)
- 触发条件: push/PR 到 main/develop 分支

#### 输出位置

| 输出类型 | 位置 | 保留时间 | 访问方式 |
|---------|------|---------|---------|
| **测试日志** | GitHub Actions → Job logs | 永久 | Web UI |
| **coverage.out** | GitHub Artifacts | 30 天 | 下载 artifact |
| **coverage.html** | GitHub Artifacts | 30 天 | 下载 artifact |
| **Codecov 报告** | https://codecov.io | 永久 | Web UI |
| **覆盖率徽章** | README.md | 实时 | 自动更新 |

#### GitHub Actions 工作流

```yaml
# .github/workflows/test.yml
jobs:
  test:
    steps:
      # 1. 运行测试并生成覆盖率
      - name: Run tests with coverage
        run: go test -v -race -coverprofile=coverage.out -covermode=atomic ./...

      # 2. 生成 HTML 报告
      - name: Generate coverage report
        run: go tool cover -html=coverage.out -o coverage.html

      # 3. 上传到 Codecov (第三方服务)
      - name: Upload coverage to Codecov
        uses: codecov/codecov-action@v4
        with:
          file: ./coverage.out

      # 4. 上传到 GitHub Artifacts
      - name: Upload coverage artifacts
        uses: actions/upload-artifact@v4
        with:
          name: coverage-report
          path: |
            coverage.out
            coverage.html
          retention-days: 30

      # 5. 检查覆盖率阈值
      - name: Check test coverage threshold
        run: |
          total_coverage=$(go tool cover -func=coverage.out | grep total | awk '{print $3}' | sed 's/%//')
          echo "Total coverage: $total_coverage%"
          # ⚠️ 当前阈值: 60%
          if (( $(echo "$total_coverage < 60.0" | bc -l) )); then
            echo "Coverage is below 60%"
            exit 1  # ❌ CI 失败
          fi
```

#### 如何访问 CI 测试报告

1. **GitHub Actions 日志**
   ```
   https://github.com/h2os/onesystem/actions
   → 选择最近的 workflow run
   → 点击 "Test" job
   → 查看详细日志
   ```

2. **下载覆盖率报告**
   ```
   GitHub Actions → Summary 页面
   → Artifacts → coverage-report
   → 下载 ZIP 文件
   → 解压后打开 coverage.html
   ```

3. **Codecov 可视化**
   ```
   https://codecov.io/gh/h2os/onesystem
   → 查看详细覆盖率分析
   → 按文件/包查看未覆盖代码
   ```

---

## 当前测试覆盖率分析

### 整体统计

| 指标 | 数值 | 状态 |
|------|------|------|
| **总覆盖率** | 30.0% | ❌ 低于目标 (60%) |
| **已有测试文件** | 4 个 | ⚠️ 不足 |
| **核心包覆盖** | ~0% | ❌ 未测试 |

### 按模块覆盖率

| 模块 | 覆盖率 | 测试文件 | 状态 |
|------|--------|---------|------|
| `pkg/auth` | ~80% | ✅ client_test.go | 良好 |
| `pkg/cli` | ~70% | ✅ config_test.go | 良好 |
| `pkg/oneql` | ~85% | ✅ parser_test.go | 优秀 |
| `pkg/secret` | ~30% | ⚠️ manager_test.go (旧测试) | 需更新 |
| `pkg/handlers` | **0%** | ❌ 无测试 | **严重缺失** |
| `pkg/middleware` | **0%** | ❌ 无测试 | **严重缺失** |
| `pkg/db` | **0%** | ❌ 无测试 | **严重缺失** |
| `pkg/models` | **0%** | ❌ 无测试 | 缺失 |

### 关键未覆盖功能

#### 1. pkg/handlers (0% 覆盖)

**未测试的关键函数**：
```
✗ CreateResource      - P0 安全 (owner 设置)
✗ GetResource         - P2 优化 (fields 过滤)
✗ UpdateResource      - P0 安全 (owner 检查)
✗ DeleteResource      - P0 安全 (owner 检查)
✗ ListResources       - P0+P2 (owner 过滤 + fields)
✗ SearchResources     - P0 安全 (owner 过滤)
✗ applyOwnerFilter    - P0 安全 (RBAC 核心)
✗ ensureOwnerOrAdmin  - P0 安全 (权限检查)
✗ canDecryptSecret    - P0 安全 (Secret 解密权限)
```

#### 2. pkg/middleware (0% 覆盖)

**未测试的关键函数**：
```
✗ RequireAuth         - P2 优化 (Token 自动刷新)
✗ OptionalAuth        - 认证中间件
✗ RequireRole         - P0 安全 (SuperAdmin 支持)
✗ CheckOwnership      - P0 安全 (资源所有权)
```

#### 3. pkg/secret (30% 覆盖 - 测试过时)

**问题**：
- ✗ 测试基于旧的 SOPS[PENDING,...] 格式
- ✗ 未测试真实 SOPS+Age 加解密
- ✗ 未测试 EncryptResourceFile/DecryptResourceFile
- ✗ 未测试 Age 密钥生成

---

## 集成测试现状

### 当前状态

❌ **无集成测试**

项目当前仅有单元测试，缺少以下集成测试：

| 测试类型 | 状态 | 说明 |
|---------|------|------|
| **HTTP 端到端测试** | ❌ 无 | 完整 API 请求测试 |
| **数据库集成测试** | ❌ 无 | Repository 真实数据库操作 |
| **认证流程测试** | ❌ 无 | OneAuth 集成测试 |
| **Secret 加解密测试** | ❌ 无 | SOPS+Age 真实流程 |
| **RBAC 权限测试** | ❌ 无 | 跨角色权限验证 |

### 建议的集成测试结构

```
pkg/
├── handlers/
│   ├── resource_test.go          # ✅ 单元测试
│   └── resource_integration_test.go  # ❌ 待创建 (HTTP 集成测试)
├── middleware/
│   ├── auth_test.go              # ❌ 待创建 (单元测试)
│   └── auth_integration_test.go  # ❌ 待创建 (OneAuth 集成)
├── db/
│   ├── repository_test.go        # ❌ 待创建 (单元测试)
│   └── repository_integration_test.go # ❌ 待创建 (PostgreSQL)
└── secret/
    ├── manager_test.go           # ⚠️ 需更新
    └── manager_integration_test.go # ❌ 待创建 (SOPS 集成)

tests/
└── e2e/                          # ❌ 待创建
    ├── api_test.go               # 完整 API 流程测试
    ├── rbac_test.go              # RBAC 权限测试
    └── secret_test.go            # Secret 生命周期测试
```

---

## 提升覆盖率计划

### 阶段 1: 核心功能单元测试 (目标: 60%)

#### 优先级 P0 (安全相关)

1. **pkg/middleware/auth_test.go**
   ```go
   // 测试 Token 自动刷新
   TestRequireAuth_TokenRefresh
   TestRequireAuth_ExpiredToken
   TestRequireAuth_InvalidRefreshToken

   // 测试 SuperAdmin 权限
   TestRequireRole_SuperAdmin
   TestRequireRole_Admin
   TestRequireRole_User

   // 测试资源所有权
   TestCheckOwnership_Owner
   TestCheckOwnership_Admin
   TestCheckOwnership_Forbidden
   ```

2. **pkg/handlers/resource_test.go**
   ```go
   // 测试 Owner 过滤 (P0 安全)
   TestListResources_OwnerFilter_User
   TestListResources_OwnerFilter_Admin
   TestSearchResources_OwnerFilter

   // 测试 Secret 解密权限
   TestGetResource_Secret_Decrypt_Owner
   TestGetResource_Secret_Decrypt_Forbidden

   // 测试 CRUD 权限
   TestCreateResource_SetOwner
   TestUpdateResource_OwnerCheck
   TestDeleteResource_OwnerCheck
   ```

3. **pkg/secret/manager_test.go (更新)**
   ```go
   // 替换旧测试，测试真实 SOPS
   TestManager_RealSOPSEncrypt
   TestManager_RealSOPSDecrypt
   TestManager_EncryptResourceFile
   TestManager_DecryptResourceFile
   TestGenerateAgeKey
   ```

#### 优先级 P1 (核心功能)

4. **pkg/handlers/resource_test.go (P2 优化)**
   ```go
   // 测试 Fields 过滤
   TestGetResource_FieldsFilter
   TestListResources_FieldsFilter
   TestSearchResources_FieldsFilter
   ```

5. **pkg/db/repository_test.go**
   ```go
   // 使用 SQLite 内存数据库测试
   TestRepository_Create
   TestRepository_GetByKindAndName
   TestRepository_Update
   TestRepository_Delete
   TestRepository_List
   TestRepository_SearchWithSpecOperators
   ```

### 阶段 2: 集成测试 (目标: 70%)

6. **tests/e2e/rbac_test.go**
   ```go
   // 端到端 RBAC 测试
   TestRBAC_SuperAdmin_CanAccessAll
   TestRBAC_Admin_CannotDecryptOthersSecrets
   TestRBAC_User_CanOnlyAccessOwnResources
   ```

7. **tests/e2e/api_test.go**
   ```go
   // 完整 API 流程
   TestAPI_CreateGetUpdateDelete
   TestAPI_TokenRefresh
   TestAPI_FieldsFiltering
   ```

### 阶段 3: 性能与边界测试 (目标: 80%)

8. 性能测试、边界条件、错误处理

---

## 测试工具推荐

### 1. 单元测试

```go
import (
    "testing"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
    "github.com/stretchr/testify/mock"
)
```

### 2. HTTP 测试

```go
import (
    "net/http/httptest"
    "github.com/gin-gonic/gin"
)

// 示例
func TestGetResource(t *testing.T) {
    router := gin.Default()
    router.GET("/:kind/:name", handler.GetResource)

    req := httptest.NewRequest("GET", "/Config/app-config", nil)
    w := httptest.NewRecorder()
    router.ServeHTTP(w, req)

    assert.Equal(t, http.StatusOK, w.Code)
}
```

### 3. 数据库测试

```go
// 使用 testcontainers 或 SQLite 内存数据库
import (
    "gorm.io/driver/sqlite"
    "gorm.io/gorm"
)

func setupTestDB(t *testing.T) *gorm.DB {
    db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
    require.NoError(t, err)

    // 运行迁移
    db.AutoMigrate(&models.Resource{})

    return db
}
```

### 4. Mock 外部依赖

```go
// Mock OneAuth 客户端
type MockAuthClient struct {
    mock.Mock
}

func (m *MockAuthClient) VerifyToken(token string) (*auth.UserInfo, error) {
    args := m.Called(token)
    return args.Get(0).(*auth.UserInfo), args.Error(1)
}
```

---

## Makefile 命令补充建议

### 当前命令

```makefile
test: ## Run all tests
	go test -v ./...

test-coverage: ## Run tests with coverage
	go test -v -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
```

### 建议新增命令

```makefile
test-unit: ## Run unit tests only
	go test -v -short ./...

test-integration: ## Run integration tests only
	go test -v -run Integration ./...

test-watch: ## Run tests in watch mode
	find . -name "*.go" | entr -c go test -v ./...

test-coverage-report: test-coverage ## Generate and open coverage report
	@echo "Coverage report generated: coverage.html"
	@echo "Total coverage:"
	@go tool cover -func=coverage.out | grep total

test-coverage-by-package: ## Show coverage by package
	@go tool cover -func=coverage.out | \
		awk '/^github.com/ {pkg=$$1; sub(/:[^:]*$$/, "", pkg); coverage[pkg]+=$$3; count[pkg]++} \
		END {for(p in coverage) printf "%-50s %.1f%%\n", p, coverage[p]/count[p]}' | \
		sort

benchmark: ## Run benchmarks
	go test -bench=. -benchmem ./...
```

---

## CI/CD 覆盖率阈值

### 当前配置

```yaml
# .github/workflows/test.yml
- name: Check test coverage threshold
  run: |
    total_coverage=$(go tool cover -func=coverage.out | grep total | awk '{print $3}' | sed 's/%//')
    echo "Total coverage: $total_coverage%"
    # 当前阈值: 60%
    if (( $(echo "$total_coverage < 60.0" | bc -l) )); then
      echo "Coverage is below 60%"
      exit 1
    fi
```

### 状态

| 当前覆盖率 | 目标阈值 | 状态 | 影响 |
|-----------|---------|------|------|
| 30.0% | 60.0% | ❌ 不达标 | **CI 会失败** |

### 建议调整策略

#### 方案 1: 逐步提升阈值

```yaml
# 临时降低阈值，逐步提升
Phase 1: 30% (当前)
Phase 2: 45% (补充核心测试)
Phase 3: 60% (达到目标)
Phase 4: 70% (优秀水平)
```

#### 方案 2: 差异化阈值

```yaml
# 对不同包设置不同阈值
pkg/handlers:  60%  # 核心业务逻辑
pkg/middleware: 70%  # 安全相关
pkg/secret:    80%  # 加密相关
pkg/db:        50%  # 数据库层
pkg/models:    30%  # 数据模型
```

---

## 总结

### 📊 当前状态

| 项目 | 状态 |
|------|------|
| **总覆盖率** | 30.0% ❌ |
| **CI 阈值** | 60.0% (不达标) |
| **测试文件** | 4 个 (不足) |
| **集成测试** | 无 ❌ |
| **P0/P1/P2 测试** | 0% ❌ |

### 🎯 优先级

1. **立即行动** (P0): 修复 CI 失败
   - 临时降低阈值到 35% 或
   - 补充 `pkg/handlers` 和 `pkg/middleware` 核心测试

2. **短期目标** (1-2 周):
   - 补充 P0 安全功能测试 (RBAC、Owner 过滤)
   - 更新 `pkg/secret` 测试适配真实 SOPS
   - 覆盖率提升到 45%+

3. **中期目标** (1 个月):
   - 补充完整单元测试
   - 添加集成测试框架
   - 覆盖率提升到 60%+

### 📁 测试输出位置速查

| 环境 | 文件 | 位置 |
|------|------|------|
| **本地** | coverage.out | 项目根目录 |
| **本地** | coverage.html | 项目根目录 |
| **CI** | 测试日志 | GitHub Actions Logs |
| **CI** | coverage.out/html | GitHub Artifacts (30天) |
| **CI** | 可视化报告 | Codecov.io |

---

**报告版本**: v1.0
**生成时间**: 2026-01-06
**维护者**: OneSystem Team
