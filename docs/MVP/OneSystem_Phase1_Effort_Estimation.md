# OneSystem Phase 1 (MVP) 研发工时评估

## 总体评估
**Phase 1 核心目标**: 实现 "高保真" MVP，聚焦于 **CRUD 核心**、**SSH 直连** 以及 **Docker 环境的闭环交付** (Provisioning + Sidecar SSH)。
**预估总工时**: **9-11 人天 (Man-Days)** (按 1 位资深全栈工程师计算，约 2 周)。      

---

## 详细拆分 (Work Breakdown)

### 1. 核心底座 (Core Foundation) - 约 4 天
基础设施层的 CRUD 与安全性。
*   **API Server & DocumentDB (1.5 天)**:
    *   搭建 Go Microkernel + DocumentDB 连接。
    *   实现通用的 Resource Handler (JSON Schema 校验、Generic CRUD)。
    *   实现 `OneQL` 基础搜索逻辑 (`labels` 索引查询)。
*   **User & Auth (1 天)**:
    *   集成 OneAuth (Hydra) 的 OAuth2 流程。
    *   实现 `/auth/login-native` 接口与内省校验。
    *   简单的 RBAC 中间件 (Owner Check)。
*   **Secret Manager (1.5 天)**:
    *   集成 SOPS/Age 加密库。
    *   实现 `stringData` 自动加密/清洗逻辑。
    *   实现 `Secret` 资源读取时的权限控制。

### 2. CLI 工具链 (One CLI) - 约 2.5 天
用户交互界面。
*   **Framework (0.5 天)**: Cobra 框架搭建，配置文件 (`~/.one/config`) 管理。
*   **Resource Cmds (0.5 天)**: `one get/apply/delete` 通用逻辑，JSON/YAML 转换。
*   **SSH Client (1.5 天)**:
    *   **Direct SSH**: 解析 ECS 资源 -> 获取内存 Secret -> 建立连接。
    *   **Sidecar SSH (US-4.2)**: 识别 `spec.type=Docker` -> 解析 `DockerHost` IP -> 建立 Tunnel 连接容器 Sidecar 端口。

### 3. 新增：事件总线与 Docker 交付 (US-2.1) - 约 3-4.5 天
**核心攻坚点**: 为满足 "真实创建资源" 和 "Sidecar 安全访问" 需求，需实现内置微驱动。
*   **Event Bus (0.5 天)**:
    *   基于 Go Channel 的内存消息总线，解耦 CRUD 与 Provisioning。
*   **DockerHost Driver (3-4 天)**:
    *   **Provisioning**: 监听 Container/Service 创建事件 -> 远程调用 Docker API -> `docker run`。
    *   **Sidecar Injection**: 在创建业务容器时，自动注入一个 `sshd` sidecar 容器，并配置 `network_mode: service:<target>` (实现 US-4.2 的核心)。
    *   **Key Injection**: 自动将 User 公钥挂载到 Sidecar 容器中。

## 关键路径与风险
1.  **Docker Driver**: 这是一个小型但完整的 Control Loop。虽然不使用 K8s Operator，但仍需处理 "Reconcile" 逻辑（如：确保 Sidecar 始终跟随主容器启动）。
2.  **网络互通**: 需确保 DockerHost 开放了 TCP 端口或允许 SSH 隧道中转 Docker API 请求。

## 排期 (2 周冲刺)
*   **Week 1**: 完成 Core API, Secret, CLI 基础框架，打通 "用户登录 -> 录入资源" 流程。
*   **Week 2**: 集中攻克 "Docker Driver" (交付+Sidecar注入) 和 CLI 的 "SSH 适配"，完成 Demo 演示。
