# Phase 2 实施与验收报告

**日期**: 2026-02-05
**状态**: 验收阶段

## 1. 实施状态总览

### 1.1 基础设施层 (Drivers)
| 组件 | 状态 | 实现细节 | 备注/Mock |
| :--- | :--- | :--- | :--- |
| **阿里云 (Aliyun)** | ✅ 完成 | `pkg/drivers/aliyun` <br> 基于 `aliyun-sdk-go/ecs` | 完整实现了 创建/删除/列表/详情/SSH信息获取。 |
| **火山引擎 (Volcengine)** | ✅ 完成 | `pkg/drivers/volcengine` <br> 基于 `volcengine-go-sdk` | 完整实现。 |
| **Incus (私有云)** | ✅ 完成 | `pkg/drivers/incus` <br> 基于 `lxc/incus/client` | 支持系统容器与虚拟机。已启用嵌套 Docker 支持。 |
| **天翼云 (CTYun)** | 🚧 Stub | `pkg/drivers/ctyun` | **STUB (占位)**。`CreateInstance` 返回错误。因 SDK 以来解析问题暂时搁置。 |

### 1.2 控制面 (RBAC & Policy)
| 组件 | 状态 | 实现细节 | 备注/Mock |
| :--- | :--- | :--- | :--- |
| **RBAC 模型 (AccessBinding)** | ✅ 完成 | `pkg/models/access_binding.go` | 符合 KRM 规范的资源模型。 |
| **策略引擎 (Policy Engine)** | ✅ 完成 | `pkg/policy/engine.go` | 生产环境：Postgres JSONB 优化查询。<br> **测试环境**：SQLite 内存过滤回退机制。 |
| **OneAuth API** | ✅ 完成 | `pkg/handlers/policy.go` | `POST /api/internal/policy/evaluate`。 |
| **Consent Hook** | ⚠️ 部分完成 | `pkg/middleware/auth.go` | FIXME: 等待 Hydra 完整集成，目前使用硬编码的默认角色逻辑。 |

### 1.3 Teleport 集成
| 组件 | 状态 | 实现细节 | 备注/Mock |
| :--- | :--- | :--- | :--- |
| **控制器 (Controller)** | ✅ 完成 | `pkg/controller/teleport` | 监听 `Machine` 资源并同步 Label 到 Teleport。 |
| **tctl 交互**| 🚧 Stub | `controller.go` | `ExecTctl` 方法已实现，但 `Reconcile` 循环中目前**仅打印日志**，以避免在开发环境中因缺少 `tctl` 报错。 |

### 1.4 客户端体验 (TUI)
| 组件 | 状态 | 实现细节 | 备注/Mock |
| :--- | :--- | :--- | :--- |
| **one ui** | ✅ 完成 | `pkg/tui`, `cmd/one/commands/ui.go` | 基于 Bubbletea 库构建的终端界面。 |
| **数据源** | 🚧 Mock | `pkg/tui/app.go` | **MOCK 数据**。MVP 阶段为了演示 UI 交互，返回了固定的 3 台机器列表。需对接 `cli.Client`。 |
| **SSHFS** | ✅ 完成 | `pkg/sftp`, `cmd/one/commands/ssh.go` | 完整实现的 反向隧道 + SFTP Server + Windows `subst` 本地映射支持。 |

---

## 2. Mock 与 Stub 清单 (技术债务)

本节详细列出所有在生产发布前需要解决的技术债务和 Mock 代码。

1.  **天翼云驱动 (CTYun Driver)**: `pkg/drivers/ctyun/ctyun.go`
    *   **原因**: Go Mod 依赖冲突。
    *   **行动**: 等待 SDK 更新或进行 Fork 修复。

2.  **TUI 数据源**: `pkg/tui/app.go`
    *   **原因**: MVP 阶段优先关注 UI 交互逻辑。
    *   **行动**: 将 `cli.Client` 注入 `tui.Model` 并调用 `ListResources` 获取真实数据。

3.  **Teleport 执行**: `pkg/controller/teleport/controller.go`
    *   **原因**: 开发环境缺少 `tctl` 二进制文件和认证信息。
    *   **行动**: 在部署了 Teleport 的环境中，取消 `Reconcile` 循环中对 `ExecTctl` 调用的注释。

4.  **Auth 中间件默认值**: `pkg/middleware/auth.go`
    *   **原因**: OneAuth 集成主要依赖外部 (Hydra) 配置。
    *   **行动**: 验证生产环境中 OneAuth Proxy 是否正确填充了 `X-User` 头。

---

## 3. 插件与扩展架构审查 (Plugin vs Extension)

基于 [Micro-Kernel + Plugins 设计文档](docs/Phase1_Summary.md) 的审查结果：

- **驱动 (Drivers - Aliyun/Incus)**: 在 Phase 2 中作为 **核心模块 (Core Modules)** 实现 (编译进二进制)。
    - *设计符合度*: 与"动态插件"设计略有偏差，但在 MVP 阶段为了稳定性是可接受的。
    - *未来规划*: 如果二进制体积过大，应重构为 go-plugin (gRPC) 模式。
- **TUI (`one ui`)**: 实现为 **CLI 扩展 (CLI Extension)** (子命令)。**符合设计**。
- **Teleport 控制器**: 实现为 **核心控制器 (Core Controller)**。**符合设计**。

---

## 4. 下一步与改进计划

### 4.1 立即验证计划
*   **行动**: 运行全覆盖测试并修复 `pkg/controller` 的失败项 (已完成)。
*   **命令**: `go test -v -cover ./pkg/...`

### 4.2 TUI 真实数据集成
*   **行动**: 将 `one ui` 连接到 API Server。
*   **计划**:
    1.  将 `cli.Client` 传递给 `tui.NewModel`。
    2.  在 `Init()` 中返回一个获取资源的 `tea.Cmd`。
    3.  处理 `Msg` 以更新模型状态。

### 4.3 Teleport "现场" 测试
*   **行动**: 在安装了 `teleport` 的 Linux 环境中部署。
*   **计划**: 配置 `tctl` 并验证 `one start` 是否能正确同步 Label 变更。
