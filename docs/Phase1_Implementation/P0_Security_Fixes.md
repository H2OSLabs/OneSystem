# P0 安全问题修复报告

**修复时间**: 2026-01-06
**修复范围**: RBAC 权限强制执行
**参考文档**: MVP V0.1 - 3.4 身份与权限 (Auth & RBAC)

---

## 修复概述

根据 MVP 文档 3.4 节的 RBAC 要求，修复了以下 P0 级别的安全漏洞：

1. ✅ **强制认证要求** - 所有资源 CRUD 操作必须认证
2. ✅ **LIST 操作 Owner 过滤** - 用户只能查看自己的资源（除 Admin/SuperAdmin）
3. ✅ **SEARCH 操作 Owner 过滤** - 搜索结果按 owner 自动过滤
4. ✅ **CREATE 操作认证检查** - 创建资源必须认证，自动设置 owner
5. ✅ **Secret 解密权限强化** - Admin 和 User 仅能解密自己的 Secret

---

## 详细修复内容

### 1. 强制认证中间件 (cmd/api-server/main.go)

**修改前**：
```go
// Resource CRUD (authenticated)
resources := v1.Group("")
resources.Use(authMiddleware.OptionalAuth()) // Optional for now, can be RequireAuth()
```

**修改后**：
```go
// Resource CRUD (require authentication)
resources := v1.Group("")
resources.Use(authMiddleware.RequireAuth())
```

**影响**：
- 所有 `/api/v1/:kind` 端点必须携带有效 Bearer Token
- 未认证请求返回 `401 Unauthorized`

