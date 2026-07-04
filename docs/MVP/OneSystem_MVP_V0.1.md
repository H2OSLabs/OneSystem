# OneSystem V0.1: Secret Base MVP 

## 文档信息
- **版本**: v0.1(Secret Base MVP)
- **日期**：2025-12-31
- **系统定位**: OneSystem是一个统一的资源管理与服务编排平台，整 合分散的基础资源和基础设施，为上层业务提供标准化的API接口和自动化的运维能力。
- **MVP核心概括**: 实现平台安全底座的Secret管理，包括基础CRUD和生命周期管理功能；设计实现Unified Protocol统一协议；采用DocumentDB数据库以天然适配JSON/YAML文档格式。

---

## 一、方案概述 (Overview)

本版本目标是构建 OneSystem 的“安全内核”，不涉及具体资源管控。

### 1.1 核心功能 (Scope)
1.  **Secret Management**: 敏感凭证的 CRUD、加密存储、生命周期管理。
2.  **Encryption**: 基于 **Mozilla SOPS** 逻辑的加解密（API 层实现）。
3.  **Authentication**: 集成 **外部 OneAuth 服务** (基于 Hydra+Kratos)，由 OneSystem 调用其接口实现注册登录与 Token 校验，本系统**不自行实现** IDP 逻辑。
4.  **RBAC**: 简化的用户角色管理 (User/Admin/SuperAdmin)。
5.  **Unified Protocol**: 定义资源原语 (API Primitives) 和查询接口。
6.  **Data Persistence**: DocumentDB数据库以天然适配JSON/YAML（需要转换）文档格式。
7.  **Extension Mechanism**: 基于 **Core-Driver** 模式的插件化架构，支持 **Git Syncer** (Sync) 和 **Pulumi** (Automation) 作为独立扩展接入。

### 1.2 典型用户案例 (Use Cases)

本系统可支撑 **"AI+创新大赛平台"** 等多租户场景，涵盖参赛选手、研发人员、平台运维及超级管理员等角色。

*   **详细文档**: 详见 [OneSystem_Use_Cases.md](OneSystem_Use_Cases.md)

---

## 二、系统架构 (Architecture)

### 2.1 架构图 (Architecture Diagram)

```mermaid
graph TD
    %% 先定义所有客户端节点
    CLI[One CLI]
    Plugins[CLI Plugins]
    LocalTool[Local Tools]
    OneAuth[("OneAuth (External)")]
    
    %% 再定义服务器节点
    API[OneSystem API]
    DB[(DocumentDB)]
    SecretMgr[Secret Manager]
    Dispatcher[Event Bus / Dispatcher]
    KMS[Local/Cloud KMS]
    
    %% 最后定义扩展节点
    GitExt[Git Syncer]
    PulumiExt[Pulumi Driver]
    GitRepo[(Git Repo)]
    Cloud[(Cloud Resources)]
    
    %% 客户端连接
    CLI -->|"Load"| Plugins
    Plugins -.->|"Exec (e.g. runme)"| LocalTool
    CLI -->|"Login"| OneAuth
    
    %% 主要连接
    CLI -->|"Bearer Token"| API
    API -->|"OIDC Verify"| OneAuth
    
    %% 服务器内部连接
    API -->|"CRUD"| DB
    API -.->|"Encrypt/Decrypt"| SecretMgr
    API ==>|"Publish Event"| Dispatcher
    Dispatcher -.->|"Decrypt & Inject"| SecretMgr
    SecretMgr -.->|"Master Key"| KMS
    
    %% 扩展连接
    Dispatcher <-->|"gRPC (Resource + GitToken)"| GitExt
    Dispatcher <-->|"gRPC (Resource + CloudKey)"| PulumiExt
    GitExt <-->|"Clone/Push"| GitRepo
    PulumiExt -->|"Apply"| Cloud
    
    %% 添加分组注释
    class CLI,Plugins,LocalTool,OneAuth clientGroup;
    class API,DB,SecretMgr,Dispatcher,KMS serverGroup;
    class GitExt,PulumiExt,GitRepo,Cloud extensionGroup;
    
    classDef clientGroup fill:#e1f5fe;
    classDef serverGroup fill:#f3e5f5;
    classDef extensionGroup fill:#e8f5e8;
```

### 2.2 全栈扩展机制 (Full-Stack Extension)
系统在客户端和服务端分别提供了定制化扩展能力：

