# OneSystem User Stories (Phased)

本文档基于最新 API/CLI 设计与典型用户场景，按项目实施阶段定义用户故事。
**Phase 1** 聚焦于核心功能 (Core Features) 与首次 Demo Day 展示；**Phase 2+** 包含需扩展插件 (Extension) 支持的高级能力。

## 阶段一：核心底座 (Phase 1: Core Foundation)
**目标**: 实现基于 DocumentDB 的资源管理、安全底座 (Secret Base)、统一认证与基础 CLI 操作。展示 OneSystem 作为统一元数据平台的能力。

### 1.1 用户认证与接入 (Auth & Access)
| 故事 ID | 角色 | 故事描述 (As a... I want to... So that...) | 验收标准 (Acceptance Criteria) |
| :--- | :--- | :--- | :--- |
| **US-1.1** | 用户 | 作为选手，我希望通过 **Web浏览器登录** CLI，以便安全地访问分配给我的资源。 | 1. 执行 `one login` 自动弹出浏览器。<br>2. 登录成功后 CLI 自动获取 Token 并保存。 |
| **US-1.2** | CI/Dev | 作为开发者，我希望通过 **账号密码静默登录** CLI，以便在无头服务器或脚本中使用。 | 1. 执行 `one login -u user -p pass` 成功获取 Token。<br>2. 同样生成配置文件 `~/.one/config`。 |

### 1.2 资源管理 (Resource Management)
| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-2.1** | 操作员 | 作为运维，我希望通过 **YAML 定义基础设施** (ECS/DB/Secret)，以便进行标准化录入。 | 1. `one apply -f ecs.yaml` 成功创建 ECS 记录。<br>2. 数据库中生成对应的 JSON 文档。<br />3. 能在天翼云创建ECS或者在dockerhost上创建容器（确保后端eventbus可用） |
| **US-2.2** | 选手 | 作为选手，我希望 **查询我名下的资源列表**，以便知道有哪些服务器可用。 | 1. `one get ecs` 仅列出 `owner=me` 的 ECS。<br>2. `one get ecs <name>` 显示详细 IP/配置。 |
| **US-2.3** | 选手 | 作为选手，我希望 **使用 OneQL 搜索资源**，以便快速筛选特定环境的机器。 | 1. `one get ecs -q "env:prod region:us"` 准确返回匹配项。 |

### 1.3 核心安全 (Secret Base)
| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-3.1** | 用户 | 我希望安全地 **创建敏感凭证 (Secret)**，确保不在本地或数据库留存明文。 | 1. `one create secret` 或 `one apply (w/ stringData)`。<br>2. 数据库中仅见 SOPS 密文 (`data: ENC[...]`)。<br>3. `stringData` 字段被自动清除。 |
| **US-3.2** | 用户 | 查看ECS详情，系统能 **自动注入解密后的 Secret**，用户可以直接查看秘密。 | 1. 查看绑定了自己secret的ECS，传递解密参数，能查看到秘密<br>2. (模拟) 客户端查询 Service 详情时，Admin 可见解密值用于验证。 |

### 1.4 远程连接 (Connectivity)
| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-4.1** | 用户 | 我希望 **一键 SSH 登录** 到我的 ECS，而无需手动查找 IP 和管理私钥。 | 1. 执行 `one ssh user@web-01`。<br>2. 系统自动解析 IP、自动获取并内存注入私钥。<br>3. 成功登入服务器 Shell。 |
| **US-4.2** | 开发者 | 我希望 **通过 Sidecar 安全访问 Docker 容器**，以避免直接暴露 Docker Daemon 权限。 | 1. 部署带 SSH Sidecar 的容器组 (Compose/Pod)。<br>2. 执行 `one ssh user@container-name`。<br>3. 成功进入容器 Namespace，无法逃逸至宿主机。 |

---

