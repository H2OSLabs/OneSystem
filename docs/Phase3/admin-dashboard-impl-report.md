# Admin Dashboard 实施报告

> 日期：2026-03-23 | 分支：feat/phase3-ezagent-respool

## 实施概要

完成 P0-P3 全阶段实施，包括后端 Admin API、审计日志系统、前端 React SPA，以及 Go embed 单二进制部署。

## 实施清单

### P0：骨架 + 登录 + 总览 + 资源列表 ✅

| 项目 | 文件 | 说明 |
|------|------|------|
| Admin 中间件 | `pkg/middleware/admin.go` | `AdminOnly()` / `SuperAdminOnly()` 角色拦截 |
| Admin Handler | `pkg/handlers/admin_handler.go` | 聚合统计、审计日志查询、批量操作、驱动状态 |
| Admin 路由 | `cmd/api-server/main.go` | `/api/v1/admin/*` 路由组，RequireAuth + AdminOnly |
| 前端脚手架 | `web/admin/` | React 18 + Vite + TypeScript + Ant Design 5 |
| API 客户端 | `web/admin/src/services/api.ts` | 完整的类型化 API 封装，自动 token 刷新 |
| 登录页 | `web/admin/src/pages/Login.tsx` | OneAuth 原生登录集成 |
| Dashboard | `web/admin/src/pages/dashboard/index.tsx` | 统计卡片、资源分布、容量概览、最近操作、驱动状态 |
| 资源列表 | `web/admin/src/pages/resources/index.tsx` | 通用资源表格，按 Kind 切换，分页+搜索 |
| Go embed | `cmd/api-server/admin_embed.go` / `admin_noembed.go` | Build tag 控制，`-tags admin_embed` 启用 |

### P1：资源 CRUD + 命名空间 + 用户管理 ✅

| 项目 | 文件 | 说明 |
|------|------|------|
| 资源详情 | `web/admin/src/pages/resources/ResourceDetail.tsx` | Drawer 展示 metadata/spec/status |
| 资源创建 | `web/admin/src/pages/resources/ResourceForm.tsx` | JSON 编辑器创建资源 |
| 命名空间管理 | `web/admin/src/pages/namespaces/index.tsx` | CRUD + 成员管理（展开行） |
| 用户管理 | `web/admin/src/pages/users/index.tsx` | 列表 + 角色调整（下拉选择） |

### P2：审计日志 + 批量操作 ✅

| 项目 | 文件 | 说明 |
|------|------|------|
| AuditLog 模型 | `pkg/models/audit_log.go` | GORM 模型，JSONB detail 字段 |
| AuditAdapter | `pkg/extension/audit_adapter.go` | EventBus 订阅 `audit.*`，写入 PostgreSQL |
| 审计事件发布 | `pkg/handlers/audit_helper.go` | `publishAudit()` 辅助函数，从 Gin context 提取用户信息 |
| 事件接入 | `pkg/handlers/resource.go` | Create/Update/Delete 均发布 audit 事件 |
| 事件接入 | `pkg/handlers/namespace.go` | AddMember/RemoveMember 发布 audit 事件 |
| DB 迁移 | `pkg/db/database.go` | AutoMigrate 增加 `AuditLog` |
| 审计日志页 | `web/admin/src/pages/audit/index.tsx` | 时间线 + 多维筛选（操作类型/Kind/命名空间/时间） |
| 批量删除 | `AdminHandler.BulkDelete` | 按 Kind+ID 列表批量删除 |
| 批量迁移 | `AdminHandler.BulkMove` | 批量移动到目标命名空间 |
| 前端批量操作 | 资源列表页 | 勾选 → 批量删除/迁移按钮 |

### P3：容量可视化 + 驱动监控 ✅

| 项目 | 文件 | 说明 |
|------|------|------|
| 容量统计 | `AdminHandler.GetCapacityStats` | 按命名空间聚合 active Allocation 的 CPU/内存/GPU |
| 命名空间统计 | `AdminHandler.GetNamespaceStats` | 每个命名空间的资源数量 |
| 驱动状态 | `AdminHandler.GetDriverStatus` | 各驱动 Kind 的资源数量和可用状态 |
| EventBus 状态 | `AdminHandler.GetEventBusStats` | EventBus 运行状态（placeholder） |
| 驱动监控页 | `web/admin/src/pages/dashboard/Drivers.tsx` | 驱动状态表格 + EventBus 状态面板 |
| Dashboard 容量 | Dashboard 页 | Progress 进度条展示各命名空间资源使用情况 |

## 新增文件清单

