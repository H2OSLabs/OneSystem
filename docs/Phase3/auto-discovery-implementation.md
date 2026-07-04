# Phase 3: 资源池自动发现 — 实施报告

> **日期**: 2026-03-11
> **状态**: ✅ 实施完成
> **设计文档**: [auto-discovery-design.md](auto-discovery-design.md)

---

## 一、实施概览

| 项目 | 状态 | 文件 |
|------|------|------|
| 设计文档 | ✅ | `docs/Phase3/auto-discovery-design.md` |
| DiscoveryController | ✅ | `pkg/controller/discovery.go` |
| API Server 集成 | ✅ | `cmd/api-server/main.go` |
| --all-namespaces (API) | ✅ | `pkg/handlers/resource.go` |
| --all-namespaces (CLI Client) | ✅ | `pkg/cli/client.go` |
| --all-namespaces (CLI get -A) | ✅ | `cmd/one/commands/get.go` |
| CLI pool 命令 | ✅ | `cmd/one/commands/pool.go` |
| Incus Provider 增强 | ✅ | `pkg/drivers/incus/incus.go` |
| 单元测试 | ✅ | `pkg/controller/discovery_test.go`, `pkg/drivers/incus/incus_helpers_test.go` |
| 示例 YAML | ✅ | `examples/pool-config-gpu.yaml` |

---

## 二、变更文件清单

### 新增文件

| 文件 | 说明 |
|------|------|
| `pkg/controller/discovery.go` | DiscoveryController 核心实现（~330 行） |
| `pkg/controller/discovery_test.go` | 单元测试（17 个 test case） |
| `pkg/drivers/incus/incus_helpers_test.go` | Incus CPU/Memory 解析测试（12 个 test case） |
| `cmd/one/commands/pool.go` | CLI `one pool list/get` 命令 |
| `examples/pool-config-gpu.yaml` | GPU 资源池配置示例 |
| `docs/Phase3/auto-discovery-design.md` | 设计文档 |
| `docs/Phase3/auto-discovery-implementation.md` | 本报告 |

### 修改文件

| 文件 | 变更 |
|------|------|
| `cmd/api-server/main.go` | 启动 DiscoveryController，注册 Incus Provider |
| `cmd/one/main.go` | 注册 `pool` 子命令 |
| `cmd/one/commands/get.go` | 添加 `--all-namespaces` / `-A` 标志 |
| `pkg/handlers/resource.go` | `SearchResources` 和 `ListResources` 支持 `all_namespaces` 参数，`applyOwnerFilter` 处理跨 NS 逻辑 |
| `pkg/cli/client.go` | `ListResources` 和 `SearchResources` 支持 `namespace="*"` 传递 `all_namespaces=true` |
| `pkg/drivers/incus/incus.go` | `ListInstances` 增强：获取 IP、解析 CPU/Memory；新增 `parseIncusCPU`、`parseIncusMemoryMB` |

---

## 三、核心实现细节

### 3.1 DiscoveryController

**工作原理**：

```
                DiscoveryController.Start(ctx)
                        │
                   定时循环 (5min)
                        │
                ┌───────▼────────┐
                │ findPoolConfigs │  查找 label respool.type=pool-config 的 Config
                └───────┬────────┘
                        │
              ┌─────────▼──────────┐
              │ DiscoverPool(pool) │  每个 pool 独立扫描
              └─────────┬──────────┘
                        │
        ┌───────────────┼───────────────┐
        ▼               ▼               ▼
  ListInstances    filterInstances   对比 DB
   (Provider)      (name patterns)
        │               │               │
        └───────┬───────┘       ┌───────┴──────┐
                │               │              │
         新实例 → Create   已有 → Sync    消失 → Terminated
                │               │              │
                ▼               ▼              ▼
         EventBus:        Update DB      EventBus:
         discovery.found                 discovery.lost
```

**关键函数**：

| 函数 | 职责 |
|------|------|
| `Start(ctx)` | 后台循环，调用 `RunAll` |
| `RunAll(ctx)` | 查找所有 pool-config，逐个调用 `DiscoverPool` |
| `DiscoverPool(ctx, pool)` | 单池发现：List → Filter → Diff → Create/Sync/Terminate |
| `buildResource(inst, pool, discovery, provider, now)` | Instance → Resource 转换 |
| `syncResourceStatus(res, inst, now)` | 增量同步 phase/IP |
| `parseDiscoveryConfig(spec)` | 解析 pool-config 的 discovery 配置 |
| `filterInstances(instances, match)` | glob 模式过滤 |

### 3.2 --all-namespaces 实现

**API 侧**：
- `SearchResources` 接受 `all_namespaces: true` JSON 字段
- `ListResources` 接受 `?all_namespaces=true` query param
- `applyOwnerFilter` 检测 `_all_namespaces` sentinel：全局 admin 跳过 NS 过滤，非 admin 忽略

