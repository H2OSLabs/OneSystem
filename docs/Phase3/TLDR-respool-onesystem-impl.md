# OneSystem 实施需求文档 — 支持 ResPool v2

> **状态**：Implementation Spec
> **日期**：2026-03-06
> **目标读者**：OneSystem 开发团队
> **上下文**：ResPool v2 将 OneSystem 作为资源管理后端，@creator/@monitor/@cleaner Agent 通过 `one` CLI 操作 OneSystem。本文档列出 OneSystem 需要实施的全部变更。

---

## 一、变更概览

```
优先级标注：
  P0 = 必须（阻塞 ResPool v2 核心流程）
  P1 = 重要（阻塞完整体验）
  P2 = 增强（提升效率，可延后）
```

| 编号 | 变更项 | 优先级 | 类型 | 工作量估算 |
|------|--------|--------|------|-----------|
| OS-01 | 新增 `Allocation` Kind | P0 | 数据模型 | 中 |
| OS-02 | 资源 spec 扩展（pricing + capacity） | P0 | 数据模型 | 小 |
| OS-03 | Allocation 生命周期 EventBus 事件 | P1 | EventBus | 小 |
| OS-04 | 配额策略 Config 模板 | P1 | 数据模型 | 小 |
| OS-05 | OneQL 扩展（支持 spec 嵌套字段查询） | P1 | 查询引擎 | 中 |
| OS-06 | CLI 扩展（allocation 子命令） | P1 | CLI | 中 |
| OS-07 | 容量自动更新（Allocation 创建/释放时） | P0 | 业务逻辑 | 中 |
| OS-08 | Allocation 结算计算 API | P2 | API | 小 |
| OS-09 | Agent 专用认证流程 | P2 | 认证 | 中 |
| OS-10 | MCP Server（远期） | P2 | 新组件 | 大 |

---

## 二、OS-01: 新增 `Allocation` Kind（P0）

### 需求描述

新增 `Allocation` 资源类型，用于追踪"谁在使用什么资源、多少量、多长时间、什么价格"。这是 ResPool v2 的核心数据结构。

### Schema 定义

```yaml
apiVersion: v1
kind: Allocation
metadata:
  name: string                    # 格式建议: alloc-{UUIDv7-short}
  namespace: string               # Consumer 的 namespace
  owner: string                   # 自动设为创建者（@creator Agent 或 Tier 2 用户）
  labels:
    respool.resource-kind: string  # 关联资源的 Kind（BareMetalServer/VM/ECS/...）
    respool.resource-name: string  # 关联资源的 name
    respool.provider: string       # Provider（资源所有者）
    respool.consumer: string       # Consumer（资源使用者）
    respool.phase: string          # 当前阶段（用于 OneQL 快速过滤）
spec:
  resource_ref:
    kind: string                  # [MUST] 关联资源的 Kind
    name: string                  # [MUST] 关联资源的 name
    namespace: string             # [MUST] 关联资源的 namespace
  amount:
    value: number                 # [MUST] 分配数量
    unit: string                  # [MUST] 单位（A100-hour, person-hour, post, GB, ...）
  lease:
    start: string                 # [MUST] RFC 3339 开始时间
    end: string | null            # [MAY] RFC 3339 结束时间，null = 手动释放
  pricing:
    model: string                 # [MUST] fixed | per_unit | tiered | negotiated
    unit_price: number            # [MUST] 创建时锁定，不随市场变化
    currency: string              # [MUST] USDT | CNY | USD | ...
    unit: string                  # [MUST] 计价单位
  purpose: string                 # [MAY] 用途描述
  require_manual_confirm: boolean # [MAY] 默认 false，true = 需要 Provider 手动确认
status:
  phase: string                   # [MUST] 枚举值见下方状态机
  usage_reported: number          # [MAY] 累计用量（Agent 定期更新）
  usage_unit: string              # [MAY] 用量单位
  invoice_amount: number | null   # [MAY] 结算金额（release 时计算）
  invoice_currency: string | null # [MAY] 结算币种
  released_at: string | null      # [MAY] 释放时间
  settled_at: string | null       # [MAY] 结算时间
  release_reason: string | null   # [MAY] completed | cancelled | timeout | exhausted
```

