# Phase 3 实施报告 — OneSystem 支持 ResPool v2

> **状态**：P0 + P1 + P2 已完成（OS-10 延后）
> **日期**：2026-03-10
> **分支**：`feat/phase2-auto-infra`

---

## 一、实施范围与进度

| 编号 | 变更项 | 优先级 | 状态 | 备注 |
|------|--------|--------|------|------|
| OS-01 | 新增 `Allocation` Kind | P0 | ✅ 完成 | Kind 注册 + Phase 状态机 |
| OS-02 | 资源 spec 扩展（pricing + capacity） | P0 | ✅ 完成 | 通过 JSONB 动态字段，零迁移 |
| OS-03 | Allocation 生命周期 EventBus 事件 | P1 | ✅ 完成 | 6 种事件全部实现 |
| OS-04 | 配额策略 Config + 配额检查 | P1 | ✅ 完成 | `max_active_allocations` 服务端强制执行 |
| OS-05 | OneQL 嵌套字段查询 | P1 | ✅ 完成 | `spec.pricing.unit_price<=10` 等 |
| OS-06 | CLI `one alloc` 子命令 | P1 | ✅ 完成 | 8 个子命令 |
| OS-07 | 容量自动更新 | P0 | ✅ 完成 | 事务原子扣减/恢复 |
| OS-08 | Allocation 结算计算 | P2 | ✅ 完成 | per_unit / fixed / tiered 三种模型 |
| OS-09 | Agent 专用认证流程 | P2 | ✅ 已满足 | 通过 native CLI 静默登录（`POST /oauth/native/cli`） |
| OS-10 | MCP Server | P2 | ⏳ 延后 | 远期规划，待 Phase 4 |
| — | OneQL `--sort` 排序 | P2 | ✅ 完成 | `--sort name:asc,spec.pricing.unit_price:desc` |
| — | Tiered 阶梯定价 | P2 | ✅ 完成 | 支持多级阶梯 tiers 配置 |
| — | lease.end 自动过期 | P2 | ✅ 完成 | `LeaseExpiryChecker` 后台定时扫描 |

---

## 二、变更文件清单

### 新增文件

| 文件 | 说明 |
|------|------|
| `pkg/models/allocation.go` | Phase 常量 + 状态机验证 (`ValidatePhaseTransition`) |
| `pkg/models/allocation_test.go` | 12 个状态机单元测试 |
| `pkg/handlers/allocation.go` | Allocation 业务逻辑（创建/更新/配额/容量/结算） |
| `cmd/one/commands/alloc.go` | CLI `one alloc` 子命令（8 个子命令） |
| `examples/bms-with-pricing.yaml` | BMS 资源示例（含 pricing + capacity） |
| `examples/allocation.yaml` | Allocation 资源示例 |

### 修改文件

| 文件 | 变更 |
|------|------|
| `pkg/models/kind_registry.go` | 注册 `Allocation` → `allocations` → alias `alloc` |
| `pkg/handlers/resource.go` | CreateResource/UpdateResource/DeleteResource 中插入 Allocation 钩子; SearchRequest 新增 namespace 字段 |
| `pkg/db/repository.go` | 新增 `GormDB()` 方法暴露事务支持; 新增 `buildJSONBAccessor()` 支持嵌套 JSONB 查询; `SearchWithSpecOperators` 添加 namespace 过滤 |
| `cmd/one/main.go` | 注册 `NewAllocCommand()` |
| `pkg/cli/client.go` | `SearchResources` 添加 namespace 参数 + Kind 解析 |
| `pkg/cli/interfaces.go` | `SearchResources` 接口签名添加 namespace |
| `pkg/cli/mock_client.go` | Mock 同步更新 |
| `cmd/one/commands/get.go` | `SearchResources` 调用传入 activeNS |

---

## 三、核心实现细节

### 3.1 Allocation Phase 状态机

```
pending ──► active ──► released ──► settled ⇌ disputed
```

