# ResPool v2 × OneSystem — 集成架构

> **状态**：v2 架构（取代 TLDR-respool-onesystem.md 中的 Adapter 设计）
> **日期**：2026-03-06
> **前置阅读**：[TLDR-respool-v2.md](TLDR-respool-v2.md) · OneSystem skill 文档

---

## 一、定位转变

```
v1（旧）: OneSystem Adapter
          ResPool Socialware ←→ OneSystem REST API
          双向同步：EventBus → State Cache / Hook → API 调用

v2（新）: onesystem cli 作为 Agent 工具插件
          @creator / @monitor / @cleaner 直接调用 one CLI
          OneSystem 无需修改，作为纯粹的工具后端
```

v2 的核心洞察：**不需要 Adapter，Agent 本身就是 Adapter**。Agent 加载 onesystem cli skill，就知道如何操作 OneSystem，不需要额外的中间层。

---

## 二、新的集成全景

```
┌──────────────────────────────────────────────────────────────┐
│  Tier 3: Socialware-app User                                  │
│  "@creator 请帮我创建一个 2U4G 的 ECS"                        │
├──────────────────────────────────────────────────────────────┤
│  Tier 2: Room respool-{user-id}-hq                           │
│  @creator  @monitor  @cleaner（EZAgent42 Identity）          │
│       ↓ 加载 onesystem cli skill                             │
│       ↓ 持有 OneSystem Bearer Token（Room Secret）           │
├──────────────────────────────────────────────────────────────┤
│  onesystem cli（工具层）                                      │
│  one apply / get / delete / ssh / ns / patch ...            │
├──────────────────────────────────────────────────────────────┤
│  OneSystem REST API                                          │
│  https://api.h2os.cloud/api/v1/                             │
├──────────────────────────────────────────────────────────────┤
│  OneSystem（基础设施 Source of Truth）                        │
│  PostgreSQL / KRM YAML / Namespace RBAC / EventBus          │
│  BMS / VM / Container / IncusInstance / ECS / Secret        │
└──────────────────────────────────────────────────────────────┘
```

---

## 三、Agent 与 OneSystem 的交互方式

### 3.1 接入模式选择

| 模式 | 描述 | 适用场景 | 成熟度 |
|------|------|---------|--------|
| `one` CLI | Agent 通过 Bash 工具运行 `one` 命令 | 交互式、人机协作 | **立即可用** |
| REST API | Agent 直接构造 HTTP 请求 | 程序化、全自动 Agent | 可用，略繁琐 |
| MCP Server | OneSystem 侧运行 MCP Server，Agent 通过工具调用 | AI Agent 原生体验 | 未来规划 |

**当前推荐：`one` CLI**，理由：
- onesystem skill 已完整覆盖 CLI 操作
- Claude Code 环境下 Agent 可直接通过 Bash 工具执行
- 人类可读的命令，方便调试和审计
- 无需额外开发

### 3.2 @creator 的 OneSystem 操作映射

| 用户意图 | @creator 执行 | one CLI 命令 |
|---------|--------------|-------------|
| 创建 ECS（2U4G） | 生成 KRM YAML → 提交 | `one apply -f ecs-2u4g.yaml -n {ns}` |
| 查询可用机器 | 搜索特定 spec | `one get machines` / `one search bms "spec.cpu>=4"` |
| 申请 SSH 访问 | 获取凭证 | `one ssh {name} --teleport` |
| 查看资源详情 | 读取 spec/status | `one get ecs {name} -o json` |
| 打标签 | 更新 metadata | `one label ecs {name} env=prod` |
| 跨 Namespace 转移 | 移动资源 | `one move ecs {name} --to {target-ns}` |

### 3.3 @monitor 的 OneSystem 操作映射