### 状态机（status.phase）

```
pending ──[Provider 确认/自动确认]──► active
active ──[Consumer 释放]──► released
active ──[用量耗尽]──► released
active ──[lease.end 到期]──► released
released ──[结算完成]──► settled
settled ──[争议]──► disputed
disputed ──[Auditor 解决]──► settled
```

### 注册到资源表

| Kind (body) | Resource (URL) | CLI 别名 |
|-------------|---------------|----------|
| `Allocation` | `allocations` | `alloc` |

### 验证规则

- [MUST] `spec.resource_ref` 引用的资源必须存在
- [MUST] `spec.amount.value` > 0
- [MUST] `spec.pricing.unit_price` >= 0
- [MUST] `spec.lease.start` 不早于当前时间 - 5min（容忍时钟偏差）
- [MUST] 如果 `spec.lease.end` 存在，`end` > `start`
- [MUST] `status.phase` 只能按状态机定义的方向转换（不可回退）
- [SHOULD] 创建 Allocation 时自动设置 `status.phase = pending`（或 `active` 如果 `require_manual_confirm = false`）

---

## 三、OS-02: 资源 spec 扩展（P0）

### 需求描述

在现有资源类型（BareMetalServer / VM / ECS / Container / IncusInstance）的 spec 中新增 `pricing` 和 `capacity` 字段，使 Agent 能通过 OneQL 发现可用资源及其价格。

### 新增字段

```yaml
# 追加到现有 Kind 的 spec schema 中（所有资源类型通用）
spec:
  # ... 现有字段不变 ...

  # ─── 新增：ResPool 相关字段 ───
  pricing:                          # [MAY] 不填表示不参与 ResPool 市场
    model: string                   # fixed | per_unit | tiered | negotiated
    unit_price: number
    currency: string
    unit: string                    # A100-hour, person-hour, vCPU-hour, ...
    negotiable: boolean             # 默认 false
  capacity:                         # [MAY] 不填表示不追踪容量
    total: number
    available: number               # 初始 = total，随 Allocation 创建/释放自动更新
    unit: string
  availability:                     # [MAY] 可用性信息
    schedule: string | null         # "24/7" | "weekdays-9-18" | cron 表达式 | null
    lead_time: string | null        # "0"（即时）| "30m" | "2h" | null
  require_manual_confirm: boolean   # [MAY] 默认 false，true 时 Allocation 创建后进入 pending 状态
```

### 兼容性

- [MUST] 这些字段都是 **可选的**（MAY），不影响现有资源的创建和使用
- [MUST] 没有 `pricing` 字段的资源不会出现在 ResPool 的资源搜索结果中
- [MUST] `capacity.available` 字段由系统自动维护（见 OS-07），用户手动设置的值在 Allocation 创建/释放时可能被覆盖

---

## 四、OS-03: Allocation 生命周期 EventBus 事件（P1）

### 需求描述

在现有 EventBus 上增加 Allocation 相关事件，@monitor Agent 可通过这些事件实时感知资源分配变化。

### 新增事件

| 事件 | 触发时机 | Payload |
|------|---------|---------|
| `allocation.created` | Allocation 创建后 | `*models.Resource` (kind=Allocation) |
| `allocation.activated` | phase: pending → active | `*models.Resource` + `previous_phase` |
| `allocation.released` | phase: active → released | `*models.Resource` + `release_reason` |
| `allocation.settled` | phase: released → settled | `*models.Resource` + `invoice_amount` |
| `allocation.disputed` | phase: settled → disputed | `*models.Resource` |
| `allocation.usage_updated` | status.usage_reported 变化 | `*models.Resource` + `previous_usage` + `current_usage` |

### 实现方式