| 特性 | **CLI Plugins (客户端插件)** | **Server Extensions (服务端扩展)** |
| :--- | :--- | :--- |
| **运行位置** | 用户本地机器 (LocalHost) | 后端服务器/集群 (Remote) |
| **典型用途** | 交互式工具集成 (Runme, TUI)、本地脚本 | 自动化运维 (Pulumi)、资源同步 (GitSync)、审计 |
| **触发方式** | 用户手动执行命令 (`one runme`) | 事件驱动 (Git Push, API Create) |
| **上下文机制** | 环境变量注入 (Token, API URL) | gRPC Payload 注入 (Decrypted Secrets) |
| **示例** | `one-runme` (包裹 runme 二进制，注入密钥) | `git-syncer` (自动提交代码到仓库) |

---

## 三、功能设计详解 (Detailed Design)

### 3.1 机密管理 (Secret Management)
*   **加密 (Write)**: API 接收用户明文 -> 调用 SOPS Lib (使用 Master Key) -> 生成 Encrypted Data -> 存入 DB。
*   **解密 (Read)**: API 读取 DB -> 调用 SOPS Lib (使用 Master Key) -> 解密 -> 返回明文给 Client (需 `decrypt=true` 参)。
*   **生命周期**:
    *   **Auto Rotation**: 标记 `rotation_period`，后台 Job 扫描过期 Secret 并告警 (MVP 不做自动更改第三方密码，仅告警)。

### 3.2 扩展机制与工作流 (Extension Workflow)

采用 **Event-Driven (事件驱动)** 模型解决 Pulumi 的原子性执行与 Secret 安全注入问题。

#### 3.2.1 消息事件架构 (Message Event Architecture)
明确事件流转的三大角色（Source, Bus, Handler）：

*   **发起方 (Initiator / Trigger Source)**:
    *   **Git Syncer**: 监听 Git Webhook/Polling，感知代码变更 (GitOps Mode)。
    *   **API Server**: 监听 Resource CRUD 请求，感知数据变更 (Direct Mode)。(MVP)
*   **总线 (Event Bus)**:
    *   **OneSystem Kernel**: MVP 维护一个内存级 `EventBus` (Go Channel)，后续HA引入MQ。
    *   **职责**: 接收事件 -> **解密关联 Secret** -> 将 {Payload + Secret} 路由给订阅者。
*   **处理方 (Consumer / Handler)**:
    *   **Extension (e.g., Pulumi)**: 订阅特定 Topic，接收含 Secret 的 Payload，执行业务逻辑 (如 `pulumi up`)。

#### 3.2.2 核心流程 (GitPush Event Flow)
1.  **Detect (Git Extension)**: 监听到 Git Push，解析变更，向 Core 发送 `GitPush` 事件 (含 `Commit SHA` 和 `Changed Dirs`)。同时也更新 DB 中的资源 JSON 供 UI 展示。
2.  **Dispatch (Core Kernel)**:
    *   收到 `GitPush` 事件。
    *   根据变更目录（Changed Dirs）自动匹配关联的 Secrets (包含 **Cloud Key** 和 **Git Token**)。 
    *   **解密 Secret** 并将其注入到 Payload 中。
    *   将包含 Secret 的事件分发给订阅者（`Pulumi Extension`）。
3.  **Execute (Pulumi Extension)**:
    *   收到事件，使用明文 **Git Token** 进行 `git checkout` (Commit SHA)。
    *   读取 Payload 中的明文 **Cloud Key** 设置为环境变量。
    *   执行 `pulumi up` 完成云资源调和。

#### 3.2.3 MVP 过渡期流程 (API-Direct Trigger)
在 Git Syncer 就绪前，采用 **API 直连触发** 模式，复用 Event Bus 架构。

*   **Trigger Source**: API Server 在资源写入 DB 后，主动发布事件。
*   **Event Data**: 仅包含 **Resource Spec** (JSON)，作为 "Desired State"。
*   **Workflow**:
    1.  **Publish**: API Handler -> `EventBus.Publish("ResourceUpdated", { spec: json, secrets: decrypted_key })`。
    2.  **Consume**: Pulumi Extension 收到 Spec。
    3.  **Direct Apply**: 不拉取 Git，直接使用 Spec 生成临时的 Pulumi Stack 并执行 `up`。
*   **优势**: 延迟最低，架构与 GitOps 模式兼容 (Consumer 逻辑一致)。

### 3.3 统一交互协议 (Unified Protocol)

系统所有交互遵循 **One Protocol** 标准，无论是 CLI 还是 API。

