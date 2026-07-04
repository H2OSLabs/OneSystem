# Phase 2 基础设施管理方案提案 (Infrastructure Management Proposal)

**状态**: 草案 (Draft)
**日期**: 2026-02-03
**替代方案**: 替代原 Uncloud 方案，聚焦于 "IaaS 平面" 管理。

---

## 1. 核心需求分析

OneSystem Phase 2 的核心不仅仅是应用编排，而是**基础设施即服务 (IaaS)** 的构建。用户需要管理的是 **“系统 (System)”** 而非仅仅是 **“应用 (App)”**。

| 需求 | 关键痛点 | 技术映射 |
| :--- | :--- | :--- |
| **分配 ECS / BMS** | 需要类似于 EC2/CVM 的完整系统体验 (System Container / VM)。 | **Incus (LXD Fork)** |
| **多租户/多用户隔离** | 需区分管理员 (Root) 和普通用户 (Normal User)。 | **Teleport** (RBAC Mapping) |
| **自动化运维** | 自动创建用户、分发公钥、配置 SSH。 | **Cloud-Init** + **Teleport Host Users** |
| **纳管分布资源** | 将分散的物理机统一为一个资源池。 | **Incus Clustering** + **WireGuard** |

## 2. 推荐架构：Incus + Teleport

建议采用 **"Incus (计算层) + Teleport (接入层)"** 的双层架构，打造一个轻量级的私有云系统。

### 架构图

```mermaid
graph TD
    User[用户 (One CLI / Web)] -->|1. Login & Request| OneSystem[OneSystem Control Plane]
    
    subgraph "Access Layer (Teleport)"
        OneSystem -->|2. Issue Certs| TeleportAuth[Teleport Auth Service]
        User -.->|3. SSH/Connect| TeleportProxy[Teleport Proxy]
    end
    
    subgraph "Compute Layer (Incus Nodes)"
        TeleportProxy -->|4. Secure Tunnel| NodeA[Physical Node A]
        
        subgraph NodeA
            IncusDaemon[Incus Daemon]
            TeleportNode[Teleport Node Agent]
            
            VM1[ECS Instance 1 (Root/Admin)]
            VM2[ECS Instance 2 (User/Dev)]
        end
    end
    
    OneSystem -->|5. Provision API| IncusDaemon
```

---

## 3. 详细方案说明

### 3.1 计算资源层：Incus (前身 LXD)

**选型理由**: Docker 容器更像是一个“进程”，而 Incus (LXD) 提供的是“系统容器 (System Container)”，它包含完整的 OS init 进程 (systemd)，给用户的体验与虚拟机 (ECS) 完全一致，但开销极低。它也原生支持 KVM 虚拟机。

*   ** ECS 分配**: OneSystem 调用 Incus API 创建容器/VM。
*   ** B.M.S (Bare Metal)**: 物理机本身安装 Incus 作为宿主。
*   ** 初始化**: 利用 Incus 原生支持的 **Cloud-Init**，在创建实例时自动注入：
    *   Hostname
    *   Packages (如预装 python, git)
    *   Initial Users

### 3.2 接入控制层：Teleport

**选型理由**: 原生 SSH Key 管理极其痛苦且不安全。Teleport 通过短效证书和 RBAC 完美解决“多用户角色”问题。

*   ** 角色分离**:
    *   **Admin**: 映射为目标机器的 `root` 或 `ubuntu` (sudoer)。
    *   **Normal User (`huangjiajia`)**: 映射为目标机器的同名用户，无 sudo 权限。
*   ** 自动创建用户**:
    *   启用 Teleport 的 `create_host_user` 功能。当用户 `huangjiajia` 首次登录某台 ECS 时，Teleport 会自动在系统内创建该 Linux 用户，无需 OneSystem 预先通过脚本创建。
*   ** 审计**: 每一行 bash 命令都被记录和回放。

### 3.3 OneSystem 的角色

OneSystem 充当 **资源编排器 (Orchestrator)** 和 **策略中心 (Policy Center)**。

