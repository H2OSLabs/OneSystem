# Phase 2 部署与验证清单

为了完成 Teleport 集成、OneAuth 验证及后续的天翼云测试，请协助准备以下环境。

## 1. 基础服务器环境
我们在 Phase 2 引入了私有云纳管，推荐准备一台 Linux 服务器作为"宿主机"进行测试。
*   **OS**: Ubuntu 22.04 LTS (推荐) 或 CentOS 7+
*   **Spec**: 4 vCPU, 8GB RAM, 50GB Disk (用于运行 Incus 容器)
*   **网络**: 需确保以下端口开放：
    *   `8080`: OneSystem API Server
    *   `3080`, `3025`: Teleport Proxy & Auth
    *   `4444`, `4445`: OneAuth (Hydra)

## 2. Teleport 环境准备
Teleport 是实现精细化 RBAC 的核心组件。

### 2.1 安装 Teleport
请在 Linux 服务器上执行：
```bash
curl https://goteleport.com/static/install.sh | bash -s 15.0.0
```

### 2.2 配置与启动
创建 `/etc/teleport.yaml` (示例配置):
```yaml
teleport:
  nodename: onesystem-dev
  data_dir: /var/lib/teleport
  auth_token: "insecure-change-me-for-prod"
  auth_servers:
    - 127.0.0.1:3025
auth_service:
  enabled: "yes"
  cluster_name: "onesystem-cluster"
  listen_addr: 0.0.0.0:3025
proxy_service:
  enabled: "yes"
  listen_addr: 0.0.0.0:3080
  web_listen_addr: 0.0.0.0:3080
ssh_service:
  enabled: "yes"
  labels:
    env: dev
```
启动服务：
```bash
sudo systemctl enable teleport
sudo systemctl start teleport
```

### 2.3 生成 tctl 初始化文件
OneSystem 控制器 (`pkg/controller/teleport`) 需要调用 `tctl`。在开发和测试阶段，我们需要在运行 API Server 的环境配置 `tctl`。
如果是本地 Windows 开发，请将服务器上的身份文件导出：
```bash
# 在 Linux 服务器上执行
tctl auth sign --format=file --user=admin --out=auth.pem --ttl=720h
```
**请将生成的 `auth.pem` 文件安全传输给研发团队**，用于本地调试控制器。

## 3. OneAuth (Hydra) 环境准备
我们需要验证 Policy API (`/api/internal/policy/evaluate`) 是否能被 Hydra 正确调用。

1.  **部署 Hydra**: 确保 Hydra 服务运行中 (参考 Phase 1 docker-compose)。
2.  **配置 Consent URL**: 将 Hydra 的 `URLS_CONSENT` 环境变量指向 OneSystem API。
    *   注意：如果 Hydra 在 Docker 中运行，OneSystem 在宿主机运行，需配置 `host.docker.internal` 或真实 IP。
    *   示例: `http://host.docker.internal:8080/api/internal/policy/evaluate` (需确认 API 路径匹配 Hydra 规范，通常 Hydra 需要一个专门的 Consent Adapter，目前我们实现的是 Policy API，可能需要一个轻量级 Bridge 或直接更新 Hydra 配置支持 Webhook - *注：Hydra 标准模式是重定向到 UI，我们这里的 Hooks 指的是 Token Minting 时的 Webhook，需确认 Hydra 版本支持 Claims 注入*)。

    > **修正说明**: 标准 Hydra 流程是 User -> Hydra -> Login/Consent App (UI) -> Hydra。
    > 我们的 Policy Engine 是被 **Consent App** 调用的后端服务，而不是被 Hydra 直接调用。
    > **请确认**: 是否已部署 OneAuth 的前端 (Consent App)？如果是，请将其后端 API 地址指向 OneSystem 的 Policy API。

## 4. 天翼云 (CTYun) 准备
目前驱动受限于 SDK 依赖。如果需要尽快测试，请提供：
1.  **AccessKey / SecretKey**: 可用于测试的只读账号。
2.  **Region ID**: 目标资源池 ID (如 `cn-beijing-1`)。
我们将在收到 SDK 修复后立即进行验证。

---
**准备完成后，请告知我们相关 IP 和访问凭证 (如 auth.pem)**。
