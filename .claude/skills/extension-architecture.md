# OneSystem 扩展架构开发规范

## 概述

OneSystem 采用 **微内核 (Microkernel) + 扩展 (Extension/Plugin)** 架构。
新功能**必须**通过规定的扩展机制接入，**禁止**直接修改核心内核代码实现新业务逻辑。

核心原则：
- **Kernel 只做三件事**: 维护资源状态 (State)、管理密钥 (Secret)、分发事件 (Dispatch)
- **服务端新功能** → 走 **Extension + EventBus** 机制
- **客户端新功能** → 走 **Plugin (CLI 子命令)** 机制

---

## 1. 架构总览

```
OneSystem Kernel (pkg/handlers, pkg/db, pkg/secret, pkg/eventbus)
    │
    ├── [Server] Extension 机制 ──→ pkg/extension/ + pkg/eventbus/
    │       ├── Driver Extension: pkg/drivers/<name>/  (资源调和)
    │       └── Service Extension: extensions/<name>/  (独立服务)
    │
    └── [Client] Plugin 机制 ──→ cli/plugins/ + cmd/one/commands/
            └── CLI Plugin: one <subcommand>            (CLI 子命令)
```

---

## 2. 服务端扩展：Extension + EventBus

### 2.1 适用场景

| 新功能类型 | 接入方式 | 目录 |
|-----------|---------|------|
| 基础设施资源调和 (云/容器/VM) | Driver Extension | `pkg/drivers/<name>/` |
| GitOps 同步、IaC 执行 | Service Extension | `extensions/<name>/` |
| 响应资源创建/更新/删除事件 | EventBus 订阅者 | `pkg/extension/` 或各自包内 |

### 2.2 EventBus 接口 (必须遵守)

```go
// pkg/eventbus/interfaces.go
type Handler func(ctx context.Context, event interface{}) error

type Bus interface {
    Publish(ctx context.Context, topic string, event interface{}) error
    Subscribe(topic string, handler Handler) error
    Close() error
}
```

**标准事件 Topic 命名**:
```
resource.created   // 资源创建后
resource.updated   // 资源更新后
resource.deleted   // 资源删除后
```

### 2.3 Driver Extension 模式 (资源调和)

实现 `drivers.Driver` 接口，注册到 DriverManager，由内核在资源变更时自动调用。

**接口定义** (`pkg/drivers/interfaces.go`):
```go
type Driver interface {
    Name() string
    Reconcile(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error)
    Delete(ctx context.Context, resource *models.Resource) error
}
```

**新 Driver 实现模板** (`pkg/drivers/<name>/driver.go`):
```go
package <name>

import (
    "context"
    "github.com/h2os/onesystem/pkg/drivers"
    "github.com/h2os/onesystem/pkg/models"
)

type Driver struct {
    // 驱动所需的客户端/配置
}

func New(/* config */) *Driver {
    return &Driver{}
}

func (d *Driver) Name() string { return "<name>" }

func (d *Driver) Reconcile(ctx context.Context, resource *models.Resource) (*models.Resource, bool, error) {
    // 1. 检查 resource.Spec["provider"] 是否属于本 Driver
    // 2. 查询外部系统当前状态
    // 3. 对比 Spec 与实际状态，执行调和
    // 4. 更新 resource.Status，返回 (resource, changed, err)
    return resource, false, nil
}

func (d *Driver) Delete(ctx context.Context, resource *models.Resource) error {
    // 清理外部资源
    return nil
}

// 确保实现接口
var _ drivers.Driver = (*Driver)(nil)
```

**云服务 Provider 接口** (`pkg/drivers/provider.go`) - 适用于 IaaS：
```go
type Provider interface {
    Name() string
    CreateInstance(ctx context.Context, req CreateRequest) (*Instance, error)
    DeleteInstance(ctx context.Context, id string) error
    ListInstances(ctx context.Context) ([]Instance, error)
    GetInstance(ctx context.Context, id string) (*Instance, error)
    GetSSHInfo(ctx context.Context, id string) (*SSHInfo, error)
}
```
IaaS Provider 用 `drivers.NewGenericDriver(provider)` 包装后注册，**不重复实现 Driver 接口**。

### 2.4 Service Extension 模式 (独立逻辑)

对于不涉及资源调和、但需响应事件的复杂逻辑 (GitOps、IaC 执行等)，通过 EventBus 订阅：

