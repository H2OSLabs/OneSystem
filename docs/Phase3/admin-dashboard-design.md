# OneSystem Admin Dashboard 设计方案

> 状态：Draft | 日期：2026-03-23

## 1. 目标

为 OneSystem 提供 Web 管理后台，覆盖资源管理、命名空间管理、用户管理、审计日志和系统监控。核心原则：**最大化复用现有 REST API，通过 EventBus 扩展审计能力，单二进制部署。**

## 2. 技术选型

| 层次 | 选型 | 理由 |
|------|------|------|
| 前端框架 | React 18 + TypeScript | 生态成熟，类型安全 |
| 构建工具 | Vite | 快速 HMR，生产构建小 |
| UI 组件库 | Ant Design 5 + Ant Design Pro | 开箱即用的后台布局、表格、表单 |
| 状态/请求 | TanStack Query (React Query) | 与 REST API 天然契合，自动缓存/刷新 |
| 认证 | OneAuth OAuth2 PKCE | 浏览器端安全授权流程 |
| 部署 | Go `embed` 静态文件 | 单二进制分发，零运维开销 |

## 3. 目录结构

```
web/admin/                         # 前端 SPA（独立 package.json）
  src/
    pages/
      dashboard/                   # 总览仪表盘
      resources/                   # 通用资源管理（基于 Kind 动态渲染）
      namespaces/                  # 命名空间 + 成员管理
      users/                       # 用户管理
      allocations/                 # Allocation / 租约 / 计费
      secrets/                     # Secret 管理（脱敏展示）
      drivers/                     # 驱动状态监控
    layouts/
      AdminLayout.tsx              # RBAC 布局（admin vs superadmin 菜单差异）
    services/
      api.ts                       # 对接现有 /api/v1/* 端点
      admin-api.ts                 # 对接新增 /api/v1/admin/* 端点
    hooks/
      useAuth.ts                   # OneAuth 认证 hook
    utils/
      oneql.ts                     # OneQL 查询构建器

pkg/handlers/
  admin_handler.go                 # 新增：Admin 专用聚合端点

pkg/models/
  audit_log.go                     # 新增：审计日志模型

pkg/extensions/
  audit/                           # 新增：审计 EventBus Extension
    extension.go

cmd/api-server/
  embed.go                         # //go:embed web/admin/dist
```

## 4. 架构概览

```
┌──────────────────────────────────────────────┐
│  Browser (React SPA)                         │
│  ┌────────┐ ┌──────────┐ ┌───────────────┐  │
│  │Dashboard│ │Resources │ │ Namespaces    │  │
│  └───┬────┘ └────┬─────┘ └──────┬────────┘  │
│      └───────────┼───────────────┘           │
│                  │ fetch /api/v1/*            │
└──────────────────┼───────────────────────────┘
                   │ Bearer Token (OneAuth)
┌──────────────────┼───────────────────────────┐
│  api-server (Gin)│                           │
│  ┌───────────────▼──────────────────────┐    │
│  │ AuthMiddleware (existing)            │    │
│  │ → role=superadmin/admin check        │    │
│  ├──────────────────────────────────────┤    │
│  │ Existing Handlers    │ AdminHandler  │    │
│  │ (Resource/Namespace/ │ (聚合/统计/   │    │
│  │  Auth/Secret/SSH)    │  审计日志)    │    │
│  └──────────────────────┴───────────────┘    │
│              │         │                     │
│  ┌───────────▼───┐ ┌───▼──────────────┐     │
│  │ EventBus      │ │ AuditExtension   │     │
│  │ (publish)     │→│ (subscribe+write)│     │
│  └───────────────┘ └──────────────────┘     │
│              │                               │
│  ┌───────────▼──────────────────────┐        │
│  │ PostgreSQL                       │        │
│  │ resources (JSONB) + audit_logs   │        │
│  └──────────────────────────────────┘        │
└──────────────────────────────────────────────┘
```

## 5. API 设计

### 5.1 复用现有端点（90% 操作）

| 功能 | 端点 | 说明 |
|------|------|------|
| 资源 CRUD | `GET/POST/PUT/DELETE /api/v1/resources/{kind}` | 通用资源操作 |
| 资源搜索 | `POST /api/v1/resources/search` | OneQL 查询 |
| 命名空间管理 | `GET/POST/DELETE /api/v1/namespaces/*` | 含成员管理 |
| 用户列表 | `GET /api/v1/resources/users` | 用户即 Kind=User 资源 |
| 登录/登出 | `/api/v1/auth/*` | OneAuth 认证 |
| Secret 工具 | `/api/v1/secrets/*` | 加解密操作 |

### 5.2 新增 Admin 端点