1.  **资源开通流程**:
    *   用户请求: `one create ecs --flavor small --image ubuntu`
    *   OneSystem -> 选择节点 -> 调用 Incus API 创建实例。
    *   OneSystem -> 生成 Cloud-Config -> 注入实例 (设置基本环境)。
    *   OneSystem -> 注册实例到 Teleport (获取 Join Token)。
    
2.  **用户访问流程**:
    *   用户: `one ssh <ecs-id>`
    *   OneSystem -> 调用 Teleport 颁发证书 (包含元数据 `role: developer`, `login: huangjiajia`)。
    *   用户客户端 -> 连接 Teleport Proxy -> 目标 ECS。
    *   目标 ECS (Teleport Agent) -> 验证证书 -> **自动创建/匹配 Linux 用户** -> 允许登录。

### 3.4 Docker & Kubernetes 兼容性 (Compatibility)

这是最常见的误解：Incus 不是来替代 Docker/K8s 的，而是来**承载**它们的。

*   **无需转换**: 用户现在的 Docker 镜像、K8s YAML 部署文件**完全不需要修改**。
*   **"Nesting" (嵌套)**: Incus 支持在容器内运行容器。
    *   **Docker inside Incus**: 你可以在 Incus 容器内安装 Docker Engine。这对 OneSystem 尤其重要，因为我们要允许用户在分配给他的 ECS (无论其实际是 VM 还是 System Container) 里运行自己的 Docker 负载。
    *   **K8s inside Incus**: 可以在 Incus 实例中部署 K3s/MicroK8s。这使得 OneSystem 可以轻松地为用户分发“私有 K8s 集群”，而底层只是几个轻量级的 System Containers。

**结论**: Incus 是**基础设施提供者** (Infrastructure Provider)。它提供“机器”，用户依然在机器里跑 Docker/K8s。

### 3.5 深入解析: System Container vs Docker 

用户常问: *"为何不直接在物理机上跑 Docker，而要加一层 Incus?"*

| 维度 | Application Container (Docker) | System Container (Incus) |
| :--- | :--- | :--- |
| **隔离对象** | **进程 (Process)** | **系统 (System)** |
| **内容** | 仅包含 App 和依赖 (No init, no sshd) | 完整 OS (Init, Systemd, Syslog, SSHD, Users) |
| **生命周期** | 随进程结束而销毁 (Ephemeral) | 长期运行，像一台物理机 (Persistent) |
| **多租户** | 弱。所有容器共享宿主 Daemon。难以给用户 A只看他自己的容器。 | **强**。用户 A 得到一个 Incus 实例，拥有 Root 权限 (在该实例内)，可以安装自己的 Docker Daemon。 |

**架构决策**: 我们的目标是 **IaaS**。用户 `huangjiajia` 需要的是“一台服务器”来跑他的实验，他想要 `apt install`，想要 `systemctl start`，想要 `docker run`。只有 **System Container** (Incus) 能给他这种体验，同时保持比 VM 轻量得多的开销。

### 3.6 生产级稳定性评估 (Production Readiness)

*   **血统**: Incus 是 **LXD** 的社区 Fork (由原 LXD 核心团队维护)。LXD 已经被 Canonical 在全球数据中心大规模生产使用超过 10 年，稳定性毋庸置疑。
*   **运维复杂度**:
    *   **Direct Docker**: 运维简单，但**租户隔离极难**。需自研复杂的鉴权 Proxy。
    *   **Incus + Nested Docker**: 增加了一层管理平面 (Incus)，但一劳永逸解决了**多租户隔离**、**资源配额**、**网络隔离**难题。
    *   **结论**: 对 OneSystem 而言，引入 Incus 反而**降低**了开发多租户功能的复杂度。

### 3.7 硬件支持 (Hardware Support)

OneSystem 的目标是纳管异构算力，Incus 在这方面表现卓越：

1.  **多架构支持 (Multi-Architecture)**:
    *   **ARM64 完美支持**: Incus 在 ARM64 (如 Raspberry Pi, Apple Silicon Linux VM) 上具有与 x86_64 完全一致的功能集的 **Feature Parity**。
    *   **混合集群**: Incus Cluster 支持混合架构节点。OneSystem 可以轻松管理一个既包含 x86 服务器又包含 ARM 边缘设备的统一资源池。

