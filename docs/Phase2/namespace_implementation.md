# 资源隔离 (Group/Namespace) + EventBus 解耦实施计划

## 目标

1. **解决资源重名冲突** — 不同用户/团队可以拥有同名资源
2. **解耦 Incus/Teleport** — Core 不直接调用外部系统，通过 EventBus Adapter 松耦合
3. **支持资源共享** — 用户 A 的资源可分配给用户 B 使用

---

## Group vs Namespace 对比

| 维度 | Group 模式 | Namespace 模式 (K8s 式) |
|------|-----------|------------------------|
| **概念** | 用户所属的团队/组织 | 资源划分的逻辑空间 |
| **资源唯一键** | `kind + name + group` | `kind + name + namespace` |
| **谁拥有？** | 用户属于 Group | 资源属于 Namespace |
| **隔离语义** | 组织架构隔离 (人→组→资源) | 逻辑空间隔离 (资源→空间) |
| **灵活性** | 一个用户可属于多个 Group | 一个资源只属于一个 Namespace |
| **权限模型** | GroupAdmin 管理成员 | NamespaceAdmin 管理资源 |
| **Incus 映射** | Group → Incus Project ✅ | Namespace → Incus Project ✅ |
| **Teleport 映射** | Group → Teleport Role labels ✅ | Namespace → Teleport labels ✅ |
| **C端用户体验** | 熟悉(类似企业飞书/钉钉) | 不熟悉(K8s 概念) |
| **多租户** | 天然支持 | 需额外设计 |
| **默认空间** | `default` 组 (个人空间) | `default` namespace |

### 结论：**采用 Namespace 模式**

理由：
1. **extension-architecture skill 中 `ResourceEvent` 已定义 `Namespace` 字段** — 说明架构设计已预留
2. **与 K8s/KRM 生态一致** — OneSystem 采用 KRM 风格 YAML，Namespace 是自然延伸
3. **更灵活** — Namespace 是资源的属性，不强绑组织架构；未来可叠加 Group/Team 作为权限层
4. **Incus/Teleport 映射清晰** — `namespace` 作为统一 label 传递给所有外部系统

> [!IMPORTANT]
> 命名为 `namespace` 而非 `group`，但默认空间命名为 `default`，用户不指定时自动隔离到个人 namespace `user-<username>`。

---

## 架构设计

### 当前架构 (耦合)

```
API Handler ──→ CheckExists(kind, name)        # 全局唯一
           ──→ ctrlManager.RegisterDriver()     # 直接调 Driver
           ──→ bus.Publish("resource.created")   # 已有但未充分利用
```

### 目标架构 (解耦)

```
API Handler ──→ CheckExists(kind, name, namespace)  # namespace 内唯一
           ──→ bus.Publish("resource.created")       # 核心只发事件

EventBus ──→ IncusAdapter.OnResourceCreated()       # 可选，自动注册 Incus Project
         ──→ TeleportAdapter.OnResourceCreated()    # 可选，自动打 labels
         ──→ DockerAdapter.OnResourceCreated()      # 可选，容器调和
         ──→ ControllerManager.Reconcile()          # 现有 Driver 调和
```

---

## 资源共享设计

### 核心机制：Namespace 成员制

Namespace 本身就是共享单元。**共享资源 = 把用户加入 namespace**。

```
┌─────────────────────────────────────────────────┐
│  user-alice (个人 namespace)                     │
│    owner: alice, members: [alice]                │
│    resources: Secret/my-key, Server/dev-box      │
│    → 仅 alice 可见                               │
└─────────────────────────────────────────────────┘

┌─────────────────────────────────────────────────┐
│  team-infra (共享 namespace)                     │
│    owner: alice                                  │
│    members: [alice(admin), bob(editor)]           │
│    resources: BareMetalServer/nvidia-arm64-node   │
│    → alice 和 bob 都可访问                        │
└─────────────────────────────────────────────────┘
```

### 三种共享模式