| 监控任务 | @monitor 执行 | one CLI 命令 |
|---------|--------------|-------------|
| 启动时盘点 | 列举所有资源 | `one get machines` / `one get ecs` / `one get vms` |
| 资源状态刷新 | 轮询或事件驱动 | `one get {kind} {name}` |
| 容量检查 | 聚合可用量 | `one get bms` + spec.capacity 字段解析 |
| 异常检测 | 检查 status 字段 | `one get {kind} -o json` → 解析 status.phase |

### 3.4 @cleaner 的 OneSystem 操作映射

| 清理任务 | @cleaner 执行 | one CLI 命令 |
|---------|--------------|-------------|
| 删除指定资源 | 确认 → 删除 | `one delete ecs {name}` |
| 清理过期 Allocation | 检查 lease → 删除 | `one get configs --label type=allocation` + 按需 delete |
| 移除成员权限 | Namespace 清理 | `one ns remove-member {ns} {user}` |
| 批量清理 | 按标签批量 | `one delete ecs --label env=temp` |

---

## 四、认证流程

OneSystem 使用 OneAuth OAuth2，Agent 需要持有 Bearer Token 才能调用 API / CLI。

```
install /respool 阶段：

@creator 启动
    │
    ▼ 汇报: "我已启动，需要你的登陆认证，请访问："
          login_url = https://api.h2os.cloud/auth/login?client_id=...
    │
    ▼ Tier 2 用户访问 login_url → 完成 OneAuth OAuth2
    │
    ▼ OneSystem 颁发 access_token + refresh_token
    │
    ▼ Tier 2 用户将 token 提供给 @creator
    │
    ▼ @creator 写入 Room Secret（SOPS 加密）:
      kind: Secret
      metadata:
        name: onesystem-token
        namespace: respool-{user-id}
      data:
        access_token: <encrypted>
        refresh_token: <encrypted>
    │
    ▼ @creator / @monitor / @cleaner 共享此 Secret 执行操作
    ▼ refresh_token 过期前自动刷新（POST /auth/refresh）
```

**安全约束**：
- Secret 的 owner 为 @creator Identity，非 owner 无法解密
- Tier 3 用户无法获取 Token，只能通过 @creator 间接操作资源
- @creator 在执行 Tier 3 请求前检查其 EZAgent42 Identity 在 Room 中的 Role

---

## 五、端到端操作示例

### 示例 A：Tier 3 用户创建 ECS

```
Tier 3 用户（在 respool-hq Room）:
  "@creator 请帮我创建一个2U4G的ECS，用于跑测试"

@creator（加载了 onesystem cli skill）:
  1. 检查 Tier 3 用户在 Room 中的 Role → 有 create 权限 ✓
  2. 检查 OneSystem 当前配额: one get configs quota-policy
  3. 生成 KRM YAML:
       kind: ECS
       metadata: { name: ecs-test-{uuid}, namespace: user-alice }
       spec: { cpu: 2, memory: 4, purpose: "test" }
  4. 执行: one apply -f ecs-test.yaml
  5. 等待就绪: one get ecs ecs-test-{uuid} → status.phase == Running
  6. 记录 Allocation: one apply -f allocation.yaml
       kind: Config
       metadata: { name: alloc-{uuid}, labels: { type: allocation } }
       spec: { resource: ecs-test-{uuid}, consumer: user-alice,
               created_at: ..., purpose: test }
  7. 回报 Room:
     "已为你创建 ECS: ecs-test-{uuid}
      IP: 10.0.1.5 | CPU: 2U | MEM: 4G | 状态: Running
      SSH: one ssh ecs ecs-test-{uuid}"

@monitor（收到 Room 消息）:
  → 更新本地资源台账，记录新增 ECS
```

### 示例 B：@monitor 发现异常