复用现有 EventBus 架构。在 Allocation 的 CRUD handler 中，根据 `status.phase` 变化发出对应事件。

---

## 五、OS-04: 配额策略 Config 模板（P1）

### 需求描述

用 `Config` Kind 存储 ResPool 配额策略，@creator 在处理 Allocation 请求前查询配额。

### Schema

```yaml
apiVersion: v1
kind: Config
metadata:
  name: respool-quota-{entity}
  namespace: {target-namespace}
  labels:
    respool.type: quota
    respool.entity: {entity-id}
spec:
  max_active_allocations: number    # 该实体最大活跃 Allocation 数
  max_total_amount:                 # 按资源类型的总量上限
    compute: { value: number, unit: string }
    storage: { value: number, unit: string }
  max_budget_per_day:               # 按日预算上限
    amount: number
    currency: string
  allowed_resource_kinds:           # 允许使用的资源类型列表，空 = 不限
    - BareMetalServer
    - ECS
    - VM
```

### 查询方式

```bash
# @creator 查询某用户的配额
one get configs -n {namespace} --label respool.type=quota,respool.entity={user}
```

---

## 六、OS-05: OneQL 扩展（P1）

### 需求描述

当前 OneQL 支持 `spec.<key>` 的简单字段查询。ResPool Agent 需要查询嵌套字段和进行更复杂的过滤。

### 需要支持的查询示例

```bash
# 发现可用的 compute 资源（有 pricing 且 available > 0）
one search bms "spec.pricing.model:per_unit spec.capacity.available>=4"

# 查找某用户的活跃 Allocation
one search alloc "label.respool.consumer:alice label.respool.phase:active"

# 查找即将到期的 Allocation（lease.end 在未来 1 小时内）
one search alloc "spec.lease.end<=2026-03-06T11:00:00Z label.respool.phase:active"

# 按价格排序（如果支持）
one search bms "spec.pricing.currency:USDT" --sort spec.pricing.unit_price
```

### 最小实现要求

- [MUST] 支持 `spec.pricing.*` 和 `spec.capacity.*` 嵌套字段的 `:`, `>=`, `<=` 操作
- [MUST] 支持 `label.respool.*` 前缀查询
- [SHOULD] 支持 `spec.lease.end` 时间比较
- [MAY] 支持 `--sort` 参数

---

## 七、OS-06: CLI 扩展 — allocation 子命令（P1）

### 需求描述

为 `one` CLI 添加 Allocation 快捷操作，简化 Agent 的常用流程。

### 新增命令

```bash
# ─── 创建 Allocation ───
one alloc create \
  --resource bms/gpu-farm-01 \
  --amount 4 --unit A100-hour \
  --duration 2h \
  --consumer alice \
  --purpose "LLM inference"
# 自动生成 Allocation YAML，设置 pricing（从资源 spec.pricing 复制），提交

# ─── 查看 Allocation ───
one alloc list                              # 当前 namespace 的所有 Allocation
one alloc list --phase active               # 仅活跃
one alloc list --consumer alice             # 按消费者过滤
one alloc get alloc-xxx                     # 单个详情

# ─── 更新用量 ───
one alloc usage alloc-xxx --amount 2.5
# PATCH allocations/alloc-xxx { status: { usage_reported: 2.5 } }

# ─── 释放 ───
one alloc release alloc-xxx --reason completed
# PATCH allocations/alloc-xxx {
#   status: { phase: released, released_at: now,
#             release_reason: completed } }
# 自动计算 invoice_amount = usage_reported * unit_price
# 自动恢复 resource.spec.capacity.available

# ─── 确认（Provider 手动审批） ───
one alloc approve alloc-xxx
# PATCH allocations/alloc-xxx { status: { phase: active } }

# ─── 结算 ───
one alloc settle alloc-xxx
# PATCH allocations/alloc-xxx { status: { phase: settled, settled_at: now } }

# ─── 争议 ───
one alloc dispute alloc-xxx --reason "usage mismatch"
# PATCH allocations/alloc-xxx { status: { phase: disputed } }
```

