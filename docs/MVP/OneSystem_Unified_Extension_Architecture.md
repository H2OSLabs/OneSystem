# OneSystem Unified Extension Architecture (Core-Extension Model)

## 1. 核心理念 (Concept)
 **"微内核 (Microkernel)"** 设计，将 **Pulumi** 和 **Git Syncer** 都作为 **Extension** 接入。

*   **Kernel (OneSystem Core)**: 极简内核。只负责三件事：
    1.  **State**: 维护 DocumentDB 中的资源状态 (JSON)。
    2.  **Secret**: 掌管 Master Key，管理 SOPS 加解密，是系统中唯一的"持钥人"。
    3.  **Dispatch**: 监听变更，将任务（带上解密后的临时凭证）分发给 Extensions。

*   **Extensions (Plugins)**:
    1.  **Git Syncer Extension**: 负责双向同步 (Git <-> JSON)。
    2.  **Pulumi Extension**: 负责基础设施调和 (JSON <-> Cloud)。

---

## 2. 方案评估 (Assessment)

### 2.1 优势 (Pros)
1.  **极致安全 (High Security)**: 所有外部组件（Git, Cloud SDK）都不持有永久密钥。它们每次执行任务时，只从 Core 获取**短暂的、只读的**明文凭证。
2.  **架构解耦 (Decoupling)**: 
    *   OneSystem Core 不需要依赖 Git 库 (`go-git`) 或 Pulumi SDK。
    *   Git Syncer 逻辑复杂（Diff, PR, Commit），剥离后 Core 更稳定。
3.  **可扩展性**: 未来如果要加 Terraform Extension 或 Ansible Extension，架构完全一致。

### 2.2 劣势 (Cons)
1.  **复杂性增加**: 分布式系统比单体系统复杂。需要处理 gRPC 通信、插件生死健康检查、分布式事务（Core 存了但 Plugin 挂了怎么办）。
2.  **性能损耗**: 每次同步都需要序列化/反序列化和网络传输。

### 2.3 结论
**适合生产级架构，但增加了 MVP 实施难度**。MVP 阶段采用 **"逻辑分离，物理同进程"** (Monolithic Plugin) 的方式，即代码结构上完全解耦（走 Internal Interface），但编译在一个 Binary 里。

---

## 3. 架构设计 (Design)

```mermaid
graph TD
    User([User]) -->|"API/CLI"| Core
    
    subgraph "OneSystem Kernel"
        API[API Server]
        DB[(DocumentDB)]
        SecretMgr[Secret Manager]
        Dispatcher[Extension Dispatcher]
        
        API --> DB
        DB -.->|"Watch"| Dispatcher
        Dispatcher -.->|"Decrypt Key"| SecretMgr
    end
    
    subgraph "Extension: Git Syncer"
        GitExt[Git Syncer Plugin]
        Dispatcher <-->|"gRPC (w/ Git Creds)"| GitExt
        GitExt <-->|"Clone/Push"| GitRepo[(Git Repo)]
    end
    
    subgraph "Extension: Pulumi"
        PulumiExt[Pulumi Plugin]
        Dispatcher <-->|"gRPC (w/ Cloud Creds)"| PulumiExt
        PulumiExt -->|"Apply"| AWS[(Cloud)]
    end
```

---

## 4. 关键工作流 (Workflows)

### 4.1 Git 变更触发 (Event-Driven: Git -> Core -> Pulumi)
这是基于事件总线的 GitOps 链路：

1.  **Git Syncer (Detect & Signal)**: 
    *   Git Extension 发现 `repo.git` 有变 (Commit: `abc1234`)。
    *   **Data Path**: 调用 `Core.UpdateResource(json)` 更新 DB 索引。
    *   **Signal Path**: 调用 `Core.PublishEvent("GitPush", { commit: "abc1234", "dir": "infra/aws" })`。

2.  **Core (Route & Inject)**:
    *   Core 收到 Event，查询订阅表，发现 Pulumi 订阅了该事件。
    *   Core 解析 Event Payload，自动关联两类 Secrets：
        *   **Cloud Secrets**: `aws-creds` (用于 Pulumi Up)。
        *   **Git Secrets**: `git-ro-token` (用于 Pulumi Checkout)。
    *   Core 解密这些 Secret。
    *   Core 调用 `PulumiExtension.OnEvent(event, decrypted_secrets)`。

3.  **Pulumi (Execute)**:
    *   Pulumi 收到 Event。
    *   **Checkout**: 使用 injected `git-ro-token` 执行 `git clone` 并 `git checkout abc1234`。
    *   **Configure**: 注入 Cloud Secrets 到 Env。
    *   **Apply**: 执行 `pulumi up`。

### 4.2 反向同步 (Cloud -> Core -> Git)
漂移检测链路：

1.  **Pulumi (Refresh)**:
    *   定时任务触发 Pulumi Extension 执行 `refresh`。
    *   发现 Cloud 漂移。
    *   调用 `Core.ReportDrift(diff)`。

2.  **Core (Decision)**:
    *   Core 记录漂移状态。
    *   决定发起 PR，于是调用 `GitExtension.CreatePullRequest(diff, git_token)`。
    *   *注：Git Token 也是从 Secret Manager 解密出来的。*

3.  **Git Syncer (PR)**:
    *   执行 Git 操作创建 PR。

---

## 5. 接口定义 (Proto)

### 5.1 Extension API (Core -> Ext)
```protobuf
service Extension {
  // 事件回调接口
  rpc OnEvent(EventRequest) returns (EventResponse);
  
  // (Optional) 直接调和接口，用于手动触发
  rpc Reconcile(ReconcileRequest) returns (ReconcileResponse);
}

message EventRequest {
  string type = 1; // "GitPush"
  map<string, string> meta = 2; // { "commit": "...", "dir": "..." }
  map<string, string> secrets = 3; // Decrypted Secrets
}
```

### 5.2 Core API (Ext -> Core)
```protobuf
service Core {
  // 资源回写
  rpc UpdateResource(UpdateReq) returns (UpdateResp);
  // 发布事件
  rpc PublishEvent(EventReq) returns (EventResp);
  // 漂移上报
  rpc ReportDrift(DriftReq) returns (DriftResp);
}
```

---

## 6. MVP 实施建议
为了平衡架构与开发速度：
1.  **OneSecret**: 坚决把 Master Key 守在 Core 里。
2.  **Interface**: 定义好上述 Proto 接口。
3.  **Deployment**: 暂时将 GitSyncer 和 PulumiProvider 作为 **Go Routine** 跑在主进程里，通过 Channel 通信（模拟 gRPC）。等业务跑通，再拆分成微服务。