```
/api/v1/admin/                          (adminOnly middleware)
  GET  /stats                           # 资源数量按 Kind 分组统计
  GET  /stats/capacity                  # ResPool 容量概览（CPU/内存/GPU）
  GET  /stats/namespaces                # 各命名空间资源数量统计
  GET  /audit-logs                      # 审计日志列表（分页+筛选）
  GET  /audit-logs/export               # 审计日志导出（CSV）
  POST /bulk/delete                     # 批量删除资源
  POST /bulk/move                       # 批量迁移命名空间
  GET  /drivers                         # 驱动健康状态
  GET  /eventbus/stats                  # EventBus 队列统计
```

### 5.3 Stats 响应示例

```json
// GET /api/v1/admin/stats
{
  "total_resources": 1542,
  "by_kind": {
    "VM": 120,
    "Machine": 45,
    "ECS": 230,
    "Container": 89,
    "Secret": 340,
    "User": 56,
    "Allocation": 18,
    "Document": 200,
    "Image": 150,
    "Dataset": 94,
    "Artifact": 120,
    "License": 80
  },
  "total_namespaces": 23,
  "total_users": 56,
  "active_allocations": 12
}
```

## 6. 审计日志设计

### 6.1 数据模型

```go
// pkg/models/audit_log.go
type AuditLog struct {
    ID        uint           `gorm:"primaryKey"`
    Timestamp time.Time      `gorm:"index;not null;default:now()"`
    UserID    string         `gorm:"index;size:64"`
    UserEmail string         `gorm:"size:255"`
    Action    string         `gorm:"index;size:32"` // create|update|delete|login|logout|bulk_delete|...
    Kind      string         `gorm:"index;size:64"` // 资源类型
    Name      string         `gorm:"size:255"`      // 资源名
    Namespace string         `gorm:"index;size:128"`
    Detail    datatypes.JSON `gorm:"type:jsonb"`    // diff / 附加信息
    IP        string         `gorm:"size:45"`       // IPv4/IPv6
}
```

### 6.2 EventBus 接入（微内核扩展方式）

```go
// pkg/extensions/audit/extension.go
type AuditExtension struct {
    db *gorm.DB
}

func (e *AuditExtension) Register(bus eventbus.Bus) {
    bus.Subscribe("resource.created", e.handleResourceEvent)
    bus.Subscribe("resource.updated", e.handleResourceEvent)
    bus.Subscribe("resource.deleted", e.handleResourceEvent)
    bus.Subscribe("auth.login",      e.handleAuthEvent)
    bus.Subscribe("auth.logout",     e.handleAuthEvent)
}

func (e *AuditExtension) handleResourceEvent(event eventbus.Event) {
    // 从 event payload 提取操作信息，写入 audit_logs 表
}
```

**在现有 Handler 中发布事件**（轻量侵入）：

```go
// pkg/handlers/resource_handler.go CreateResource() 末尾追加
h.bus.Publish("resource.created", eventbus.Event{
    Type: "resource.created",
    Data: map[string]interface{}{
        "kind": resource.Kind, "name": resource.Name,
        "namespace": resource.Namespace, "user_id": userID,
    },
})
```

## 7. 前端页面设计

### 7.1 Dashboard 总览

| 区域 | 内容 | 数据源 |
|------|------|--------|
| 统计卡片 | 资源总数、用户数、命名空间数、活跃租约数 | `GET /admin/stats` |
| 资源分布图 | 按 Kind 分组的饼图/柱状图 | `GET /admin/stats` |
| 容量概览 | ResPool CPU/内存/GPU 已用/总量进度条 | `GET /admin/stats/capacity` |
| 租约到期提醒 | 即将到期的 Allocation 列表 | `GET /resources/allocations?filter=...` |
| 最近操作 | 审计日志流（最近 20 条） | `GET /admin/audit-logs?limit=20` |
| 驱动状态 | 各云驱动健康状态指示灯 | `GET /admin/drivers` |

### 7.2 通用资源管理（动态渲染）

**核心思路**：前端不为每个 Kind 硬编码页面，而是基于 Kind 注册表动态生成列表和表单。

- **左侧菜单**：从 Stats API 获取所有 Kind，按类别分组动态渲染
- **列表页**：通用表格组件 + OneQL 搜索栏 + 分页
  - 列定义：`metadata.name`, `metadata.namespace`, `metadata.createdAt`, `status.phase`（通用）
  - 每个 Kind 可选注册额外列（如 VM 显示 `spec.cpu`, `spec.memory`）
- **详情页**：结构化只读视图 + YAML/JSON 编辑器切换
- **创建/编辑**：JSON Schema 驱动的动态表单 或 Monaco YAML 编辑器
- **批量操作**：勾选 → 批量删除 / 迁移命名空间

### 7.3 命名空间管理

- 命名空间列表（名称、创建者、成员数、资源数）
- 创建 / 删除命名空间
- 成员管理面板：添加/移除成员 + 角色下拉（viewer / editor / admin）
- 命名空间详情：该命名空间下所有资源概览

### 7.4 用户管理

- 用户列表：邮箱、手机、角色、状态、创建时间
- 角色调整：user ↔ admin ↔ superadmin（替代现有 `temporarySuperAdmins` 硬编码）
- 用户详情：关联的命名空间和资源统计