### 实现方式

所有 `one alloc` 命令底层调用现有 REST API（`POST/GET/PATCH /api/v1/allocations`），是语法糖。

---

## 八、OS-07: 容量自动更新（P0）

### 需求描述

当 Allocation 创建或释放时，自动更新关联资源的 `spec.capacity.available`。

### 触发规则

```
Allocation 创建（phase → active）:
  resource.spec.capacity.available -= allocation.spec.amount.value
  如果 available < 0 → 拒绝创建 Allocation，返回错误

Allocation 释放（phase → released）:
  resource.spec.capacity.available += allocation.spec.amount.value
  如果 available > total → 修正为 total（防止溢出）
```

### 实现要点

- [MUST] 在 Allocation 的 Create handler 中，先检查 `capacity.available >= amount`，不满足则返回 `409 Conflict`
- [MUST] 使用数据库事务保证 Allocation 创建与 capacity 扣减的原子性
- [MUST] 在 Allocation 的 PATCH handler 中，phase 变为 `released` 时恢复 capacity
- [SHOULD] 发出 `resource.updated` EventBus 事件（@monitor 可感知）

---

## 九、OS-08: Allocation 结算计算（P2）

### 需求描述

当 Allocation 被 release 时，系统自动计算结算金额并写入 `status.invoice_amount`。

### 计算规则

```python
# per_unit 模型
invoice_amount = usage_reported * unit_price

# fixed 模型
invoice_amount = unit_price  # 无论用多少

# tiered 模型（未来扩展）
# 按 pricing.params.tiers 阶梯计算
```

### 实现方式

在 `one alloc release` 或 PATCH `status.phase=released` 时自动计算：

```go
func calculateInvoice(alloc *models.Resource) float64 {
    pricing := alloc.Spec["pricing"]
    usage := alloc.Status["usage_reported"]

    switch pricing["model"] {
    case "per_unit":
        return usage * pricing["unit_price"]
    case "fixed":
        return pricing["unit_price"]
    default:
        return 0 // 未知模型不计算
    }
}
```

- [MUST] `release` 时自动计算并写入 `status.invoice_amount` 和 `status.invoice_currency`
- [MAY] 提供独立 API: `POST /api/v1/allocations/{name}/calculate` 预览账单（不实际结算）

---

## 十、OS-09: Agent 专用认证流程（P2）

### 需求描述

当前 OneSystem 认证通过 OneAuth OAuth2，需要用户在浏览器中完成。ResPool v2 的 @creator Agent 需要一种无需人工交互的认证方式（或至少简化交互）。

### 方案选项

#### 方案 A：Device Authorization Grant（推荐）

```
@creator 启动 → 向 OneAuth 请求 device_code + user_code
  → 在 Room 中发 Message: "请在浏览器打开 {verification_url} 输入代码 {user_code}"
  → Tier 2 用户完成验证
  → @creator 轮询获取 access_token
  → 存入本地 ~/.one/token
```

- 符合 OAuth2 Device Authorization Grant (RFC 8628)
- 用户体验好：只需在任意设备打开 URL + 输入代码
- 适合无浏览器环境的 Agent

#### 方案 B：Service Account Token

```
OneSystem 管理员为 @creator 创建 Service Account
  → 颁发长期 API Token（scope 受限）
  → Tier 2 用户在 install /respool 时提供此 Token
  → 存入本地 ~/.one/token
```

- 更简单，但安全性稍弱（长期 Token）
- 适合内部部署、信任环境

#### 方案 C：复用 Tier 2 用户 Token（当前可用）

```
Tier 2 用户执行 one login → ~/.one/token
@creator 同机运行 → 共享 ~/.one/token
```

- 零开发成本
- 限制：@creator 必须和 Tier 2 用户在同一台机器
- 限制：@creator 以 Tier 2 用户身份操作（审计粒度较粗）

### 建议

