# Phase 3: 资源池自动发现与纳管

> **状态**: Implementation Spec
> **日期**: 2026-03-11
> **目标**: 自动发现 Incus 服务器上的 10 台实例，构建资源池，超管可查看和分配

---

## 一、背景与目标

OneSystem 当前资源管理是**被动模式**：用户先 `one apply` 声明资源 → EventBus 触发 Driver Reconcile → Driver 在 Provider 上创建/同步。

缺少**反向链路**：基础设施已存在的实例无法自动纳管。本次实现补全这一环。

### 目标

1. Incus 服务器上已有的 10 台实例自动发现并注册为 OneSystem 资源
2. 新增实例自动入池，删除实例自动标记 Terminated
3. 超管可跨 Namespace 查看全局资源，进行分配
4. 符合 MVP 架构原则：声明式 + 事件驱动 + 微内核扩展

---

## 二、核心设计

### 2.1 设计原则

**Pool Config 就是 Desired State，DiscoveryController 就是 Driver。**

```
超管声明 Pool Config（"我要纳管 Incus 上所有机器"）
    → Core 存入 DB
    → DiscoveryController 定时 Reconcile
    → 调用 Provider.ListInstances() 发现实例
    → 创建/同步 Resource → Status 回写 DB
    → EventBus 发布 discovery.found / discovery.lost
```

完全复用 MVP 的 `Spec → EventBus → Reconcile → Status` 模式。

### 2.2 架构图

```
┌──────────────────────────────────────────────────────┐
│                    OneSystem Core                      │
│                                                        │
│  ┌──────────┐     EventBus      ┌───────────────────┐ │
│  │ API/CLI  │ ──publish──►      │ Controller Manager │ │
│  │ one apply│                   │  - DockerDriver    │ │
│  └──────────┘                   │  - TeleportCtrl    │ │
│                                 │  + DiscoveryCtrl ◄─┤─┤── NEW
│  ┌──────────┐                   └────────┬──────────┘ │
│  │ DB (PG)  │◄──── save ────────────────┘             │
│  └──────────┘                                          │
└────────────────────────┬───────────────────────────────┘
                         │
               Provider.ListInstances()
                         │
               ┌─────────▼──────────┐
               │   Incus Server      │
               │   10+ instances     │
               └────────────────────┘
```

---

## 三、数据模型

### 3.1 资源池 = Namespace + Config

资源池不引入新 Kind。**一个 Namespace 就是一个池**，用 Config 存池的元数据和发现规则。

```yaml
apiVersion: v1
kind: Config
metadata:
  name: pool-config
  namespace: pool-gpu
  labels:
    respool.type: pool-config
spec:
  display_name: "GPU 计算资源池"
  description: "Incus 管理的 10 台 GPU 服务器"

  discovery:
    enabled: true
    provider: incus
    interval: 5m
    match:
      name_patterns:
        - "*"                     # 全部纳管
      # name_patterns:
      #   - "gpu-*"              # 或按名称前缀过滤
    defaults:
      kind: IncusInstance
      labels:
        pool: gpu
        env: prod
      spec:
        pricing:
          model: per_unit
          unit_price: 8
          currency: USDT
          unit: GPU-hour
        capacity:
          total: 1
          available: 1
          unit: instance
        availability:
          schedule: "24/7"
```

### 3.2 自动发现的资源

```yaml
apiVersion: v1
kind: IncusInstance
metadata:
  name: gpu-node-01              # = Incus instance name
  namespace: pool-gpu
  owner: system
  labels:
    managed-by: discovery
    provider: incus
    pool: gpu
spec:
  provider: incus
  instance_type: container       # container | vm
  image: ubuntu/22.04
  host:
    ip: 10.0.1.101
    ssh_port: 22
    ssh_user: root
  hardware:
    cpu: 8
    memory_mb: 32768
  pricing:
    model: per_unit
    unit_price: 8
    currency: USDT
    unit: GPU-hour
  capacity:
    total: 1
    available: 1
    unit: instance
  availability:
    schedule: "24/7"
status:
  phase: Running
  discovered_at: "2026-03-11T10:00:00Z"
  last_synced_at: "2026-03-11T10:05:00Z"
  incus_status: Running
```

---

## 四、DiscoveryController 设计

### 4.1 核心逻辑