- 不允许跳跃或回退（如 `released → active` 被拒绝）
- `require_manual_confirm=true` 时初始为 `pending`，否则直接 `active`
- 状态转换验证在服务端强制执行 (`models.ValidatePhaseTransition`)

### 3.2 容量原子管理 (OS-07)

```
创建 Allocation (→ active):
  BEGIN TX
    SELECT resource FOR UPDATE  -- 行级锁
    IF capacity.available < amount → 409 Conflict
    capacity.available -= amount
    INSERT allocation
  COMMIT

释放 Allocation (→ released):
  BEGIN TX
    capacity.available += amount (cap at total)
    UPDATE allocation
  COMMIT

删除 active Allocation:
  BEGIN TX
    capacity.available += amount
    DELETE allocation
  COMMIT
```

### 3.3 结算计算 (OS-08)

release 时自动执行：

```
per_unit:  invoice_amount = usage_reported × unit_price
fixed:     invoice_amount = unit_price
```

结果写入 `status.invoice_amount` 和 `status.invoice_currency`。

### 3.4 配额检查 (OS-04)

- 创建 Allocation 时检查 `Config/respool-quota-{consumer}`
- 当前实现 `max_active_allocations`：计算该 consumer 在 namespace 内的 active Allocation 数量
- 超额返回 `403 Forbidden`

### 3.5 OneQL 嵌套字段 (OS-05)

`buildJSONBAccessor("spec", "pricing.unit_price")` 生成：

```sql
spec->'pricing'->>'unit_price'
```

支持 `::numeric` 类型转换用于数值比较（`>=`, `<=`, `>`, `<`）。

### 3.6 EventBus 事件 (OS-03)

| 事件 | 触发时机 |
|------|---------|
| `allocation.created` | 创建 Allocation 后 |
| `allocation.activated` | pending → active |
| `allocation.released` | active → released |
| `allocation.settled` | released → settled |
| `allocation.disputed` | settled → disputed |
| `allocation.usage_updated` | usage_reported 变化时 |

### 3.7 CLI `one alloc` 子命令 (OS-06)

```bash
one alloc create   --resource bms/gpu-farm-01 --amount 4 --unit A100-hour --duration 2h --consumer alice
one alloc list     [--phase active] [--consumer alice]
one alloc get      <name>
one alloc usage    <name> --amount 2.5
one alloc release  <name> [--reason completed]
one alloc approve  <name>
one alloc settle   <name>
one alloc dispute  <name> [--reason "overcharged"]
```

- `create` 自动从资源 spec 复制 pricing
- `release` 服务端自动计算 invoice 并恢复 capacity
- Kind 别名自动解析（`bms` → `BareMetalServer`）

---

## 四、验收测试结果

### P0 验收（核心流程）

| 用例 | 描述 | 结果 |
|------|------|------|
| TC-OS-001 | 创建带 pricing 的 BMS，验证 spec.pricing.unit_price=8, capacity.available=8 | ✅ PASSED |
| TC-OS-002 | 创建 Allocation amount=4，验证 capacity 扣减到 4 | ✅ PASSED |
| TC-OS-003 | 容量不足时拒绝（available=4, requested=8 → 409） | ✅ PASSED |
| TC-OS-004 | 释放 Allocation，验证 capacity 恢复到 8 | ✅ PASSED |
| TC-OS-005 | Phase 状态机约束（released → active → 400） | ✅ PASSED |

### P1 验收（完整体验）

| 用例 | 描述 | 结果 |
|------|------|------|
| TC-OS-010 | `one alloc create --resource bms/gpu-farm-01 --amount 4` → 创建成功，pricing 自动复制 | ✅ PASSED |
| TC-OS-011 | OneQL `spec.pricing.unit_price<=10 spec.capacity.available>=4` → 返回匹配 BMS | ✅ PASSED |
| TC-OS-012 | EventBus 事件在 allocation 创建/释放/结算时正确触发 | ✅ PASSED |
| TC-OS-013 | 配额 `max_active_allocations=1`，超额创建返回 403 | ✅ PASSED |

