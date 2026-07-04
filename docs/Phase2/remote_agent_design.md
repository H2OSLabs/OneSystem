# 远程 AI Agent 连接与交互设计

## 目标 (Goal)
使远程 AI Agent（运行在 ECS 等云节点上）能够与本地 OneSystem 环境进行交互，特别是赋予其通过 SSH 访问和修改本地文件系统（编写文档、修改代码）的能力。

## 约束与需求 (Constraints & Requirements)
- **连接性**: 本地机器使用 `one ssh` 连接到远程 Agent。
- **方向**: 远程 Agent 需要访问本地文件系统。
- **交互**: 支持 Agent 进行标准的文件操作（读/写）。

## 可选方案 (Proposed Solutions)

### 方案 1: 反向 SSH 隧道 + 接口 (推荐)
利用现有的 `one ssh` 连接创建一个安全的回到本地机器的反向隧道。

#### 架构 (Architecture)
1.  **本地 (CLI)**:
    - 启动一个嵌入式 SSH/SFTP 服务器 (使用 `golang.org/x/crypto/ssh`)。
    - 通过标准 SSH 连接到远程 Agent (ECS)。
    - 设置 **反向端口转发** (`-R <remote_port>:localhost:<local_sftp_port>`)。
2.  **远程 (Agent)**:
    - 连接到 localhost 上的 `<remote_port>`。
    - 通过 `sshfs` 挂载文件系统，或使用 SFTP 客户端库。
    -以此透明地执行文件操作。

#### 优点 (Pros)
- **安全性**: 流量通过已建立的加密 SSH 隧道传输。本地及无需开启新的防火墙端口。
- **标准化**: 使用标准协议 (SFTP/SSH)。
- **易用性**: 基于现有连接，“开箱即用”。
- **Agent 兼容性**: 如果使用 `sshfs`，Agent 可以将其视为标准文件系统挂载；或者使用标准 SFTP 库。

#### 缺点 (Cons)
- **依赖性**: 需要远程节点上安装 `sshfs` 进行挂载，或者在 Agent 代码中包含 SFTP 客户端逻辑。

---

### 方案 2: 双向文件同步 (类似 Mutagen)
实现一个同步引擎，将本地目录镜像到远程目录。

#### 架构
- **本地 (CLI)**: 监听文件变更并推送到远程。
- **远程 (Agent)**: 监听文件变更并推送到本地。

#### 优点
- **性能**: 双方读取均为本地速度。
- **离线能力**: 可以断网工作，稍后同步。

#### 缺点
- **复杂性**: 冲突解决（竞态条件）很难处理。
- **延迟**: 写入传播有延迟。
- **状态**: 需要维护同步状态索引。

---

### 方案 3: API 驱动的虚拟文件系统 (VFS)
Agent 严格通过隧道暴露的 OneSystem API 与文件交互。

#### 架构
- **本地**: 暴露 gRPC/REST API 用于 `ReadFile`, `WriteFile`。
- **远程**: Agent 调用 API。

#### 优点
- **控制**: 对允许的路径和操作进行细粒度控制。

#### 缺点
- **兼容性**: 除非编写特定的包装器，否则 Agent 无法直接对文件使用标准系统调用或工具（grep, sed, 编译器）。

### 方案 4: Model Context Protocol (MCP) over SSH
实现一个符合 MCP 标准的服务器，通过 SSH 隧道暴露给 Agent。

#### 架构
- **本地**: 运行 MCP Server（提供 `read_resource`, `call_tool` 等能力）。
- **远程**: Agent 通过 stdio 或 HTTP (over SSH) 与 MCP Server 通讯。

#### 优点
- **语义化 (Semantic)**: 明确暴露“能力”（如 RunTest, LintCode），而不仅仅是原始文件访问。
- **安全性**: 可以更精细地控制 Agent 允许执行的操作。

#### 缺点
- **通用性较低**: Agent 必须支持 MCP 协议。
- **工具链限制**: Agent 无法直接使用标准 Unix 工具操作文件，必须通过 MCP API。

---

## 方案评估与对比 (Evaluation)

| 特性 | 方案 1 (SFTP) | 方案 2 (Sync) | 方案 4 (MCP) |
| :--- | :--- | :--- | :--- |
| **文件交互** | 原生 (Mount/SFTP) | 原生 (Local FS) | API 调用 |
| **工具兼容性** | 高 (grep, sed, vim) | 高 | 低 (需封装) |
| **实施复杂度** | 中 | 高 (冲突处理) | 高 (需实现 Server) |
| **网络容忍度** | 依赖 SSH 连接 | 高 (异步) | 依赖 SSH 连接 |
| **语义理解** | 无 (纯文件) | 无 | 高 (Context) |

## 增强：连接稳健性 (Autossh Logic)
无论选择哪种方案，SSH 连接都可能因网络波动而断开。必须在 `one ssh` 客户端实现类似 `autossh` 的重连机制：
1.  **KeepAlive**: 启用 SSH KeepAlive 数据包，快速检测死链接。
2.  **自动重连**: 在连接断开时，自动尝试重新建立连接并恢复反向隧道。

## 最终推荐 (Updated Recommendation)
**首选方案 1 (反向 SSH 隧道 + Embed SFTP) 并增加 自动重连 (Autossh) 机制。**

理由：
1.  **符合需求**: 用户明确要求“访问本地目录”进行“写文档、修改代码”，SFTP/SSHFS 提供了最直接的文件系统抽象。
2.  **兼容性**: 任何能运行 shell 的 Agent 都可以理解文件系统；MCP 需要 Agent 侧特定的适配。
3.  **可扩展性**: 未来可以在同一个 SSH 隧道中并行运行 MCP Server，通过不同端口暴露。

### 落地步骤更新 (Phase 2 Update)
1.  **增强 `one ssh`**:
    - 添加 `-R` 反向转发。
    - **[新增]** 添加 KeepAlive 和断线重连逻辑 (Reconnection Loop)。
2.  **嵌入式 SFTP**: 实现 `pkg/sftp`。
3.  **引导**: 远程挂载脚本。
