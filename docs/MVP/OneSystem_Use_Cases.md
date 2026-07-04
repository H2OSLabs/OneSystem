# OneSystem Typical Use Cases (AI+ Innovation Contest Platform)

本系统可支撑 **"AI+创新大赛平台"** 等多租户场景，基于角色定义了以下典型使用场景：

## 1. 平台用户 (Contestant / Developer)
*   **角色**: 参加 AI 应用孵化大赛的选手或创业团队。
*   **注册登录**:
    *   `one login` -> 浏览器跳转认证 (默认安全模式)。
    *   `one login -u <user> -p <pass>` -> 命令行静默认证 (适合 CI/无头环境)。
    *   `one logout` -> 退出系统。

*   **查看分配资源**: 仅能查询标记为自己拥有的资源。
    *   `one get ecs` -> 查看主办方分配的 GPU 训练/推理服务器。
    *   `one get agent-key` -> 获取调用大模型能力的 API Key。
*   **接入管理**:
    *   `one create secret ssh-key my-key --pubkey="..."` -> 上传个人公钥，OneSystem 自动将其下发至分配的 ECS，实现免密登录。
    *   `one ssh user@ecs-name` -> 通过平台安全隧道远程访问服务器。

## 2. 研发人员 (Internal R&D)
*   **服务调试与观测**:
    *   `one logs service/user-center` -> 查看应用服务的实时运行日志。
    *   `one exec -it server/web-01 -- bash` -> 通过平台安全隧道登录服务器排查故障。
*   **服务器管理**:
    *   查看分配给业务组的服务器详情、监控指标。

## 3. 平台运维 (Ops / Admin)
*   **角色**: 大赛资源管理员或平台运营人员。
*   **资源交付**: 负责批量创建基础设施并划拨给选手。
    *   `one create ecs team-a-gpu --owner team-a` -> 为 "team-a" 选手准备环境。
    *   `one create agent-key contest-token --owner team-a` -> 发放 Token。
*   **有限运维视图**:
    *   可监控资源水位、重启故障实例，但**无权**查看选手的私有数据或 Secret 明文，保障比赛公平与隐私。

## 4. 超级管理员 (Super Admin / Root)
*   **全系统管控**: 拥有所有资源的增删改查权限 (`* *`)。
*   **安全核心管理**:
    *   负责初始化和轮转系统的 **Master Key** (SOPS)。
    *   管理 Extension 注册与全局配置。
    *   处理 IAM 账户与最高权限审计。