### 补充验证

| 场景 | 结果 |
|------|------|
| 完整生命周期 create → usage(3.0) → release → settle → dispute → settle | ✅ PASSED |
| Invoice 计算: 3.0 × 8 = 24 USDT | ✅ PASSED |
| Capacity 恢复: release 后 4/8 → 8/8 | ✅ PASSED |
| 单元测试: 12 个状态机测试全部通过 | ✅ PASSED |

---

## 五、测试中发现并修复的问题

| 问题 | 原因 | 修复 |
|------|------|------|
| `invoice_amount=0` | `toFloat()` 不支持 string 类型（CLI patch 传值为 string） | 添加 `case string` 处理 |
| CLI `alloc create` 报 "resource not found" | resource_ref.kind 发送 alias("bms") 而非 Kind("BareMetalServer") | 添加 `models.ResourceToKind()` 解析 |
| OneQL spec 查询返回空 | `SearchResources` 未传 namespace，默认走个人命名空间 | 接口添加 namespace 参数 |
| `SearchWithSpecOperators` namespace 过滤缺失 | 该方法缺少 `case "namespace"` 处理 | 与 `List` 方法保持一致 |

---

## 六、P2 补充实施（2026-03-10）

### 6.1 OneQL `--sort` 排序参数

**语法**：`--sort field1:asc,field2:desc`

```bash
one get bms -q "spec.capacity.available>=4 --sort spec.pricing.unit_price:asc"
one get alloc -q "label.respool.phase:active --sort name:asc,created_at:desc"
```

- 支持 metadata 字段（name, owner, namespace, created_at, updated_at）
- 支持 spec 嵌套字段（spec.pricing.unit_price → `spec->'pricing'->>'unit_price'`）
- 支持 kind 字段
- 方向默认 asc，可选 desc
- 多字段排序用逗号分隔

**变更文件**：
- `pkg/oneql/parser.go` — `SortField` 类型、`parseSortFields`、`ToOrderClauses`、`buildSpecAccessor`
- `pkg/db/repository.go` — `List` 和 `SearchWithSpecOperators` 添加 `orderBy ...string` 变参
- `pkg/handlers/resource.go` — `SearchResources` 传递 sort clauses 到 repository

### 6.2 Tiered 阶梯定价模型

```yaml
pricing:
  model: tiered
  currency: USDT
  tiers:
    - up_to: 10
      unit_price: 5    # 前 10 单位 ×5
    - up_to: 50
      unit_price: 3    # 10-50 单位 ×3
    - unit_price: 1    # 50+ 单位 ×1 (无上限)
```

计算示例：usage=25 → 10×5 + 15×3 = 95 USDT

**变更文件**：
- `pkg/handlers/allocation.go` — `calculateTiered` 函数，`calculateAndSetInvoice` 新增 `case "tiered"`

### 6.3 lease.end 自动过期

`LeaseExpiryChecker` 后台定时扫描（默认 2 分钟间隔），自动释放 `spec.lease.end` 已过期的 active Allocation：
- 恢复引用资源的 capacity
- 计算 invoice
- 设置 `release_reason: "lease_expired"`
- 发布 `allocation.released` EventBus 事件

**变更文件**：
- `pkg/handlers/lease_expiry.go` — `LeaseExpiryChecker` 完整实现
- `cmd/api-server/main.go` — 注册 `go leaseChecker.Start(ctx)`

---

### 6.4 Agent 认证方案（OS-09）

已确认通过现有 OneAuth `POST /oauth/native/cli` 端点满足需求：
- Agent 使用专用账号 + `one login --username <agent> --password <secret>` 静默登录
- 无需浏览器，无需 Device Authorization Grant
- 运维层面创建限定权限的 Agent 账号即可

---

## 七、待办事项（延后）

| 编号 | 项目 | 说明 |
|------|------|------|
| OS-10 | MCP Server | 远期规划，待 Phase 4 |