2.  **GPU 异构算力 (GPU Passthrough)**:
    *   **Container 模式**: 支持 **NVIDIA GPU Passthrough**。多个容器可以共享同一块物理 GPU (无需 MIG，依靠 Driver 隔离)，或者使用 MIG 进行显存硬隔离。性能接近 Native，适合 AI 推理/训练任务。
    *   **VM 模式**: 支持 **PCI Passthrough**。将整块 GPU 直通给 VM，适合强隔离或非 Linux 负载 (如 Windows 游戏云)。
    *   **OneSystem 价值**: 用户申请 ECS 时，可指定 `--gpu nvidia:1`，Incus 会自动将 GPU 设备挂载进容器/VM。

### 3.8 Access Control 详解: Teleport + OneAuth

Teleport 是整个系统的**统一接入网关 (Unified Access Plane)**。

#### A. 高可用架构 (High Availability)

针对单点故障 (SPOF) 问题，生产环境的 Teleport Hub 应采用 **HA 模式** 部署：

1.  **Backend Separation (状态抽离)**:
    *   **Config/State**: 不使用本地 SQLite，而是使用 **Etcd Cluster** (私有化) 或 **DynamoDB/Firestore** (公有云)。
    *   **Audit Logs**: 使用 **S3/MinIO** 对象存储，而非本地文件系统。
    
2.  **Component Separation (组件分离)**:
    *   **Auth Service**: 部署 2+ 个副本，无状态 (状态在 Backend)，通过负载均衡器 (gRPC LB) 暴露。
    *   **Proxy Service**: 部署 2+ 个副本，无状态，通过 L4/L7 LB 暴露给用户和 Agent。

3.  **OneSystem 集成**:
    *   OneSystem 只需配置统一的 Proxy 地址 (如 `teleport.example.com`)。
    *   OneSystem 与 Auth Service 交互时，连接 GRPC LB。

#### B. 资源负载分析 (Resource Consumption)

Hub 中心集群 (Auth + Proxy) 的负载主要集中在以下三点：

1.  **网络带宽 (Network Bandwidth) - 核心瓶颈**:
    *   **流量路径**: 默认情况下，所有 SSH 会话、Kubernetes API 请求、Web UI 访问都会**穿透 Proxy**。
    *   **负载估算**: 如果有 100 个并发 SSH 会话，每个消耗 50KB/s，Proxy 需承受 5MB/s 的吞吐。如果用户通过 SCP/SFTP 传输大文件，Proxy 带宽会瞬间跑满。
    *   **优化策略**: 建议在内网信赖环境开启 **Direct Mode (Peering)**，让客户端直连 Node，绕过 Proxy 转发流量，Proxy 只负责鉴权握手。

2.  **存储空间 (Storage) - 审计日志**:
    *   **Session Recording**: Teleport 默认录制所有 SSH 会话（视频流式）。
    *   **负载估算**: 一个活跃的 CLI 会话约产生 10~50MB/小时 的录像数据。
    *   **优化策略**: **必须**配置 S3/MinIO 对象存储作为后端，严禁存储在 Proxy/Auth 本地磁盘，否则会被写爆。

3.  **CPU/内存**:
    *   Auth Service 的加密计算 (TLS 握手, OIDC 验证) 消耗 CPU。
    *   Proxy Service 的连接维持消耗内存。
    *   通常不是瓶颈，2vCPU/4G RAM 足以支撑数百节点规模。

#### C. 组件角色 (Roles)

1.  **OneAuth (Hydra + Kratos)**: **Identity Provider (IdP)**.
    *   **Kratos**: 存储用户数据 (`User: huangjiajia`, `Group: dev-team`) 和密码/MFA。
    *   **Hydra**: OIDC Provider。负责处理 OAuth2 协议，向 Teleport 颁发 Identity Token。
2.  **OneSystem**: **Policy Engine**.
    *   负责定义资源权限，将资源元数据同步给 Teleport (通过 Label)。