P0 阶段使用**方案 C**（零成本），P1 阶段实施**方案 A**（Device Authorization Grant），P2 阶段考虑**方案 B**（Service Account）用于自动化场景。

---

## 十一、OS-10: MCP Server（P2，远期）

### 需求描述

为 OneSystem 提供 MCP（Model Context Protocol）Server，使 AI Agent 能通过结构化工具调用操作 OneSystem，而不是构造 CLI 命令或 HTTP 请求。

### 工具定义

```yaml
tools:
  - name: onesystem_list_resources
    description: "列出指定类型的资源"
    parameters:
      kind: { type: string, required: true }
      namespace: { type: string }
      query: { type: string, description: "OneQL 查询" }
    returns: { type: array, items: Resource }

  - name: onesystem_get_resource
    description: "获取单个资源详情"
    parameters:
      kind: { type: string, required: true }
      name: { type: string, required: true }
      namespace: { type: string }
    returns: { type: Resource }

  - name: onesystem_create_resource
    description: "创建资源（支持所有 Kind）"
    parameters:
      resource: { type: Resource, required: true }
    returns: { type: Resource }

  - name: onesystem_create_allocation
    description: "创建资源分配"
    parameters:
      resource_kind: { type: string, required: true }
      resource_name: { type: string, required: true }
      amount: { type: number, required: true }
      unit: { type: string, required: true }
      duration: { type: string }
      consumer: { type: string }
      purpose: { type: string }
    returns: { type: Resource }  # Allocation

  - name: onesystem_update_usage
    description: "更新 Allocation 用量"
    parameters:
      allocation_name: { type: string, required: true }
      usage: { type: number, required: true }
    returns: { type: Resource }

  - name: onesystem_release_allocation
    description: "释放 Allocation 并触发结算"
    parameters:
      allocation_name: { type: string, required: true }
      reason: { type: string, enum: [completed, cancelled, timeout] }
    returns: { type: Resource }

  - name: onesystem_request_ssh_cert
    description: "申请 SSH 证书"
    parameters:
      node: { type: string, required: true }
      ttl: { type: string, default: "8h" }
      logins: { type: array, items: string }
    returns: { type: object, properties: { cert, private_key, expires_at } }

  - name: onesystem_search
    description: "OneQL 搜索"
    parameters:
      kind: { type: string, default: "*" }
      query: { type: string, required: true }
      sort: { type: string }
    returns: { type: array, items: Resource }
```

### 技术实现

- Go 实现，作为 OneSystem API Server 的 sidecar 或内嵌模块
- 监听 stdio 或 HTTP+SSE（符合 MCP 传输协议）
- 内部调用 OneSystem REST API
- 认证通过启动参数注入 Token 或复用 `~/.one/token`

---

## 十二、实施优先级路线图

```
Phase 1（P0 — 打通核心流程）:
  OS-01  新增 Allocation Kind          ← 必须先有数据结构
  OS-02  资源 spec 扩展                ← 必须有 pricing/capacity 字段
  OS-07  容量自动更新                   ← 必须保证容量一致性

  完成后可验证:
    one apply -f bms-gpu.yaml（含 pricing + capacity）
    one alloc create --resource bms/gpu-01 --amount 4 --unit A100-hour
    → capacity.available 自动扣减
    one alloc release alloc-xxx
    → capacity.available 自动恢复

Phase 2（P1 — 完整体验）:
  OS-03  Allocation EventBus 事件      ← @monitor 需要实时感知
  OS-04  配额策略 Config               ← @creator 需要检查配额
  OS-05  OneQL 扩展                    ← Agent 需要复杂查询
  OS-06  CLI allocation 子命令         ← Agent 常用操作的语法糖

  完成后可验证:
    one alloc list --phase active --consumer alice
    one search bms "spec.pricing.currency:USDT spec.capacity.available>=2"
    @monitor 通过 EventBus 实时收到 allocation.created 事件

Phase 3（P2 — 增强）:
  OS-08  结算计算 API                  ← 自动化结算
  OS-09  Agent 专用认证                ← Device Auth Grant
  OS-10  MCP Server                    ← AI 原生体验
```

