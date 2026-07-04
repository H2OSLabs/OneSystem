# OneSystem Default Trigger Recommendation (Pre-GitSyncer)

## 1. 核心推荐
当 **Git Syncer** 尚未就绪时，最佳的默认触发器是 **API-Direct Trigger (API 直连触发)**。

即：**在 API Server 的 Handler 层直接埋点发布事件。**

## 2. 详细工作流 (API-Direct Mode)

这是一个 "Push" 模型，由变更的源头（API）主动通知。

```mermaid
graph LR
    User -->|POST /resources| API[Core API Handler]
    
    subgraph "OneSystem Core"
        API -->|"1.Save"| DB[(DocumentDB)]
        API -->|"2.Publish Event"| Bus[Event Bus]
        
        Bus -->|"3.Trigger"| Pulumi[Pulumi Ext]
    end
```

### 2.1 流程步骤
1.  **Request**: 用户调用 `one create ecs ...`。
2.  **Persist**: API Server 将资源写入 DocumentDB。
3.  **Publish**: API Server 在事务提交后（或写入成功后），立即调用 `EventBus.Publish("ResourceUpdated", { id: "...", kind: "ecs" })`。
    *   *注意*: 此时 Event Payload 不包含 Git Commit SHA，而是包含具体的 **Resource Spec** (JSON)。

### 2.2 Event Data 设计 (Spec as Payload)
**"以Spec 为 Event Data"** 是此模式的核心：

*   **Trigger Condition**: DB 中 Resource 创建 (`Insert`) 或 Spec 字段更新 (`Update`)。
*   **Payload**: 直接携带最新的 **Resource JSON Spec**。
*   **Consumer Logic**: Pulumi Extension 收到 Spec 后，将其视为 "Desired State"，直接生成 Pulumi Stack 资源定义并执行 Apply。这类似于 Kubernetes Controller 的 `Reconcile(Spec)` 逻辑。

4.  **Consume**: Pulumi Extension 收到事件。
    *   *适配*: Pulumi 发现没有 Commit SHA，则进入 **"Direct Apply Mode"**，直接使用 Event 中的 JSON Spec 进行资源调和 (利用 Pulumi Automation API 的 Inline Program 或 Stack Config 能力)。

## 3. 为什么这是最佳过渡方案？

### 3.1 架构一致性 (Architecture Consistency)
**复用**了确定的 "Event Bus" 。

*   **GitOps 模式**: `Git Syncer` -> `Bus` -> Ext such as `Pulumi`
*   **Direct 模式**: `API Handler` -> `Bus` ->Ext such as  `Pulumi`

**消费者 (Extension)** 不需要改变监听方式，只需要订阅 Bus 即可。哪怕未来有了 Git Syncer，这个 "API Trigger" 依然可以保留，作为 **"手动强制触发"** 或 **"UI 调试"** 的快速通道。

### 3.2 易于实现 (Simplicity)
*   不需要引入额外的 Watcher 线程 (去轮询 DB)。
*   不需要引入文件监控。
*   利用 Go 语言特性，在 `Service` 层代码里加一行 `bus.Publish()` 即可。

### 3.3 兼容性 (Forward Compatibility)
当 Git Syncer 就绪后：
1.  API Handler 可以停止发布 `ResourceUpdated` 事件（或者改为只更新 DB，不发事件），让 Git Syncer 接管。
2.  或者 API Handler 继续发布，但 Pulumi 端做去重/优先级判断。

## 4. 总结
在 Git Syncer 缺位时，**API Server 本身就是最好的 Trigger**。它拥有最全的上下文（User Context, Secrets），且处于链路的最上游，延迟最低。