### 7.5 审计日志

- 时间线视图：按时间倒序展示操作记录
- 筛选维度：时间范围、操作者、操作类型（Action）、资源类型（Kind）、命名空间
- 详情展开：显示变更 diff
- CSV 导出

## 8. 权限控制

### 8.1 角色 → 页面访问矩阵

| 页面 | superadmin | admin | user |
|------|:----------:|:-----:|:----:|
| Dashboard 总览 | ✅ | ✅（仅管辖 NS） | ❌ |
| 资源管理 | ✅ 全局 | ✅ 管辖 NS | ❌ |
| 命名空间管理 | ✅ 全部 | ✅ 管辖 NS | ❌ |
| 用户管理 | ✅ 读写 | ✅ 只读 | ❌ |
| 审计日志 | ✅ 全局 | ✅ 管辖 NS | ❌ |
| 驱动监控 | ✅ | ❌ | ❌ |
| 系统配置 | ✅ | ❌ | ❌ |

### 8.2 后端中间件

```go
// pkg/middleware/admin.go
func AdminOnly() gin.HandlerFunc {
    return func(c *gin.Context) {
        role := c.GetString("user_role")
        if role != "admin" && role != "superadmin" {
            c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
                "error": "admin access required",
            })
            return
        }
        c.Next()
    }
}

func SuperAdminOnly() gin.HandlerFunc {
    return func(c *gin.Context) {
        if c.GetString("user_role") != "superadmin" {
            c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
                "error": "superadmin access required",
            })
            return
        }
        c.Next()
    }
}
```

### 8.3 前端路由守卫

```tsx
// 前端双重拦截：路由级别 + 菜单渲染级别
const AdminRoute = ({ children, requiredRole }) => {
  const { user } = useAuth();
  if (!['admin', 'superadmin'].includes(user.role)) {
    return <Navigate to="/403" />;
  }
  if (requiredRole === 'superadmin' && user.role !== 'superadmin') {
    return <Navigate to="/403" />;
  }
  return children;
};
```

## 9. 部署方案

### 9.1 单二进制 embed（推荐）

```go
// cmd/api-server/embed.go
//go:embed all:web/admin/dist
var adminFS embed.FS

func setupAdminStatic(router *gin.Engine) {
    // 静态资源
    subFS, _ := fs.Sub(adminFS, "web/admin/dist")
    router.StaticFS("/admin/assets", http.FS(subFS))

    // SPA fallback
    router.NoRoute(func(c *gin.Context) {
        if strings.HasPrefix(c.Request.URL.Path, "/admin") {
            c.FileFromFS("index.html", http.FS(subFS))
            return
        }
        c.JSON(404, gin.H{"error": "not found"})
    })
}
```

### 9.2 构建流程

```makefile
# Makefile
.PHONY: admin-build build

admin-build:
	cd web/admin && npm ci && npm run build

build: admin-build
	go build -o bin/api-server ./cmd/api-server
```

### 9.3 开发模式

```bash
# 终端 1：前端 dev server（Vite HMR，proxy 到 Go 后端）
cd web/admin && npm run dev

# 终端 2：Go 后端
go run ./cmd/api-server
```

Vite 开发配置：

```ts
// web/admin/vite.config.ts
export default defineConfig({
  server: {
    proxy: {
      '/api': 'http://localhost:8081',  // 代理到 Go 后端
    },
  },
  base: '/admin/',
});
```

## 10. 实施阶段

### P0：骨架 + 登录 + 总览 + 资源列表

- [ ] 初始化 `web/admin/` React + Vite + AntD Pro 脚手架
- [ ] 实现 OneAuth PKCE 登录流程
- [ ] 实现 `AdminHandler.GetStats()` 聚合端点
- [ ] Dashboard 总览页（统计卡片 + 资源分布图）
- [ ] 通用资源列表页（分页 + 搜索）
- [ ] Go embed 集成 + SPA fallback 路由
- [ ] `AdminOnly` 中间件

### P1：资源 CRUD + 命名空间 + 用户管理

- [ ] 资源详情页（JSON/YAML 查看 + 编辑）
- [ ] 资源创建表单（Monaco YAML 编辑器）
- [ ] 命名空间管理页（CRUD + 成员管理）
- [ ] 用户管理页（列表 + 角色调整）
- [ ] 替换 `temporarySuperAdmins` 硬编码

### P2：审计日志 + 批量操作

- [ ] `AuditLog` 模型 + 数据库迁移
- [ ] `AuditExtension` EventBus 订阅
- [ ] 在现有 Handler 中发布审计事件
- [ ] 审计日志列表页（时间线 + 筛选 + 导出）
- [ ] 批量删除 / 批量迁移命名空间

### P3：容量可视化 + 驱动监控

- [ ] ResPool 容量统计端点 + 可视化图表
- [ ] 驱动健康状态端点 + 监控面板
- [ ] Allocation 租约到期提醒
- [ ] EventBus 队列状态监控