3.  **Teleport**: **Access Plane**.
    *   作为 OIDC Client 对接 Hydra。
    *   作为 SSH Certificate Authority (CA) 签发短效证书。

#### B. RBAC 映射流程 (The Flow)

这是一个基于 **Claims Mapping** 的自动化流程：

1.  **登录 (Login)**:
    *   用户运行 `tsh login --proxy=teleport.one.system`.
    *   Teleport 重定向到 **OneAuth (Hydra)** 登录页面。
    *   用户输入账号密码 (Kratos 验证)。
    *   Hydra 颁发 ID Token，包含 Claim: `{"groups": ["developers", "admin-prod"]}`.

2.  **角色映射 (Mapping)**:
    *   Teleport 根据配置 (Connector) 将 OIDC Claims 映射为内部 Role。
    *   *Config Example*:
        ```yaml
        kind: oidc
        metadata:
          name: oneauth
        spec:
          claims_to_roles:
            - {claim: "groups", value: "developers", roles: ["dev"]}
            - {claim: "groups", value: "admin-prod", roles: ["admin"]}
        ```

3.  **证书颁发 (Certificate Issuance)**:
    *   Teleport 签发 SSH 证书，证书内嵌元数据: `Principals: ["dev"]`, `Valid: 8h`.

4.  **访问控制 (Enforcement)**:
    *   用户连接目标 ECS: `tsh ssh user@node-1`.
    *   Teleport Agent 检查证书 Perms。
    *   **自动创建用户**: 发现 `dev` 角色对应 Linux 用户 `huangjiajia` 不存在，Agent 调用 `useradd` 自动创建由于该用户，并允许登录。

#### C. 为什么这么做？
*   **Source of Truth**: 身份和权限源头还是在 OneSystem/OneAuth，Teleport 只是**执行者**。
*   **审计 (Audit)**: Teleport 记录所有 Session 录像，满足审计合规需求。

#### D. 场景分析: 公网直连模式 (Public IP & Direct Mode)

**用户疑问**: *"如果我的机器都有公网 IP，直接 SSH 就行了，还需要 Teleport 吗？"*

**答案**: **绝对需要**。在 "Direct Mode" 下，Teleport 的价值从“流量代理”转变为 **“零信任控制平面”**：

1.  **身份与权限 (Identity & RBAC)**:
    *   **痛点**: 传统 SSH 需要在每台机器维护 `~/.ssh/authorized_keys`。人员离职/入职需要批量更新 100 台机器，极易遗漏。
    *   **Teleport**: 机器上**没有任何**公钥。用户登录依靠 Teleport 签发的 **5分钟短效证书**。
    *   **价值**: 权限回收是**瞬间**的（在 OneAuth 禁用用户，所有机器访问权即刻失效）。

2.  **审计与合规 (Audit)**:
    *   **痛点**: 直连 SSH 后，用户在机器上做了什么（删库？改配置？）无从查证。
    *   **Teleport**: 即使是 Direct Mode，Teleport Node 也会将**会话录像**和**审计日志**异步上传到 Auth Server（或 S3）。
    *   **价值**: "谁、在什么时间、执行了什么命令"，一目了然。

3.  **无感接入 (Discovery)**:
    *   **痛点**: IP 变动或机器增减，用户需要更新本地 `~/.ssh/config`。
    *   **Teleport**: 用户只需 `tsh ls`，所有节点自动注册上线，支持动态标签（如 `env=prod`）。

4.  **抓手 (Access Request)**:
    *   **场景**: 平时开发者只有 `readonly` 权限。当需要紧急修 Bug 时，可以申请 `root` 权限，管理员在 OneSystem/Slack 审批后，临时授权 1 小时。传统 SSH 无法实现。

**总结**: 在公网直连模式下，Teleport 退居幕后，不再是网络瓶颈，而是**安全底座**。

#### E. 接入流程变化对比 (Access Flow Comparison)

当引入 Teleport 后，OneSystem 的 SSH 访问流程发生了本质变化：