---

## 十三、验收标准

### P0 验收（核心流程打通）

```
TC-OS-001: 创建带 pricing 的 BareMetalServer
  GIVEN  one login 成功
  WHEN   one apply -f bms-with-pricing.yaml
         bms-with-pricing.yaml 包含 spec.pricing 和 spec.capacity
  THEN   one get bms gpu-farm-01 → spec.pricing.unit_price == 8
         one get bms gpu-farm-01 → spec.capacity.available == 8

TC-OS-002: 创建 Allocation 并自动扣减容量
  GIVEN  bms gpu-farm-01: capacity.available == 8
  WHEN   one apply -f allocation.yaml
         allocation.yaml: resource_ref=bms/gpu-farm-01, amount=4
  THEN   one get alloc alloc-001 → status.phase == active
         one get bms gpu-farm-01 → spec.capacity.available == 4

TC-OS-003: 容量不足时拒绝 Allocation
  GIVEN  bms gpu-farm-01: capacity.available == 4
  WHEN   one apply -f allocation-8.yaml (amount=8)
  THEN   返回 409 Conflict: "insufficient capacity: available=4, requested=8"

TC-OS-004: 释放 Allocation 并恢复容量
  GIVEN  alloc-001: active, amount=4, resource=bms/gpu-farm-01
  WHEN   PATCH /allocations/alloc-001
         { status: { phase: released, released_at: now, release_reason: completed } }
  THEN   one get alloc alloc-001 → status.phase == released
         one get bms gpu-farm-01 → spec.capacity.available == 8

TC-OS-005: Allocation phase 状态机约束
  GIVEN  alloc-001: status.phase == released
  WHEN   PATCH { status: { phase: active } }
  THEN   返回 400 Bad Request: "invalid phase transition: released → active"
```

### P1 验收（完整体验）

```
TC-OS-010: allocation 子命令
  WHEN   one alloc create --resource bms/gpu-farm-01 --amount 4 --unit A100-hour --duration 2h
  THEN   Allocation 创建成功，pricing 自动从资源 spec 复制

TC-OS-011: OneQL 嵌套字段查询
  WHEN   one search bms "spec.pricing.unit_price<=10 spec.capacity.available>=4"
  THEN   返回匹配的 BMS 列表

TC-OS-012: EventBus allocation 事件
  GIVEN  注册 allocation.created 事件监听
  WHEN   one alloc create ...
  THEN   收到 allocation.created 事件，payload 包含完整 Allocation 资源

TC-OS-013: 配额检查
  GIVEN  Config respool-quota-alice: max_active_allocations=2
         alice 当前有 2 个 active Allocation
  WHEN   one alloc create --consumer alice ...
  THEN   返回 403: "quota exceeded: max_active_allocations=2, current=2"
```

---

## 十四、注意事项

### 向后兼容

- 所有新增字段（pricing, capacity, availability）均为可选，不影响现有资源
- `Allocation` 是全新 Kind，不影响已有 Kind
- CLI `one alloc` 是新增子命令，不修改现有命令

### 数据库迁移

- [MUST] Allocation Kind 需要在 PostgreSQL 资源表中注册
- [MUST] 现有资源的 spec JSON schema 需要支持新字段（JSON 列，无需 DDL 变更）
- [SHOULD] 添加索引: `label.respool.phase`, `label.respool.consumer`（加速 OneQL 查询）

### 安全

- [MUST] Allocation 的 RBAC 继承 Namespace 级别：Consumer namespace 内的 editor 可创建 Allocation
- [MUST] capacity 自动更新必须在数据库事务内完成（防止并发超卖）
- [MUST] `status.phase` 转换必须验证合法性（不允许跳跃或回退）

---

*相关文档：[TLDR-respool-v2.md](TLDR-respool-v2.md) · [TLDR-respool-onesystem-v2.md](TLDR-respool-onesystem-v2.md)*