## 阶段二：自动化与扩展 (Phase 2: Extension & Automation)
**目标**: 引入 Event Bus 和 Extensions (Git, Pulumi, Logging)，实现 GitOps 自动化和高级运维能力。

### 2.1 自动化交付 (GitOps & IAC)
| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-5.1** | 运维 | 我希望 **Git 提交代码触发部署**，实现基础设施即代码 (IaC)。 | 1. Git Push 代码。<br>2. OneSystem 收到 Webhook 事件。<br>3. Pulumi Extension 自动运行并调和资源。 |
| **US-5.2** | 系统 | 系统应能 **自动加解密 Git 仓库中的 Secrets**，确保 IaC 代码库安全。 | 1. 从 Git 拉取代码时，自动注入解密后的 Cloud Token 给 Pulumi。 |

### 2.2 高级运维 (Obs & Ops)
| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-6.1** | 开发者 | 我希望 **实时查看服务日志 (ext:log)**，以便排查线上故障。 | 1. `one logs service/api`。<br>2. 实时流式输出容器日志 (对接 K8s/Cloud API)。 |
| **US-6.2** | 运维 | 我希望 **执行远程命令 (ext:exec)** 排查网络问题。 | 1. `one exec pod/api -- ping db`。<br>2. 通过 Sidecar SSHD 或 K8s Exec 隧道执行命令。 |
| **US-6.3** | 移动端用户 | 我希望通过 **Web 终端 (Cloud Shell)** 管理资源，以便在没有本地 CLI 环境时应急。 | 1. 网页点击 "Web CLI"。<br>2. 启动云端 Pod 并自动登录。<br>3. 在网页中能执行 `one get` 和 `one ssh`。 |

### 2.3 事件集成
| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-7.1** | 第三方 | 外部系统可 **订阅资源变更事件**，以便联动 CMDB 或监控系统。 | 1. 资源 CRUD 操作触发 Event Bus 消息。<br>2. 外部 Webhook 收到通知。 |

### 2.4 AI 能力交付 (OneAPI Integration) (ext:oneapi)
**集成说明**: 接入第三方开源 **OneAPI** 系统作为 AI 网关。OneSystem 负责部署 OneAPI，并配置其使用 **OneAuth** 作为统一身份认证源 (OIDC/OAuth2)。

| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-8.1** | 管理员 | 我希望 **将开源 OneAPI 作为插件集成**，以便利用社区成熟的大模型分发能力。 | 1. `one apply -f oneapi-ext.yaml` 部署 OneAPI 实例。<br>2. 系统自动初始化 OneAPI，配置 SSO 指向 OneAuth。<br>3. 管理员可在 OneAPI 原生界面管理渠道 (Channel)。 |
| **US-8.2** | 选手 | 我希望 **使用平台账号登录 OneAPI**，以便统一管理我的 Key 和额度。 | 1. 访问 OneAPI 页面点击 "使用 OneAuth 登录"。<br>2. 登录后自动同步 OneSystem 中的 User 元数据。<br>3. 可自助创建 Key 并查看调用日志。 |

### 2.5 CLI 扩展机制 (CLI Extensions)
| 故事 ID | 角色 | 故事描述 | 验收标准 |
| :--- | :--- | :--- | :--- |
| **US-9.1** | 用户 | 我希望通过 **CLI 插件 (Plugin)** 扩展 `one` 命令的能力，以便集成第三方工具（如 `runme`, `tui`）。 | 1. `one plugin install runme` 成功下载并安装插件。<br>2. 执行 `one runme` 可调用插件逻辑。<br>3. `one plugin list` 显示已安装插件。 |
| **US-9.2** | 开发者 | 我希望 CLI 插件能 **自动获取 OneSystem 上下文 (Token/API)**，以便免去重复认证。 | 1. 运行 `one runme` 时，插件进程环境变量中包含 `ONESYSTEM_TOKEN`。<br>2. 插件可直接使用该 Token 调用 OneSystem API 获取 Secret。 |