| 步骤 | 传统模式 (Legacy SSH) | 新模式 (Teleport Integrated) |
| :--- | :--- | :--- |
| **1. 凭证获取** | 用户需生成 SSH Key，并将公钥上传到 OneSystem，再由 Agent 同步到目标机 `~/.ssh/authorized_keys`。 | **无预置凭证**。用户通过 OneSystem 登录，基于 OIDC 身份实时签发临时证书。 |
| **2. 连接发起** | `ssh user@IP` | `tsh login` (获取证书) -> `tsh ssh user@node` (或 `one ssh node`) |
| **3. 鉴权逻辑** | 目标机 `sshd` 匹配本地公钥文件。 | 目标机 `teleport-node` 验证证书签名 (CA) 和有效期。 |
| **4. 权限回收** | 需从所有目标机单独删除公钥 (极难维护)。 | **即时失效**。证书过期 (默认 8h) 或 OneSystem 撤销 OIDC 授权后，用户立刻无法连接。 |
| **5. 网络路径** | 客户端 -> 目标机 (22端口) | **Control Plane**: 客户端 -> Teleport Auth (获取证书)<br>**Data Plane**: 客户端 -> Teleport Proxy -> 目标机 (Proxy Mode)<br>**Data Plane**: 客户端 -> 目标机 (Direct Mode) |

### 3.9 混合云资源模型 (Hybrid Cloud Model)

OneSystem 的资源池是高度异构的，针对不同来源的算力，采用不同的**纳管策略 (Driver Strategy)**：

| 资源来源 | 典型场景 | 推荐方案 | 理由 | 文档 |
| :--- | :--- | :--- | :--- | :--- |
| **公有云 (Public Cloud)** | 阿里云, 火山引擎, 天翼云 | **Native Cloud Driver** | 直接调用 Cloud SDK 创建/管理 ECS，避免嵌套虚拟化损耗。 | [Aliyun](Cloud_Integration_Aliyun.md), [Volcengine](Cloud_Integration_Volcengine.md), [Tianyi](Cloud_Integration_Tianyi.md) |
| **私有物理机 (Bare Metal)** | 闲置服务器, homelab, IDC | **Incus Driver** | 物理机资源太大，必须切分。Incus 是最佳的切分工具 (System Container/VM)。 | - |

**统一接入层 (Unified Access)**:
无论底层是 **Aliyun ECS** 还是 **Incus Container**，OneSystem 都会将其注册到 **Teleport**。
*   用户视角: 看到的都是统一的 `Node` 列表，使用统一的 `one ssh` 或 `tsh login` 访问。
*   差异屏蔽: 用户无需关心底层是云厂商的 VM 还是 Incus 切出来的容器。

**架构调整**:
OneSystem Phase 2 需要实现**多驱动架构 (Multi-Driver Architecture)**:
*   `drivers/aliyun`: 对接阿里云 API。
*   `drivers/incus`: 对接 Incus API。

## 4. 方案对比 (Uncloud vs New Proposal)

| 特性 | Uncloud 方案 | Incus + Teleport 方案 |
| :--- | :--- | :--- |
| **资源类型** | Docker 容器 (App) | System Containers / VM (ECS) |
| **管理体验** | 类似 K8s/Compose | 类似 AWS EC2 / VMWare |
| **用户管理** | 无 (仅 SSH Key 转发) | **自动化 + 细粒度 RBAC** |
| **适用场景** | 部署微服务应用 | **构建基础设施云平台** |

## 5. 架构集成策略 (Architecture Integration Strategy)

针对 OneSystem 的架构和实现，Phase 2 将引入以下关键改动：

1.  **Incus & Cloud Drivers: "Core Provider Plugins"**:
    *   **定位**: 虽然逻辑上它们是“插件”，但鉴于它们是 OneSystem 的核心基础设施能力，建议以 **Go Module** 的形式直接编译进 OneSystem 二进制中 (In-Tree Drivers)，位于 `pkg/drivers/incus` 和 `pkg/drivers/aliyun`。
    *   **接口设计**: 必须定义严格的 `Provider` 接口 (`CreateInstance`, `DeleteInstance`, `GetSSHInfo`)，确保未来可以拆分为独立的 gRPC 微服务 (Out-of-Tree)。
    *   **不作为 Extension**: 不要通过 Phase 1 的 "Extension System" (Docker 容器化扩展) 来接入。底层的 IaaS 驱动需要极高的稳定性和性能，不适合通过 HTTP/gRPC 做过多的跨进程调用，且部署复杂度高。