**文件**: [cmd/api-server/main.go:153](d:\Work\h2os.cloud\OneSystem\cmd\api-server\main.go#L153)

---

### 2. Owner 过滤机制 (pkg/handlers/resource.go)

#### 2.1 新增 `applyOwnerFilter` 方法

根据 MVP 3.4 RBAC 角色定义：
- **SuperAdmin**: 全局权限，查看所有资源
- **Admin**: 组级权限（Phase 2 实现 group 过滤，Phase 1 视为全局）
- **User**: 个人权限，仅查看 `owner=me` 的资源

```go
// applyOwnerFilter applies owner-based filtering based on user role
// According to MVP 3.4 RBAC:
// - SuperAdmin: can view all resources
// - Admin: can view all resources (group-based filtering in Phase 2)
// - User: can only view owned resources (owner=me)
func (h *ResourceHandler) applyOwnerFilter(c *gin.Context, filters map[string]interface{}) {
	user, ok := c.Get("user")
	if !ok || user == nil {
		return
	}

	userName, ok := user.(string)
	if !ok || userName == "" {
		return
	}

	userRole, _ := c.Get("user_role")

	// SuperAdmin and Admin can view all resources
	if userRole == "admin" || userRole == "superadmin" {
		return
	}

	// Regular users can only view their own resources
	filters["owner"] = userName
}
```

**文件**: [pkg/handlers/resource.go:395-415](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L395-L415)

#### 2.2 ListResources 应用过滤

```go
// Apply owner-based filtering (RBAC)
h.applyOwnerFilter(c, filters)

// Execute query
result, err := h.repo.List(kind, filters, page, size)
```

**文件**: [pkg/handlers/resource.go:284](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L284)

#### 2.3 SearchResources 应用过滤

```go
// Convert to repository filters
filters := query.ToRepositoryFilters()

// Apply owner-based filtering (RBAC)
h.applyOwnerFilter(c, filters)

// Execute search
```

**文件**: [pkg/handlers/resource.go:231](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L231)

---

### 3. CreateResource 强化认证检查

**修改前**：
```go
// Get current user from context (set by auth middleware)
owner, _ := c.Get("user")
if owner != nil {
    metadata["owner"] = owner
}
```

**修改后**：
```go
// Get current user from context (set by auth middleware)
// According to MVP 3.4 RBAC: authentication is required for resource creation
owner, ok := c.Get("user")
if !ok || owner == nil {
    c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required to create resources"})
    return
}

userName, ok := owner.(string)
if !ok || userName == "" {
    c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid user identity"})
    return
}

// Set owner in metadata
metadata["owner"] = userName
```

**影响**：
- 创建资源必须提供有效认证
- owner 字段强制设置为当前用户，防止伪造

**文件**: [pkg/handlers/resource.go:81-94](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L81-L94)

---

### 4. Secret 解密权限强化

根据 MVP 3.4 Secret Policy：
> **Secret Policy**: 机密解密权限严格受限，**Admin 与 User 均仅能解密自己创建 (`owner=me`) 的 Secret**，无法查看组内他人 Secret。

#### 4.1 新增 `canDecryptSecret` 方法

```go
// canDecryptSecret checks if user can decrypt a Secret resource
// According to MVP 3.4 Secret Policy: Admin and User can only decrypt their own Secrets (owner=me)
// Only SuperAdmin can decrypt all Secrets
func (h *ResourceHandler) canDecryptSecret(c *gin.Context, resource *models.Resource) bool {
	if resource == nil {
		return false
	}

	user, ok := c.Get("user")
	if !ok || user == nil {
		return false
	}

	userName, ok := user.(string)
	if !ok || userName == "" {
		return false
	}

	userRole, _ := c.Get("user_role")

	// SuperAdmin can decrypt all Secrets
	if userRole == "superadmin" {
		return true
	}

	// Admin and User can only decrypt their own Secrets
	return resource.GetOwner() == userName
}
```

**文件**: [pkg/handlers/resource.go:442-466](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L442-L466)

#### 4.2 GetResource 应用解密权限检查

```go
// Handle Secret decryption with strict permission check
if kind == "Secret" && h.shouldDecrypt(c) {
    if !h.canDecryptSecret(c, resource) {
        c.JSON(http.StatusForbidden, gin.H{"error": "you don't have permission to decrypt this Secret (owner-only access)"})
        return
    }
    h.decryptResourceData(resource)
}
```

**文件**: [pkg/handlers/resource.go:123-129](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L123-L129)

#### 4.3 ListResources 和 SearchResources 解密权限

修改 `decryptResourceList` 方法，对每个 Secret 进行权限检查：

```go
// decryptResourceList decrypts all resources in a list, applying permission checks
// According to MVP 3.4 Secret Policy: only decrypt Secrets owned by the current user
func (h *ResourceHandler) decryptResourceList(c *gin.Context, result *models.ResourceList) {
	if result == nil {
		return
	}
	for i := range result.Items {
		// Only decrypt if user has permission
		if h.canDecryptSecret(c, &result.Items[i]) {
			h.decryptResourceData(&result.Items[i])
		}
	}
}
```

**影响**：
- Admin 查看 Secret 列表时，只能解密自己的 Secret
- 其他用户的 Secret 保持加密状态

**文件**: [pkg/handlers/resource.go:497-507](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L497-L507)

---

### 5. 中间件增强 SuperAdmin 支持 (pkg/middleware/auth.go)

#### 5.1 RequireRole 中间件

```go
// RequireRole middleware requires specific role
// According to MVP 3.4 RBAC: SuperAdmin has global permissions, Admin has group permissions
func (m *AuthMiddleware) RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		userRole, exists := c.Get("user_role")
		if !exists {
			c.JSON(http.StatusForbidden, gin.H{"error": "user role not found"})
			c.Abort()
			return
		}

		// SuperAdmin can access everything
		if userRole == "superadmin" {
			c.Next()
			return
		}

		// Admin can access admin and user level resources
		if userRole == "admin" && (role == "admin" || role == "user") {
			c.Next()
			return
		}

		// Check exact role match
		if userRole != role {
			c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
			c.Abort()
			return
		}

		c.Next()
	}
}
```

**文件**: [pkg/middleware/auth.go:99-129](d:\Work\h2os.cloud\OneSystem\pkg\middleware\auth.go#L99-L129)

#### 5.2 CheckOwnership 中间件

```go
// CheckOwnership middleware checks if user owns the resource
// According to MVP 3.4 RBAC: SuperAdmin and Admin can access all resources, User can only access owned resources
func CheckOwnership() gin.HandlerFunc {
	return func(c *gin.Context) {
		// ...

		userRole, _ := c.Get("user_role")

		// SuperAdmin and Admin can access everything
		if userRole == "superadmin" || userRole == "admin" {
			c.Next()
			return
		}

		// Check if user owns the resource
		if user != resourceOwner {
			c.JSON(http.StatusForbidden, gin.H{"error": "you don't have permission to access this resource"})
			c.Abort()
			return
		}

		c.Next()
	}
}
```

**文件**: [pkg/middleware/auth.go:133-167](d:\Work\h2os.cloud\OneSystem\pkg\middleware\auth.go#L133-L167)

#### 5.3 ensureOwnerOrAdmin 方法

```go
func (h *ResourceHandler) ensureOwnerOrAdmin(c *gin.Context, resource *models.Resource) bool {
	// ...
	userRole, _ := c.Get("user_role")
	// SuperAdmin and Admin can access all resources
	if userRole == "admin" || userRole == "superadmin" {
		return true
	}

	if resource.GetOwner() != userName {
		c.JSON(http.StatusForbidden, gin.H{"error": "you don't have permission to access this resource"})
		return false
	}

	return true
}
```

**文件**: [pkg/handlers/resource.go:376-388](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go#L376-L388)

---

## 安全场景验证

### 场景 1: 普通用户 LIST 资源 ✅

**请求**：
```bash
curl -H "Authorization: Bearer <user_token>" \
  http://localhost:8080/api/v1/Secret
```

**行为**：
- 自动添加 `filters["owner"] = "username"`
- 仅返回当前用户拥有的 Secret

**修复前风险**: 用户可以看到所有其他用户的 Secret 🔴
**修复后**: 仅返回自己的 Secret ✅

---

### 场景 2: Admin 解密其他用户的 Secret ✅

**请求**：
```bash
curl -H "Authorization: Bearer <admin_token>" \
  "http://localhost:8080/api/v1/Secret/user-secret?decrypt=true"
```

**行为**：
- Admin 可以查看 Secret 资源（metadata 和 spec）
- 但无法解密 `data` 字段（返回加密内容）
- 如果带 `?decrypt=true`，返回 403 Forbidden

**修复前风险**: Admin 可以解密所有用户的 Secret 🔴
**修复后**: Admin 仅能解密自己的 Secret ✅

---

### 场景 3: 未认证用户创建资源 ✅

**请求**：
```bash
curl -X POST http://localhost:8080/api/v1/Config \
  -d '{"kind":"Config","metadata":{"name":"test"}}'
```

**行为**：
- 返回 `401 Unauthorized`

**修复前风险**: 任何人可以创建资源 🔴
**修复后**: 必须认证才能创建 ✅

---

### 场景 4: SuperAdmin 全局访问 ✅

**请求**：
```bash
curl -H "Authorization: Bearer <superadmin_token>" \
  "http://localhost:8080/api/v1/Secret?decrypt=true"
```

**行为**：
- 可以查看所有用户的 Secret
- 可以解密所有 Secret 的 data 字段

**符合 MVP**: SuperAdmin 拥有全局权限 ✅

---

## 权限矩阵总结

| 操作 | User | Admin | SuperAdmin |
|------|------|-------|-----------|
| **CREATE Resource** | ✅ 仅创建属于自己的 | ✅ 仅创建属于自己的 | ✅ 创建任意资源 |
| **LIST Resources** | ✅ 仅看到 owner=me | ✅ 看到所有资源* | ✅ 看到所有资源 |
| **GET Resource** | ✅ 仅看到 owner=me | ✅ 看到所有资源 | ✅ 看到所有资源 |
| **UPDATE Resource** | ✅ 仅修改 owner=me | ✅ 修改所有资源 | ✅ 修改所有资源 |
| **DELETE Resource** | ✅ 仅删除 owner=me | ✅ 删除所有资源 | ✅ 删除所有资源 |
| **DECRYPT Secret** | ✅ 仅解密 owner=me | ⚠️ 仅解密 owner=me | ✅ 解密所有 Secret |

\* Phase 2 将实现基于 Group 的 Admin 权限过滤

---

## 修改文件清单

1. [cmd/api-server/main.go](d:\Work\h2os.cloud\OneSystem\cmd\api-server\main.go)
   - 第 149 行: 强制 SEARCH 认证
   - 第 153 行: 强制资源 CRUD 认证

2. [pkg/handlers/resource.go](d:\Work\h2os.cloud\OneSystem\pkg\handlers\resource.go)
   - 第 81-94 行: CreateResource 认证检查
   - 第 123-129 行: GetResource Secret 解密权限
   - 第 231 行: SearchResources owner 过滤
   - 第 284 行: ListResources owner 过滤
   - 第 376-388 行: ensureOwnerOrAdmin 支持 SuperAdmin
   - 第 395-415 行: 新增 applyOwnerFilter 方法
   - 第 442-466 行: 新增 canDecryptSecret 方法
   - 第 497-507 行: decryptResourceList 权限检查

3. [pkg/middleware/auth.go](d:\Work\h2os.cloud\OneSystem\pkg\middleware\auth.go)
   - 第 99-129 行: RequireRole 支持 SuperAdmin
   - 第 133-167 行: CheckOwnership 支持 SuperAdmin

---

## 测试建议

### 单元测试

建议添加以下测试用例：

```go
// TestApplyOwnerFilter_User 测试普通用户过滤
func TestApplyOwnerFilter_User(t *testing.T) {
    // Given: 普通用户
    // When: 调用 applyOwnerFilter
    // Then: filters["owner"] = "username"
}

// TestApplyOwnerFilter_Admin 测试 Admin 不过滤
func TestApplyOwnerFilter_Admin(t *testing.T) {
    // Given: Admin 用户
    // When: 调用 applyOwnerFilter
    // Then: filters 不变
}

// TestCanDecryptSecret_Owner 测试所有者解密
func TestCanDecryptSecret_Owner(t *testing.T) {
    // Given: Secret owner = "user1", 当前用户 = "user1"
    // When: 调用 canDecryptSecret
    // Then: 返回 true
}

// TestCanDecryptSecret_AdminNotOwner 测试 Admin 无法解密他人 Secret
func TestCanDecryptSecret_AdminNotOwner(t *testing.T) {
    // Given: Secret owner = "user1", Admin 用户 = "admin"
    // When: 调用 canDecryptSecret
    // Then: 返回 false
}

// TestCanDecryptSecret_SuperAdmin 测试 SuperAdmin 解密所有
func TestCanDecryptSecret_SuperAdmin(t *testing.T) {
    // Given: Secret owner = "user1", SuperAdmin 用户
    // When: 调用 canDecryptSecret
    // Then: 返回 true
}
```

### 集成测试

```bash
# 1. 创建测试用户
./scripts/create-test-users.sh

# 2. 测试普通用户隔离
curl -H "Authorization: Bearer $USER1_TOKEN" \
  http://localhost:8080/api/v1/Secret | jq '.items | length'
# 期望: 仅返回 user1 的 Secret 数量

# 3. 测试 Admin 解密限制
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  "http://localhost:8080/api/v1/Secret/user1-secret?decrypt=true"
# 期望: 403 Forbidden

# 4. 测试 SuperAdmin 全局访问
curl -H "Authorization: Bearer $SUPERADMIN_TOKEN" \
  "http://localhost:8080/api/v1/Secret?decrypt=true" | jq '.items[].data'
# 期望: 返回所有解密后的 Secret
```

---

## 遗留问题 (Phase 2)

1. **Group-based Admin 权限**
   - 当前 Admin 可以查看所有资源
   - Phase 2 需实现 `spec.scope.groups` 过滤
   - Admin 仅能查看关联 Group 的资源

2. **Audit Log**
   - 当前无法追踪谁访问了哪些资源
   - Phase 2 需实现审计日志

3. **Rate Limiting**
   - 当前无访问频率限制
   - 建议添加 IP/User 级别的限流

---

**修复完成时间**: 2026-01-06
**测试状态**: 待验证
**文档版本**: v1.0