#### 3.3.1 操作原语 (Operations)
遵循 `one <OP> <ResName> --<Filter>` 范式：
*   **List**: 查询列表。
*   **Get**: 获取详情。
*   **Create**:创建资源。
*   **Update**: 更新资源。
*   **Delete**: 删除资源。

#### 3.3.2 查询协议 (OneQL)
采用 Tag-based 过滤语法（类似github），兼顾 CLI 效率与 API 表达力。
*   **Syntax**: `key:value` (精确), `key~value` (模糊), `num>10` (比较)。
*   **Example**: `owner:me env:prod cpu>4`
*   **API Interface**: `POST /v1/resources/search` (接受结构化 JSON Filter)。

### 3.4 身份与权限 (Auth & RBAC)
*   **Authentication (External OneAuth)**:
    *   **架构**: OneSystem 作为 OneAuth (Hydra) 的 **OAuth2 Client**。
    *   **Login**: CLI 引导用户跳转 OneAuth 页面 -> 用户在 OneAuth 完成认证 -> OneAuth 回调返回 Auth Code -> OneSystem 用 Code 换取 Access Token。
    *   **Verify**: OneSystem 接收请求时，调用 Hydra Introspection API 校验 Token 有效性及获取 User Info (`sub`)。
*   **RBAC (Group-Based Model)**:
    *   **角色 (Roles)**:
        *   **SuperAdmin**: 全局权限，查看所有资源与机密。
        *   **Admin**: 组级权限，管理指定 `Group` 的资源与机密 (`spec.scope.groups`)。
        *   **User**: 个人权限，仅管理属于自己 (`owner=me`) 的资源与机密。
    *   **Group 资源**: 引入 `Team/Group` 作为管理单元，Admin 与 Group 关联，Resource 打上 `group` 标签。
    *   **Secret Policy**: 机密解密权限严格受限，**Admin 与 User 均仅能解密自己创建 (`owner=me`) 的 Secret**，无法查看组内他人 Secret。

---

## 附录 A: Data Models (DocumentDB Schema)

​	设计文档：详见[OneSystem_Data_Model.md](../OneSystem_Data_Model.md	)

## 附录 B: API 定义 (REST)

*   **详细文档**: 详见 [OneSystem_API_Reference.md](../OneSystem_API_Reference.md)
*   **概览**:
    *   **Base URL**: `/api/v1`
    *   **Core**: `/resources` (Search), `/{kind}` (CRUD).
    *   **Auth**: `/auth/login-init`, `/auth/token`.

## 附录 C: CLI 命令手册 (CMD)

*   **详细文档**: 详见 [OneSystem_CLI_Reference.md](../OneSystem_CLI_Reference.md)
*   **常用命令**:
    *   `one login`: 认证登录。
    *   `one get`: 查询资源 (支持 OneQL)。
    *   `one create/apply`: 创建资源。
    *   `one exec`: 安全登录服务器 (Sidecar SSH)。

## 附录 D: 扩展机制设计 (Extension Design)

OneSystem 采用 **"微内核 + 扩展"** 架构，将 Git 同步与云资源调和逻辑剥离为独立 Extension。

*   **设计文档**: 详见 [OneSystem_Unified_Extension_Architecture.md](../OneSystem_Unified_Extension_Architecture.md)
*   **核心特性**:
    *   **Git Syncer Extension**: 负责双向同步 (Git <-> JSON) 及 Drift PR 提交。
    *   **Pulumi Extension**: 负责基础设施调和 (JSON <-> Cloud)。
    *   **Secret Injection**: Kernel 负责解密 Secret 并安全注入给 Extension，Extension 不持久化 Key。
    *   **Trigger Mechanism**: 详见 [OneSystem_Default_Trigger_Recommendation.md](../OneSystem_Default_Trigger_Recommendation.md) (API-Direct & Event Bus)。

## 附录 E: 安全容器访问 (Secure Container Access)

为了让用户安全地 SSH 访问 Pod/Container 而不产生宿主机逃逸风险，系统采用 **Sidecar SSHD** 模式。

*   **设计文档**: 详见 [Secure_Container_SSH_Access.md](../Secure_Container_SSH_Access.md)
*   **核心机制**:
    *   **Sidecar**: 在用户 Pod 中自动注入轻量级 SSHD 容器 (Dropbear/OpenSSH)。
    *   **Namespace Isolation**: SSHD 运行在 Pod Namespace 内，`exit` 仅终止会话，无法访问宿主机 FS 或 Process。
    *   **Auth**: 通过 OneSystem Secret 挂载 Public Key，无需修改镜像。