| 模式 | CLI 操作 | 适用场景 |
|------|---------|---------|
| **Namespace 成员** | `one ns add-member team-infra bob --role editor` | 团队协作 (最常用) |
| **资源转移** | `one move Secret/my-key --to-ns team-infra` | 个人资源 → 共享空间 |
| **跨 NS 引用** | `spec.authSecret: team-infra/nvidia-node-secret` | 引用其他 NS 的 Secret |

### Namespace 角色

| 角色 | 查看 | 创建/更新 | 删除 | 管理成员 |
|------|-----|----------|------|---------|
| `viewer` | ✅ | ❌ | ❌ | ❌ |
| `editor` | ✅ | ✅ | ❌ | ❌ |
| `admin` | ✅ | ✅ | ✅ | ✅ |

### 场景：用户 A 分配资源给用户 B

```bash
# 1. 创建共享 namespace
one ns create team-infra

# 2. 移动资源到共享空间
one move BareMetalServer/nvidia-arm64-node --to-ns team-infra

# 3. 添加 B 为成员
one ns add-member team-infra bob --role editor
# → bob 现在可以 one get/apply/ssh 该 namespace 下的资源
```

### Namespace 数据模型

```go
// pkg/models/namespace.go (新文件)
type Namespace struct {
    Name    string            `gorm:"primaryKey"`
    Owner   string            `gorm:"not null"`
    Members []NamespaceMember `gorm:"foreignKey:Namespace"`
}

type NamespaceMember struct {
    Namespace string `gorm:"primaryKey"`
    UserID    string `gorm:"primaryKey"`
    Role      string `gorm:"not null"`  // viewer, editor, admin
}
```

### 与 Incus/Teleport 联动 (EventBus 驱动)

```
one ns add-member team-infra bob --role editor
  │
  ├─ EventBus → IncusAdapter:  给 bob 授权 Incus Project "team-infra"
  └─ EventBus → TeleportAdapter: 给 bob 分配 Role "team-infra-editor"
                                  (allow node_labels.namespace: team-infra)
```

---

## Proposed Changes

### Phase 1: Namespace 基础设施

---

#### [MODIFY] [resource.go](file:///d:/Work/h2os.cloud/OneSystem/pkg/models/resource.go)

- metadata JSONB 中增加 `namespace` 字段
- `GetNamespace()` helper 方法
- `BeforeCreate` hook 中设置默认 namespace

#### [MODIFY] [repository.go](file:///d:/Work/h2os.cloud/OneSystem/pkg/db/repository.go)

- `CheckExists(kind, name)` → `CheckExists(kind, name, namespace)`
- `GetByKindAndName(kind, name)` → `GetByKindAndName(kind, name, namespace)`
- `Delete(kind, name)` → `Delete(kind, name, namespace)`
- `List()` 增加 namespace 过滤
- DB 唯一约束: `CREATE UNIQUE INDEX ON resources (kind, (metadata->>'name'), (metadata->>'namespace'))`

#### [MODIFY] [resource.go](file:///d:/Work/h2os.cloud/OneSystem/pkg/handlers/resource.go)

- `CreateResource`: 从请求中提取 namespace，默认 `user-<username>`
- `GetResource`: 路由增加 namespace 参数
- `ListResources`: 过滤条件增加 namespace
- `one apply` 逻辑: 存在则更新 (Upsert)，仅限自己 namespace 内

#### [MODIFY] [auth.go](file:///d:/Work/h2os.cloud/OneSystem/pkg/middleware/auth.go)

- 中间件中设置 default namespace 到 context

---

### Phase 2: EventBus Adapter 解耦

---

#### [NEW] [incus_adapter.go](file:///d:/Work/h2os.cloud/OneSystem/pkg/extension/incus_adapter.go)

