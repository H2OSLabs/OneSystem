# Phase 2 实施计划: 混合基础设施与接入控制

**状态**: 草案 (Draft)
**目标版本**: OneSystem v0.2.0

---

## 1. 目标描述
Phase 2 的目标是将 OneSystem 从单机 CLI 工具转型为 **混合云基础设施管理平台 (IaaS)**。
核心交付能力：
1.  **混合资源管理**: 统一纳管公有云 (阿里云/火山/天翼) 和私有裸金属 (Incus)。
2.  **统一接入控制**: 通过 **Teleport** 实现安全、合规的 SSH 接入，替代传统的共享 SSH Key 模式。
3.  **本地数据处理**: 支持 **Reverse Mount (反向挂载)**，允许远端 AI 模型安全、便捷地处理本地数据集。
4.  **友好客户端**: 提供基于 TUI 的跨平台客户端，统一资源管理体验。

## 2. 里程碑与分期 (Milestones & Phasing)

### 里程碑 1: 核心驱动接口与云 SDK (Core Driver Interface & Cloud SDKs)
**目标**: 确立 "Multi-Driver" 架构并支持主流公有云。
*   在 `pkg/drivers` 定义 `Provider` 接口。
*   基于原生 Go SDK 实现 `aliyun`, `volcengine`, `ctyun` 驱动。
*   **验收标准**: `one create instance --provider aliyun` 能够成功运行。

### 里程碑 2: Incus 私有云 (Private Cloud with Incus)
**目标**: 纳管裸金属资源。
*   实现 `incus` 驱动 (Go client)。
*   支持 Cloud-Init 注入 (用于实例初始化引导)。
*   **验收标准**: `one create instance --provider incus` 能够创建系统容器。

### 里程碑 3: Teleport 集成与 RBAC (Teleport Integration)
**目标**: 统一身份与安全接入。
*   部署 Teleport 集群 (Proxy/Auth)。
*   配置 OIDC 连接器 (OneAuth/Hydra -> Teleport)。
*   实现 "Controller" 逻辑: OneSystem 将资源标签 (Labels) 推送给 Teleport。
*   配置服务端的 PAM Namespaces 以实现用户隔离。
*   **验收标准**: `tsh login` 能通过 OneAuth 登录；普通用户在共享节点上实现了文件系统隔离。

### 里程碑 4: 客户端体验 (Client Experience - TUI & Mount)
**目标**: "Day 1" 用户体验。
*   基于 Bubbletea 构建 `one ui` TUI 界面。
*   用 Go 实现反向隧道 (Reverse Tunnel) 和 SSHFS 挂载逻辑。
*   集成 VSCode Remote 配置自动生成功能。
*   **验收标准**: 用户可以“一键”连接 VSCode 到远端节点，且本地数据自动挂载到远端。

---

## 3. 详细实施步骤 (Detailed Implementation Steps)

### 3.1 包结构变更 (Package Structure Changes)

#### [NEW] `pkg/drivers/`
核心接口定义。
```go
type Provider interface {
    CreateInstance(ctx context.Context, req CreateRequest) (*Instance, error)
    DeleteInstance(ctx context.Context, id string) error
    ListInstances(ctx context.Context) ([]Instance, error)
    GetSSHInfo(ctx context.Context, id string) (*SSHInfo, error)
}
```

#### [NEW] `pkg/drivers/aliyun` & `volcengine` & `ctyun`
基于官方 SDK 的具体实现。
*   凭证管理: 存储在 OneSystem **Vault/Secrets** 中 (禁止硬编码)。
*   规格映射: 将厂商 `InstanceType` 映射为 OneSystem `Flavor`。

#### [NEW] `pkg/drivers/incus`
*   使用 `github.com/lxc/incus/client`。
*   实现 `Cloud-Init` 配置生成 (注入用户/公钥)。

### 3.2 接入控制实现 (Access Control Implementation)

#### [MODIFY] OneAuth Configuration
*   添加 Teleport 专用的 `hydra` client。
*   **[NEW] Consent Hook**: 修改 OneAuth Consent Handler，使其调用 OneSystem API 获取用户权限。

#### [NEW] `pkg/controller/policy` & `AccessBinding`
*   **API**: 实现 `AccessBinding` CRD 的增删改查。
*   **Policay Evaluation**: 实现 `Evaluate(user, resource)` 方法，返回用户应有的 Teleport Roles。
*   **Role Sync**: 将定义的权限规则自动同步为 Teleport Role 资源 (通过 gRPC)。

#### [NEW] `pkg/controller/teleport`
*   **角色**: 单向同步 OneSystem 资源 -> Teleport Nodes。
*   **逻辑**:
    1.  监听 OneSystem DB 中的 `Machine` 资源变更。
    2.  调用 Teleport gRPC API 注册/更新 Node 信息 (同步 Labels)。
    3.  管理 `TeleportToken` 轮转。

### 3.3 客户端与反向挂载 (Client & Reverse Mount)

#### [NEW] `cmd/one/ui`
*   Bubbletea 应用程序主循环。
*   视图: `HostList` (主机列表), `FileList` (文件管理), `Login` (登录)。

#### [NEW] `pkg/tunnel`
*   **功能**: 编程方式管理 SSH 反向隧道。
*   **封装**: 封装 `ssh` 命令或使用 `golang.org/x/crypto/ssh`。
*   **挂载逻辑**:
    1.  启动本地 SFTP Server (`pkg/sftp`).
    2.  Dial 远端 SSH 连接。
    3.  转发远端端口 -> 本地 SFTP 端口。
    4.  在远端执行 `sshfs -p <port> localhost:/ remote_mountpoint` (在 Namespace 内)。

## 4. 验证计划 (Verification Plan)

### 4.1 自动化测试
*   **单元测试**: 使用 Mock 接口测试 `pkg/drivers/*`。
*   **集成测试**:
    *   使用 Terraform 搭建 "测试环境" (1台 Aliyun ECS, 1台 Incus Host)。
    *   运行 `one create` -> 调用 Cloud API 验证实例是否存在。

### 4.2 手工验证 (黄金路径)
1.  **管理员配置**:
    *   配置 OneSystem 的 Aliyun AK/SK。
    *   添加一台裸金属节点到 Incus。
2.  **用户流程**:
    *   用户 A 通过 TUI 登录 (`one ui`)。
    *   用户 A 选中 "GPU-Node-1" (Incus 节点)。
    *   用户 A 选中本地文件夹 `D:\AI-Project`。
    *   **动作**: 点击 "Connect"。
    *   **检查**:
        *   VSCode 自动打开。
        *   VSCode 内终端显示 `/mnt/local-data`，内容即为 `D:\AI-Project`。
        *   用户 B 登录同一节点，**无法**看到用户 A 的挂载点。

## 5. 用户评审 (User Review Required)
> [!IMPORTANT]
> **Teleport 授权**: 确认使用 Teleport Community (OSS) 还是 Enterprise 版。OSS 版缺少部分高级 RBAC 功能 (需评审 OSS 版的映射能力是否够用)。
> **Windows SSHFS**: 确认严格依赖 "Reverse Mount" (服务端挂载)，完全避免在 Windows 端进行 Z 盘映射。
