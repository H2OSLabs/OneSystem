# Namespace 资源隔离 + EventBus 解耦 — 实施结果

## 变更概览

| 阶段 | 文件 | 变更类型 |
|------|------|---------|
| P1 | `pkg/models/namespace.go` | 新增 - Namespace/NamespaceMember 数据模型 |
| P1 | `pkg/models/resource.go` | 修改 - 增加 `GetNamespace()` |
| P1 | `pkg/db/repository.go` | 修改 - CRUD 方法增加 namespace 参数 |
| P1 | `pkg/db/database.go` | 修改 - AutoMigrate + 唯一约束索引 |
| P1 | `pkg/handlers/resource.go` | 修改 - Upsert + namespace 隔离 |
| P2 | `pkg/extension/incus_adapter.go` | 新增 - Incus EventBus 适配器 |
| P2 | `pkg/extension/teleport_adapter.go` | 新增 - Teleport EventBus 适配器 |
| P2 | `cmd/api-server/main.go` | 修改 - 注册 Adapter + Namespace 路由 |
| P3 | `pkg/handlers/namespace.go` | 新增 - Namespace CRUD API |
| P3 | `cmd/one/commands/namespace.go` | 新增 - `one ns` CLI 命令 |
| P3 | `pkg/cli/config.go` | 修改 - Extra 字段 + Save() 方法 |

---

## 架构变更

### 资源唯一性

```
Before: kind + name          (全局唯一)
After:  kind + name + namespace  (namespace 内唯一)
```

DB 唯一约束:
```sql
CREATE UNIQUE INDEX idx_resources_kind_name_namespace
ON resources (LOWER(kind), (metadata->>'name'), (COALESCE(metadata->>'namespace', 'default')));
```

### EventBus 解耦

```
Core (handlers) ──publish──→ EventBus ──subscribe──→ IncusAdapter
                                      ──subscribe──→ TeleportAdapter
                                      ──subscribe──→ ControllerManager (existing)
```

Adapter 通过环境变量可选启用:
- `INCUS_HOST` → IncusAdapter
- `TELEPORT_PROXY_ADDR` → TeleportAdapter

### CreateResource 变更: Upsert

```
Before: 同名资源 → 409 Conflict
After:  同名资源 (同 namespace 同 owner) → 200 OK (更新)
```

---

## API 新增路由

| Method | Path | 说明 |
|--------|------|------|
| POST | `/api/v1/namespaces` | 创建 namespace |
| GET | `/api/v1/namespaces` | 列出用户可见的 namespaces |
| GET | `/api/v1/namespaces/:name` | 获取 namespace 详情 |
| POST | `/api/v1/namespaces/:name/members` | 添加成员 |
| DELETE | `/api/v1/namespaces/:name/members/:userId` | 移除成员 |
| DELETE | `/api/v1/namespaces/:name` | 删除 namespace |

## CLI 新增命令

```bash
one ns create <name>                           # 创建 namespace
one ns list                                     # 列出 namespaces
one ns get <name>                               # 查看详情
one ns add-member <ns> <user-id> --role editor  # 添加成员
one ns remove-member <ns> <user-id>             # 移除成员
one ns delete <name>                            # 删除
one ns use <name>                               # 切换当前 namespace
```

---

## 后续 TODO

- [ ] Incus/Teleport Adapter 中的 TODO 需接入实际 API
- [ ] `one apply -n <namespace>` 支持
- [ ] 跨 namespace Secret 引用权限校验
- [ ] `one move` 资源转移命令
- [ ] Namespace 成员权限检查集成到资源 CRUD 中间件
