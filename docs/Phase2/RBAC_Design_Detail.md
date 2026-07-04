# Phase 2 核心设计: RBAC 与访问控制 (Access Control Design)

**版本**: v2.0 (Teleport Integrated)
**日期**: 2026-02-04
**状态**: 提案 (Proposal)

---

## 1. 核心矛盾与解决思路

用户当前的痛点是：**OneSystem 内置 RBAC 能力不足**，且希望明确 **Teleport OSS** 如何与 **OneAuth (Kratos+Hydra)** 协同工作，实现精细化管控。

### 1.1 组件定位
*   **OneSystem (Policy Engine)**: 权限的**源头**。管理员在这里配置 "谁(User) 能访问 哪台机器(Resource) 用什么身份(OS User)"。
*   **OneAuth (IdP)**: 身份的**搬运工**。在用户登录时，去 OneSystem 获取该用户的权限列表，打包进 OIDC Token。
*   **Teleport (Enforcement)**: 权限的**执行者**。接收 OIDC Token，解包出权限，允许或拒绝 SSH 连接。

### 1.2 AccessBinding 的演进
在引入 Teleport 后，`AccessBinding` (如 `docs/Phase2/access_control.md` 所述) 的作用发生了微妙变化：它不再管理 "Secret/PrivateKey" (因为 Teleport 用证书)，而是管理 **"资源授权规则"**。

**新定义**: `AccessBinding` = **用户 (User) + 资源组 (Resource Group/Label) + 目标身份 (OS Login)**

---

## 2. 详细交互流程 (The Flow)

这是一个基于 **OIDC Claims Injection** 的方案，完美支持 Teleport OSS。

### 步骤 1: 管理员配置权限 (OneSystem)

管理员使用 CLI 或 API 创建 `AccessBinding`：

```yaml
# 允许 'huangjiajia' 以 'root' 身份登录 'gpu-nodes'
apiVersion: v1
kind: AccessBinding
metadata:
  name: dev-gpu-access
spec:
  subject:
    kind: User
    name: huangjiajia
  resource:
    kind: Machine
    selector: "env=gpu"  # 目标机器的 Label
  role:
    name: "admin"        # 对应 OS User: root
```

### 步骤 2: 用户登录 (OIDC Flow)

这是核心。我们需要修改 OneAuth (Hydra) 的 `Login/Consent Provider` 逻辑。

1.  **用户发起登录**: `tsh login --proxy=teleport.one.system`
2.  **Redirect**: Teleport 重定向到 OneAuth (Hydra) 登录页面。
3.  **Authentication**: 用户输入账号密码 (Kratos 验证)。
4.  **Consent (关键步骤)**:
    *   OneAuth Consent Handler 被触发。
    *   **Hook To OneSystem**: Handlder 调用 OneSystem API: `POST /api/internal/policy/evaluate {user: "huangjiajia"}`。
    *   **Policy Evaluation**: OneSystem 查询数据库中的 `AccessBinding`，发现该用户有权访问 `env=gpu` 的机器，角色为 `gpu-admin`。
    *   **Claim Injection**: OneSystem 返回需要注入的 Roles。
    *   OneAuth 生成 ID Token，Payload 如下:
        ```json
        {
          "sub": "huangjiajia",
          "email": "hjj@example.com",
          "teleport_roles": ["gpu-admin", "developer"] // <--- 动态注入
        }
        ```
5.  **Token Exchange**: Teleport 收到 ID Token。

### 3. Teleport 侧配置 (Mapping)

Teleport OSS 接收到 Token 后，通过 `role_map` 将 Claims 映射为 Teleport 内部能力。

**Teleport OIDC Config (`one.yaml`)**:
```yaml
kind: oidc
spec:
  claims_to_roles:
    # 只要 Token 里包含 "teleport_roles": "gpu-admin"
    # 就授予 Teleport 内部角色 "gpu-admin-role"
    - claim: "teleport_roles"
      value: "gpu-admin"
      roles: ["gpu-admin-role"]
```

**Teleport Role Definition (`gpu-admin-role`)**:
```yaml
kind: role
metadata:
  name: gpu-admin-role
spec:
  allow:
    # 允许访问 Label 为 env=gpu 的节点
    node_labels:
      env: "gpu"
    # 允许以 root 或 ubuntu 身份登录
    logins: [root, ubuntu]
  options:
    # 如果目标机器上没有 ubuntu 用户，自动创建之
    create_host_user: true
```

---

## 3. 实现改造计划

基于此设计，我们需要对 Phase 2 实施计划做如下微调：

### 3.1 OneSystem 侧
1.  **API 扩展**: 
    *   实现 `AccessBinding` CRD (如您在 `access_control.md` 中所定义的逻辑，但需适配 Teleport)。
    *   实现 `Policy Evaluation` 内部接口。
2.  **OneAuth Consent Hook**:
    *   修改 Hydra Consent Provider 代码，使其在颁发 Token 前调用 OneSystem Policy 接口。

### 3.2 Teleport 侧
1.  **Resource Sync**:
    *   OneSystem Controller 负责将 OneSystem `Machine` 的 Label (如 `env=gpu`) 同步给 Teleport Node。

## 4. 总结：最适合的 RBAC 方案

**"OneSystem (Control Plane) + Teleport (Data Plane)"**

*   **OneSystem** 负责复杂的业务逻辑：谁买了服务？谁是 VIP？(AccessBinding)
*   **Teleport** 负责简单的硬核执行：只认 Label，只认 Role。
*   **连接点**: OIDC Token 中的 `teleport_roles` Claim。

此方案完全兼容 Teleport OSS，自动化程度极高，且权限源头单一（OneSystem），便于管理审计。