```go
type IncusAdapter struct {
    bus      eventbus.Bus
    provider *incus.IncusProvider
}

func (a *IncusAdapter) Register() {
    a.bus.Subscribe("resource.created", a.onCreated)
    a.bus.Subscribe("resource.deleted", a.onDeleted)
}

func (a *IncusAdapter) onCreated(ctx context.Context, event interface{}) error {
    resource := event.(*models.Resource)
    ns := resource.GetNamespace()
    // 确保 Incus Project 存在 (namespace → project)
    // 如果 resource.Kind == "VM" → 创建 Incus instance
    return nil
}
```

#### [NEW] [teleport_adapter.go](file:///d:/Work/h2os.cloud/OneSystem/pkg/extension/teleport_adapter.go)

```go
type TeleportAdapter struct {
    bus    eventbus.Bus
    client *teleport.Client
}

func (a *TeleportAdapter) Register() {
    a.bus.Subscribe("resource.created", a.onCreated)
}

func (a *TeleportAdapter) onCreated(ctx context.Context, event interface{}) error {
    resource := event.(*models.Resource)
    if resource.GetLabels()["teleport"] == "true" {
        // 注册 node 到 Teleport, labels 包含 namespace
    }
    return nil
}
```

#### [MODIFY] [main.go](file:///d:/Work/h2os.cloud/OneSystem/cmd/api-server/main.go)

- Adapter 通过 `Register()` 注册到 EventBus（可选启用）
- Driver 保持现有注册方式（兼容），但新功能通过 Adapter 扩展

---

### Phase 3: Namespace 管理 API + CLI

---

#### [NEW] [namespace.go](file:///d:/Work/h2os.cloud/OneSystem/pkg/handlers/namespace.go)

- `POST /api/v1/namespaces` — 创建 namespace
- `GET /api/v1/namespaces` — 列出当前用户可见的 namespaces
- `PUT /api/v1/namespaces/:name/members` — 添加成员
- `DELETE /api/v1/namespaces/:name` — 删除 namespace

#### [NEW] CLI 命令

- `one namespace create <name>` — 创建 namespace
- `one namespace list` — 列出 namespaces
- `one namespace use <name>` — 切换当前 namespace (存入 config)
- `one apply -f xxx.yaml -n <namespace>` — 指定 namespace

---

## 资源 YAML 设计

```yaml
apiVersion: v1
kind: BareMetalServer
metadata:
  name: nvidia-arm64-node
  namespace: team-infra        # ← 新增, 默认 user-<username>
  labels:
    env: prod
    teleport: "true"
spec:
  hostname: 180.152.69.206
  ssh:
    port: 22
    user: nvidia
    authSecret: nvidia-node-secret   # 同 namespace 内引用
```

---

## 外部系统映射

```
OneSystem                  Incus                    Teleport
─────────                  ─────                    ────────
namespace: team-infra  →   project: team-infra  →   node_labels:
                                                      namespace: team-infra

namespace: user-alice  →   project: user-alice  →   role: user-alice-access
                                                      allow:
                                                        node_labels:
                                                          namespace: user-alice
```

---

## 数据迁移

现有资源的 namespace 默认设为 `default`:

```sql
UPDATE resources
SET metadata = jsonb_set(metadata, '{namespace}', '"default"')
WHERE metadata->>'namespace' IS NULL;
```

---

## Verification Plan

### Automated Tests

```bash
# 单元测试: namespace 级别的 CheckExists
go test ./pkg/db/... -run TestCheckExistsWithNamespace

# 集成测试: 不同 namespace 同名资源
go test ./pkg/handlers/... -run TestCreateSameNameDifferentNamespace

# EventBus Adapter 测试
go test ./pkg/extension/... -run TestIncusAdapter
```

### Manual Verification

1. 两个用户分别创建同名 Secret → 不冲突
2. `one apply` 同名资源 → Upsert 更新自己的
3. `one namespace create team-infra` → 创建共享空间
4. 在共享 namespace 中创建资源 → 成员可见
5. 创建带 `teleport: true` 的资源 → Teleport Adapter 自动注册 node