```
# 后端
pkg/models/audit_log.go                     # AuditLog 数据模型
pkg/handlers/admin_handler.go               # Admin API Handler（Stats/AuditLog/Bulk/Drivers）
pkg/handlers/audit_helper.go                # publishAudit() 辅助函数
pkg/middleware/admin.go                     # AdminOnly / SuperAdminOnly 中间件
pkg/extension/audit_adapter.go             # AuditAdapter（EventBus → DB）
cmd/api-server/admin_embed.go              # Go embed（build tag: admin_embed）
cmd/api-server/admin_noembed.go            # No-op fallback（无 embed 时）

# 前端
web/admin/package.json                      # 项目配置
web/admin/tsconfig.json                     # TypeScript 配置
web/admin/vite.config.ts                    # Vite 构建配置
web/admin/index.html                        # SPA 入口
web/admin/src/main.tsx                      # React 入口
web/admin/src/App.tsx                       # 路由 + QueryClient + ConfigProvider
web/admin/src/vite-env.d.ts                 # Vite 类型声明
web/admin/src/services/api.ts               # API 客户端（完整类型化）
web/admin/src/hooks/useAuth.ts              # 认证 Hook
web/admin/src/layouts/AdminLayout.tsx       # 后台布局（侧栏+顶栏+Outlet）
web/admin/src/pages/Login.tsx               # 登录页
web/admin/src/pages/dashboard/index.tsx     # Dashboard 总览
web/admin/src/pages/dashboard/Drivers.tsx   # 驱动监控页
web/admin/src/pages/resources/index.tsx     # 资源列表（通用，按 Kind 切换）
web/admin/src/pages/resources/ResourceDetail.tsx  # 资源详情 Drawer
web/admin/src/pages/resources/ResourceForm.tsx    # 资源创建 Modal
web/admin/src/pages/namespaces/index.tsx    # 命名空间管理
web/admin/src/pages/users/index.tsx         # 用户管理
web/admin/src/pages/audit/index.tsx         # 审计日志
```

## 修改文件清单

```
cmd/api-server/main.go                     # +AdminHandler 初始化 +Admin 路由组 +AuditAdapter +setupAdminStatic
pkg/db/database.go                          # AutoMigrate 增加 AuditLog
pkg/handlers/resource.go                    # Create/Update/Delete 增加 publishAudit()
pkg/handlers/namespace.go                   # AddMember/RemoveMember 增加 publishAudit()
Makefile                                    # +admin-install/admin-build/admin-dev/build-with-admin
```

## API 端点汇总

```
GET  /api/v1/admin/stats              # 资源统计（总数、按Kind分组、用户数、命名空间数、活跃租约数）
GET  /api/v1/admin/stats/capacity     # 容量概览（按命名空间聚合CPU/内存/GPU使用量）
GET  /api/v1/admin/stats/namespaces   # 命名空间资源计数
GET  /api/v1/admin/audit-logs         # 审计日志（分页+多维筛选）
POST /api/v1/admin/bulk/delete        # 批量删除资源
POST /api/v1/admin/bulk/move          # 批量迁移命名空间
GET  /api/v1/admin/drivers            # 驱动健康状态
GET  /api/v1/admin/eventbus/stats     # EventBus 队列状态
```

所有端点需 `Authorization: Bearer <token>`，且用户角色为 `admin` 或 `superadmin`。

## 构建与运行

```bash
# 开发模式（前后端分离）
make admin-dev    # 终端 1：前端 dev server（localhost:3000，proxy → 8081）
make run          # 终端 2：Go 后端

# 生产构建（单二进制，内嵌前端）
make build-with-admin
# → bin/one-system 包含 /admin 路由，直接访问 https://your-host/admin

# 仅后端（不含前端）
make build
```

## 架构关键决策

1. **Build Tag 隔离**：`//go:build admin_embed` 确保不含前端时也能正常编译
2. **审计通过 EventBus**：`AuditAdapter` 订阅 `audit.*` 事件，符合微内核扩展架构
3. **`publishAudit()` 辅助函数**：从 Gin context 提取 user_id/email/IP，与现有 `resource.*` 事件共存互不干扰
4. **HashRouter**：前端使用 `#` 路由，避免与后端路由冲突
5. **TanStack Query**：自动缓存、轮询刷新、乐观更新，Dashboard 每 30s 刷新

## 后续优化建议

- [ ] 前端 Code Splitting（`React.lazy`）减小首屏包体积
- [ ] 审计日志 CSV 导出端点
- [ ] 资源创建支持 Monaco Editor（YAML 高亮）
- [ ] 替换 `temporarySuperAdmins` 硬编码为数据库角色
- [ ] 驱动健康检查改为实际 ping 云 API
- [ ] 添加 WebSocket 实时推送审计事件到 Dashboard