```go
// extensions/<name>/<name>.go
package <name>

type Extension struct {
    bus eventbus.Bus
    // 其他依赖
}

func New(bus eventbus.Bus) *Extension {
    return &Extension{bus: bus}
}

// Register 在应用启动时注册订阅
func (e *Extension) Register() error {
    e.bus.Subscribe("resource.created", e.onResourceCreated)
    e.bus.Subscribe("resource.updated", e.onResourceUpdated)
    return nil
}

func (e *Extension) onResourceCreated(ctx context.Context, event interface{}) error {
    // 处理事件，执行扩展逻辑
    return nil
}
```

### 2.5 注册扩展 (启动入口)

在 `cmd/api-server/main.go` 或专用启动文件中注册，**不修改** handlers/db 核心逻辑：

```go
// 注册 Driver
manager.RegisterDriver(mydriver.New(config))

// 注册 Extension
ext := myextension.New(bus)
ext.Register()
```

### 2.6 禁止事项 (Server)

- **禁止**在 `pkg/handlers/` 中直接写业务驱动逻辑 (如直接调用云 SDK)
- **禁止**跳过 EventBus 直接耦合两个业务模块
- **禁止**在 Extension 中持久化保存 Secret 明文；需要凭证时从 Core 按需获取
- **禁止**修改 `pkg/eventbus/interfaces.go` 的接口定义；需切换实现时新建实现文件 (如 `memory.go` → `nats.go`)

---

## 3. 客户端扩展：CLI Plugin

### 3.1 适用场景

所有 `one` CLI 新子命令均通过 Plugin 机制接入：

| 示例 | 命令 | 实现位置 |
|------|------|---------|
| TUI 界面 | `one ui` | `cmd/one/commands/ui.go` |
| SSH 接入 | `one ssh` | `cmd/one/commands/ssh.go` |
| 未来: Runme | `one runme` | `cmd/one/commands/runme.go` |

### 3.2 CLI Plugin 实现模板

```go
// cmd/one/commands/<feature>.go
package commands

import (
    "github.com/h2os/onesystem/pkg/cli"
    "github.com/spf13/cobra"
)

func New<Feature>Command() *cobra.Command {
    cmd := &cobra.Command{
        Use:   "<feature>",
        Short: "简短描述",
        RunE: func(cmd *cobra.Command, args []string) error {
            // 1. 加载配置
            config, err := cli.LoadConfig()
            if err != nil {
                return err
            }
            ctx, err := config.GetCurrentContext()
            if err != nil {
                return err
            }

            // 2. 创建 API Client
            client := cli.NewClient(ctx.Server, ctx.AccessToken)

            // 3. 执行 Plugin 逻辑 (调用 pkg/<feature>/)
            _ = client
            return nil
        },
    }
    // 添加 flags
    cmd.Flags().String("example-flag", "", "示例参数")
    return cmd
}
```

### 3.3 注册 Plugin

在 `cmd/one/main.go` 的根命令中注册，**不修改**已有命令：

```go
rootCmd.AddCommand(commands.New<Feature>Command())
```

### 3.4 Plugin 核心逻辑分离

Plugin 的核心逻辑放在 `pkg/<feature>/` 下，命令文件仅负责解析参数和调用：

```
pkg/<feature>/
    model.go     // 业务逻辑
    <feature>.go // 对外接口
cmd/one/commands/
    <feature>.go // CLI 入口，薄层
```

### 3.5 禁止事项 (Client)

- **禁止**在 `cmd/one/commands/*.go` 中直接写大量业务逻辑；逻辑下沉到 `pkg/<feature>/`
- **禁止**CLI Plugin 直接访问数据库；必须通过 `cli.Client` 调用 API
- **禁止**CLI Plugin 自行管理 Secret；通过 API 获取所需数据

---

## 4. 决策树：新功能如何接入？

```
新功能需求
    │
    ├── 需要在服务端执行？
    │       │
    │       ├── 管理外部基础设施资源 (云/容器/VM)?
    │       │       └── → 实现 drivers.Driver 或 drivers.Provider
    │       │             放入 pkg/drivers/<name>/
    │       │
    │       └── 响应系统事件/执行后台任务?
    │               └── → EventBus 订阅 (Subscribe)
    │                     简单逻辑放 pkg/extension/<name>/
    │                     复杂独立服务放 extensions/<name>/
    │
    └── 需要在客户端执行？
            └── → CLI Plugin (cobra 子命令)
                  命令入口放 cmd/one/commands/<name>.go
                  核心逻辑放 pkg/<name>/
```