**CLI 侧**：
- `one get <type> -A` 设置 namespace 为 `"*"`
- Client 层将 `"*"` 转换为 `all_namespaces=true` API 参数

### 3.3 Incus Provider 增强

`ListInstances` 现在对每个实例：
1. 调用 `GetInstanceState()` 获取 IP 地址
2. 从 `ExpandedConfig` 解析 `limits.cpu` (支持 "4" 和 "0-3" 格式)
3. 从 `ExpandedConfig` 解析 `limits.memory` (支持 GiB/GB/MiB/MB 单位)

---

## 四、测试结果

### Discovery Controller 测试 (pkg/controller/)

```
=== RUN   TestParseDiscoveryConfig              --- PASS
=== RUN   TestParseDiscoveryConfig_Disabled      --- PASS
=== RUN   TestParseDiscoveryConfig_NoDiscovery   --- PASS
=== RUN   TestFilterInstances
  wildcard_matches_all       --- PASS
  gpu_prefix                 --- PASS
  multiple_patterns          --- PASS
  exact_match                --- PASS
  no_match                   --- PASS
  empty_patterns_matches_all --- PASS
=== RUN   TestSyncResourceStatus
  updates_phase              --- PASS
  updates_IP                 --- PASS
  no_change_returns_false    --- PASS
=== RUN   TestBuildResource                     --- PASS
=== RUN   TestInferInstanceType                 --- PASS
PASS (17/17)
```

### Incus Helpers 测试 (pkg/drivers/incus/)

```
=== RUN   TestParseIncusCPU
  simple_number  --- PASS
  range          --- PASS
  range_2-7      --- PASS
  empty          --- PASS
  no_key         --- PASS
=== RUN   TestParseIncusMemoryMB
  GiB            --- PASS
  GB             --- PASS
  MiB            --- PASS
  MB             --- PASS
  empty          --- PASS
  no_key         --- PASS
PASS (12/12)
```

### 编译检查

```
$ go build ./pkg/... ./cmd/...
(无错误)
```

---

## 五、使用指南

### 5.1 创建资源池

```bash
# 1. 创建池 namespace
one ns create pool-gpu

# 2. 应用池配置（启用自动发现）
one apply -f examples/pool-config-gpu.yaml -n pool-gpu
```

### 5.2 查看资源池

```bash
# 列出所有资源池（超管）
one pool list

# 查看池详情 + 资源列表
one pool get pool-gpu

# 跨 NS 查看所有 IncusInstance
one get incusinstance -A

# 按条件搜索可用资源
one get incusinstance -A -q "spec.capacity.available>=1"
```

### 5.3 分配资源

```bash
# 超管将实例分配给用户
one alloc create --resource incusinstance/gpu-node-01 \
  -n pool-gpu --amount 1 --unit instance \
  --consumer alice --duration 8h
```

### 5.4 Pool Config YAML 参考

```yaml
apiVersion: v1
kind: Config
metadata:
  name: pool-config
  namespace: pool-gpu
  labels:
    respool.type: pool-config          # 必须，DiscoveryController 靠此标签发现
spec:
  display_name: "GPU 计算资源池"
  discovery:
    enabled: true                       # 启用自动发现
    provider: incus                     # Provider 名称
    interval: 5m                        # 扫描间隔
    match:
      name_patterns: ["*"]             # glob 匹配，* = 全部
    defaults:
      kind: IncusInstance               # 创建的资源 Kind
      labels: { pool: gpu, env: prod }  # 自动标签
      spec:                             # 自动填充的 spec 字段
        pricing: { model: per_unit, unit_price: 8, currency: USDT, unit: GPU-hour }
        capacity: { total: 1, available: 1, unit: instance }
        availability: { schedule: "24/7" }
```

---

## 六、架构符合性

| 原则 | 本次实现 |
|------|---------|
| 声明式 | Pool Config = Desired State（"我要纳管这些机器"） |
| 事件驱动 | discovery.found / discovery.lost / discovery.synced 事件 |
| 微内核扩展 | DiscoveryController 作为 Controller Manager 的新 Extension |
| 不修改核心 | Driver/Provider/EventBus/Kind Registry 接口零变更 |
| 复用现有能力 | 复用 Provider.ListInstances()、Allocation 容量管理、LeaseExpiryChecker |

---

## 七、后续计划

| 项 | 优先级 | 说明 |
|----|--------|------|
| 生产部署验证 | P0 | 配置 Incus 环境变量，部署后验证 10 台自动入池 |
| TUI 资源池仪表盘 | P1 | Bubbletea TUI 展示池资源状态 |
| `one pool discover` 手动触发 | P1 | 需要新 API endpoint |
| 多 Provider 资源池 | P2 | 同一池关联多个 Provider |
| 资源池容量汇总 API | P2 | 聚合池内所有资源的 capacity |