```
OneSystem EventBus 发出 resource.updated（BMS gpu-01 宕机）

@monitor（订阅 EventBus 或定期轮询）:
  one get bms gpu-01 → status.phase == Error

@monitor → 写入 Room:
  "告警：gpu-01 状态异常（Error）。
   当前有 2 个 Allocation 关联此资源。
   @cleaner 请检查是否需要触发清理流程。
   @{Tier2用户} 请关注。"

@cleaner:
  查询 Allocation 记录
  → 通知相关 Tier 3 用户资源不可用
  → 等待 Tier 2 指令决定是否清理
```

### 示例 C：Tier 2 配置 install /respool（对话片段）

```
/respool: 你好！我来帮你初始化资源池。请告诉我：
          1. 你的 OneSystem 域名是？
          2. 你需要管理哪类资源？（ECS / BMS / VM / Container）
          3. 默认 Namespace 是？

Tier 2:   域名: api.h2os.cloud
          资源类型: ECS 为主，偶尔用 BMS
          Namespace: team-devops

/respool: 好的，我将为你创建：
          @creator（管理 ECS + BMS，加载 onesystem cli）
          @monitor（监控所有资源）
          @cleaner（清理过期资源，需人工确认）

          正在孵化 Agents...

@creator: 你好，我是 @creator。我已准备好，
          请先完成 OneSystem 认证：
          https://api.h2os.cloud/auth/login?...

@monitor: 你好，我是 @monitor。正在扫描现有资源...
          team-devops namespace 现有：ECS ×3, BMS ×1

@cleaner: 你好，我是 @cleaner。待命中，
          当前无需清理的资源。
```

---

## 六、OneSystem 是否需要修改？

**结论：最小修改，可选扩展。**

| 功能需求 | OneSystem 现状 | 是否需要修改 |
|---------|--------------|------------|
| 资源 CRUD | 完备 | 不需要 |
| RBAC | 完备 | 不需要 |
| SSH 凭证 | 完备（Teleport） | 不需要 |
| EventBus | 完备 | 不需要 |
| 分配记录追踪 | 无专用 Kind | **推荐**：用 `Config` Kind 存储 Allocation 记录（零改动）或新增 `Allocation` Kind（正式扩展） |
| 容量/可用量字段 | resource spec 无此字段 | **推荐**：在 BMS/VM spec 中加 `capacity.available` 字段 |
| 定价字段 | 无 | **可选**：在 resource spec 中加 `pricing` 字段；简单场景由 @creator 本地管理 |

**最小起步**（零改动 OneSystem）：
- Allocation 记录存为 `Config` Kind，用 label 标记 `type: allocation`
- 容量和定价信息由 @monitor 在 Room 内维护台账（写入 Room Message）
- 上线即可验证核心工作流

**正式扩展**（OneSystem 加新 Kind）：
- 增加 `Allocation` Kind（参见 TLDR-respool.md §三.1）
- 增加 resource spec 的 `pricing` + `capacity` 字段
- 更结构化，便于 OneQL 查询和 EventBus 追踪

---

## 七、接入路线图

```
阶段 1（现在）: one CLI + onesystem skill
  · /respool Skill 文件引用 onesystem skill
  · @creator 通过 Bash 工具运行 one 命令
  · Allocation 记录用 Config Kind 临时存储
  · 验证核心对话流程

阶段 2（近期）: REST API + Allocation Kind
  · OneSystem 加 Allocation Kind + spec 字段扩展
  · @creator 直接调用 REST API（更稳定）
  · @monitor 订阅 EventBus（替代轮询）

阶段 3（远期）: OneSystem MCP Server
  · OneSystem 侧运行 MCP Server
  · 工具：discover_resources / create_allocation /
           report_usage / release_resource / get_cert
  · @creator 等 Agent 通过 MCP 工具调用，无需手写 HTTP
  · 最优 AI Agent 原生体验
```

---

*相关文档：[TLDR-respool-v2.md](TLDR-respool-v2.md) · [TLDR-respool.md](TLDR-respool.md)（v1 历史参考）*
*OneSystem API：见 onesystem skill 文档*