---

## 5. 代码规范

### 5.1 接口优先

```go
// 正确：依赖接口，不依赖具体实现
type MyExtension struct {
    bus eventbus.Bus // 接口
}

// 错误：依赖具体实现
type MyExtension struct {
    bus *eventbus.MemoryBus // 具体类型
}
```

### 5.2 Driver 注册方式

```go
// Phase 1/2 (编译进二进制，同进程)
manager.RegisterDriver(docker.NewDriver(dockerClient))

// Phase 3+ (独立进程，gRPC)
// 使用 Extension proto 接口通信，实现在独立二进制中
```

### 5.3 Event Payload 规范

```go
// 标准事件结构
type ResourceEvent struct {
    Topic      string                 // "resource.created"
    APIVersion string                 // "v1"
    Kind       string                 // "Machine"
    Name       string                 // 资源名
    Namespace  string                 // 命名空间
    Spec       map[string]interface{} // 资源 Spec
    // 注意：禁止在 Event 中传递解密后的 Secret 明文
}
```

---

### 2.7 ControllerManager Driver 路由

ControllerManager (`pkg/controller/manager.go`) 支持两种 Driver 路由方式：

**1. 通用路由（推荐）**: 按 `resource.Spec["provider"]` 字段匹配已注册 Driver
```go
// 资源中设置 spec.provider 即可自动路由到对应 Driver
spec:
  provider: oneapi   # → 路由到 Name()="oneapi" 的 Driver
```

**2. 兼容路由（遗留）**: 按 Kind 硬编码匹配（Container → docker, Machine → teleport）

新 Driver **必须**使用通用路由（spec.provider），不得修改 manager.go 添加新的 Kind 硬编码。

---

## 6. 现有扩展参考实现

| 扩展 | 类型 | 路径 | 说明 |
|------|------|------|------|
| Docker Driver | Server Driver | `pkg/drivers/docker/driver.go` | 容器生命周期调和 |
| Aliyun Driver | Server Provider | `pkg/drivers/aliyun/aliyun.go` | 阿里云 ECS 管理 |
| Incus Driver | Server Provider | `pkg/drivers/incus/incus.go` | 私有云容器/VM |
| Volcengine Driver | Server Provider | `pkg/drivers/volcengine/volcengine.go` | 火山引擎 |
| **OneAPI Driver** | **Server Driver** | `pkg/drivers/oneapi/driver.go` | **AI 通道/Token 声明式管理** |
| Incus Adapter | EventBus Adapter | `pkg/extension/incus_adapter.go` | NS→Incus 项目同步 |
| Teleport Adapter | EventBus Adapter | `pkg/extension/teleport_adapter.go` | NS→Teleport 角色同步 |
| SSHCA Adapter | EventBus Adapter | `pkg/extension/sshca_adapter.go` | 节点 host cert 签发 |
| Audit Adapter | EventBus Adapter | `pkg/extension/audit_adapter.go` | 全事件审计日志 |
| Agent Adapter | EventBus Adapter | `pkg/extension/agent_adapter.go` | NS 成员→节点用户同步 |
| **OneAPI Adapter** | **EventBus Adapter** | `pkg/extension/oneapi_adapter.go` | **AIToken 过期回收** |
| TUI Plugin | Client Plugin | `cmd/one/commands/ui.go` + `pkg/tui/` | 终端 UI |
| SSH Plugin | Client Plugin | `cmd/one/commands/ssh.go` + `pkg/sftp/` | SSH + SSHFS |

---

## 7. 参考资料

- [统一扩展架构设计](../../docs/MVP/OneSystem_Unified_Extension_Architecture.md)
- [EventBus 设计文档](../../docs/Phase1_Implementation/Event_Bus_Design.md)
- [Phase 1 实现总结](../../docs/Phase1_Implementation/Phase1_Summary.md)
- [Phase 2 实施计划](../../docs/Phase2/implementation_plan.md)
- EventBus 接口: `pkg/eventbus/interfaces.go`
- Driver 接口: `pkg/drivers/interfaces.go`
- Provider 接口: `pkg/drivers/provider.go`