2.  **Teleport: "Managed External Dependency"**:
    *   **定位**: Teleport 是独立的 Infrastructure 组件，不嵌入 OneSystem 代码。
    *   **集成方式**: OneSystem 充当 Teleport 的 **Controller**。
        *   OneSystem 调用 Teleport API (gRPC) 创建 Role、User 和 Token。
        *   OneSystem 将 Teleport Proxy 地址配置为全局参数。

3.  **OneAuth Integration**:
    *   **改动**: 需要在 OneAuth (Hydra) 中预置 Teleport 的 OIDC Client 配置。
    *   **代码**: 无需修改 OneSystem 代码，主要是 Deployment 配置变更。

### 5.2 技术选型: Pulumi vs Native SDK

MVP 阶段建议优先采用 **Native Go SDK** 模式，推迟引入 Pulumi。

**调研结论**:
1.  **覆盖度不均**:
    *   **Aliyun**: 支持良好 (基于 Terraform)。
    *   **Volcengine**: 支持 (官方提供 Provider)。
    *   **Tianyi Cloud (CTYun)**: **无官方 Pulumi 支持**。如果走 Pulumi 路线，OneSystem 需要自己开发 CTYun 的 Terraform Provider 桥接，工作量巨大。
2.  **集成复杂度**:
    *   **Pulumi Automation API**: 需要在 OneSystem 运行环境中安装 `pulumi` CLI 二进制、Node.js/Python 运行时以及各云厂商的 Plugin 二进制。这会使 OneSystem 的 Docker 镜像体积显著膨胀 (增加 500MB+)，且增加运维依赖。
    *   **Native SDK**: 编译后只是一个单纯的 Go 二进制文件，无任何外部运行时依赖，轻量且稳定。

**决策**:
*   **MVP & Phase 2**: 统一使用 **Native Go SDK**。这能确保对所有目标云厂商（特别是天翼云）的 100% 掌控力。
*   **Future**: 当 OneSystem 需要支持 AWS/Azure/GCP 等数十种海外云厂商时，再引入 Pulumi 作为 "Generic Cloud Driver"。

### 5.3 GitOps (Git Runner) 实现时机分析

用户关注的 GitOps (如 ArgoCD / GitLab Runner 模式) 是云平台的终极形态，但在 OneSystem 的演进路线中，需分阶段实现。

**必要性分析**:
*   **应用层 (Application Layer)**: **极高**。用户提交代码 -> 自动构建 Image -> 自动更新 Deployment。这是 PaaS 的核心价值。
*   **基础设施层 (Infra Layer)**: **中等**。ECS/VM 的生命周期通常比应用更长，频率更低，通过 API/CLI 交互更直接。

**时机建议: 推迟到 Phase 3**。
*   **Phase 2 (Current)**: 现在的首要任务是**构建“被 GitOps 操作的对象”**。
    *   GitOps Runner 跑在哪里？-> 跑在 OneSystem 提供的 **ECS/Container** 里。
    *   GitOps 部署到哪里？-> 部署到 OneSystem 管理的 **K8s/Docker** 集群里。
    *   **结论**: 如果现在没有稳定的 IaaS (Incus) 和接入层 (Teleport)，GitOps 就成了空中楼阁。
*   **Phase 3 (Next)**: 一旦 OneSystem 能稳定提供 ECS，我们将在 OneSystem 内置/集成 `ArgoCD` 或 `Tekton`，实现从 Code 到 Cloud 的全链路闭环。
 
## 6. 下一步计划

由于架构方案已基本确立，下一步将进入 **Implementation Planning** 阶段：

1.  创建 `docs/Phase2/implementation_plan.md`。
2.  规划 `pkg/drivers` 接口定义。 
3.  规划 Teleport 集成测试环境搭建。