```
每轮扫描:
  1. 查找所有 label respool.type=pool-config 的 Config
  2. 对每个启用 discovery 的 pool:
     a. 获取 Provider（如 incus）
     b. 调用 ListInstances()
     c. 按 match 规则过滤
     d. 对比 DB 中已有资源:
        - 新实例 → 创建 Resource + publish discovery.found
        - 已有实例 → 同步 status (phase, IP)
        - DB 有但 Provider 无 → 标记 Terminated + publish discovery.lost
     e. 更新 pool-config status (汇总信息)
```

### 4.2 EventBus 事件

| 事件 | 触发时机 | Payload |
|------|---------|---------|
| `discovery.found` | 发现新实例并创建资源 | `*models.Resource` |
| `discovery.lost` | 实例从 Provider 消失 | `*models.Resource` |
| `discovery.synced` | 单轮扫描完成 | `{pool, found, lost, synced, total}` |

### 4.3 状态同步字段

每轮同步更新:
- `status.phase` — 从 Provider 同步 (Running/Stopped/Error)
- `status.last_synced_at` — 最近同步时间
- `status.incus_status` — 原始 Provider 状态
- `spec.host.ip` — 从 Provider 获取（GetInstance）

---

## 五、超管跨 NS 查询

### 5.1 CLI: --all-namespaces / -A

```bash
one get incusinstance -A                    # 跨 NS 查看所有实例
one search cfg "label.respool.type:pool-config" -A  # 查看所有池
```

### 5.2 API: all_namespaces 参数

```
GET /api/v1/incusinstances?all_namespaces=true
POST /api/v1/resources/search  body: { all_namespaces: true, ... }
```

### 5.3 权限: system namespace admin = 超管

`system` namespace 的 admin/owner 角色视为超管，可跨 NS 查询。

---

## 六、CLI pool 便捷命令

```bash
one pool list                    # 列出所有资源池
one pool get <pool-ns>           # 查看池详情 + 资源列表
one pool discover <pool-ns>      # 手动触发一次发现
```

底层调用现有 API，是语法糖。

---

## 七、端到端流程

```
Step 1: 超管初始化
  one ns create pool-gpu
  one apply -f pool-config.yaml -n pool-gpu

Step 2: Discovery 自动运行（后台）
  DiscoveryController 扫描 pool-config
  → IncusProvider.ListInstances() → 发现 10 台
  → 逐台 GetInstance() 获取 IP
  → 创建 10 个 IncusInstance → pool-gpu NS
  → EventBus: discovery.found × 10

Step 3: 超管查看
  one get incusinstance -n pool-gpu
  NAME          STATUS    IP           CAPACITY   PRICE
  gpu-node-01   Running   10.0.1.101   1/1        8 USDT/GPU-hour
  ...（10 台）

Step 4: 超管分配
  one alloc create --resource incusinstance/gpu-node-01 \
    -n pool-gpu --amount 1 --unit instance \
    --consumer alice --duration 8h

Step 5: 自动过期回收
  LeaseExpiryChecker 检测 8h 到期 → auto release

Step 6: 持续发现
  Incus 新建第 11 台 → 下轮扫描自动入池
```

---

## 八、实施计划

| Step | 内容 | 文件 | 工作量 |
|------|------|------|--------|
| 1 | DiscoveryController | `pkg/controller/discovery.go` | 核心 |
| 2 | 集成到 API Server 启动 | `cmd/api-server/main.go` | 小 |
| 3 | --all-namespaces 支持 | CLI + API handlers | 中 |
| 4 | CLI pool 命令 | `cmd/one/commands/pool.go` | 中 |
| 5 | Incus Provider 增强 | `pkg/drivers/incus/incus.go` | 小 |
| 6 | 测试 | `pkg/controller/discovery_test.go` | 中 |

---

## 九、与现有架构的关系

| 现有组件 | 本次变更 |
|---------|---------|
| Driver/Provider 接口 | **不变**，复用 `ListInstances()` |
| EventBus | **不变**，新增 3 个 topic |
| Controller Manager | **扩展**，注册 DiscoveryController |
| Kind Registry | **不变**，复用 IncusInstance |
| Allocation + Capacity | **不变**，发现的资源自带 capacity |
| LeaseExpiryChecker | **不变**，自动回收 |
| OneQL | **不变**，spec/label 查询已支持 |
| Namespace RBAC | **扩展**，超管跨 NS |
