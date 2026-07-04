# Uncloud 部署方案

## 1. 概述 (Overview)
本文档概述了将 **Uncloud** (github.com/psviderski/uncloud) 作为 OneSystem Phase 2 底层基础设施架构的部署策略。
Uncloud 可以在分散的节点之间建立网状网络 (WireGuard)，允许 OneSystem 将它们作为统一的“区域 (Region)”进行管理，而无论其物理位置如何（家庭、边缘、云端）。

## 2. 先决条件 (Prerequisites)
在开始部署之前，请确保满足以下要求：

### 控制节点 (操作员机器)
- **操作系统**: macOS 或 Linux (Windows 通过 WSL2 支持)。
- **软件**: SSH 客户端。
- **网络**: 能够 SSH 访问工作节点。

### 工作节点 ("松散资源")
- **操作系统**: Linux (Ubuntu 20.04+, Debian 11+, 或其它支持 Docker 的通用 Linux)。
- **架构**: amd64 或 arm64 (支持 Raspberry Pi)。
- **网络**:
    -   必须具有 **出站互联网访问权限**。
    -   **不需要公网 IP** (NAT 穿透由 WireGuard 处理)。
    -   启用了 SSH 服务。
-   **依赖项**: Docker (Uncloud 可以选择安装它，但为了稳定性，建议预先安装)。

## 3. 部署说明 (Deployment Instructions)

### 步骤 1: 在控制节点上安装 Uncloud CLI (`uc`)
`uc` CLI 是控制中心。它通过 SSH 连接到节点以发出指令。

**macOS / Linux (通过 Homebrew)**:
```bash
brew install uncloud/tap/uncloud
```

**手动安装 (Linux/macOS)**:
```bash
curl -sfL https://uncloud.run/install | sh
sudo mv uc /usr/local/bin/
```

**验证安装**:
```bash
uc --version
```

### 步骤 2: 初始化集群 (添加节点)
Uncloud 通过添加“机器 (Machines)”来创建集群。第一台机器初始化集群状态（如果使用 gossip/分布式模式）或者仅仅充当第一个成员。

**语法**:
```bash
uc machine add [USER@]HOST[:PORT] [flags]
```

**操作指南**:
1.  **添加第一个节点** (例如：建议使用具有公网 IP 的 VPS 作为稳定的对等节点，尽管不是严格要求的)：
    ```bash
    # 将 user@1.2.3.4 替换为您的实际 SSH 目标
    uc machine add root@1.2.3.4 --name stable-node-1
    ```

2.  **添加 NAT 后的节点** (例如：家庭服务器)：
    ```bash
    # 确保您可以先从控制节点 SSH 进入它
    uc machine add ubuntu@192.168.1.50 --name home-node-1
    ```

3.  **验证节点状态**:
    ```bash
    uc machine ls
    ```
    *输出应显示所有状态为 `Connected` 的节点。*
    *注意：Uncloud 会自动在这些节点之间配置 WireGuard 隧道。*

### 补充：Gossip / 分布式模式集群构建详解
在分布式模式下，Uncloud 依靠 Gossip 协议维护集群成员关系和网络状态，无单点故障。

#### 1. 节点角色说明 (Node Roles)
尽管 Uncloud 架构是无中心 (Masterless) 的，但在构建阶段节点扮演不同角色：

*   **引导节点 (Bootstrap / Seed Node)**
    *   **定义**: 集群中添加的**第一个节点**。
    *   **作用**: 初始化集群状态 (Cluster State) 和 Gossip 种子列表。后续节点加入时需要至少能连接到集群中的一个现有节点（通常是引导节点）。
    *   **推荐配置**: 建议使用拥有**固定公网 IP** 或**稳定内网 IP** 的机器，确保其他节点能稳定发现它。

*   **对等/工作节点 (Peer / Worker Node)**
    *   **定义**: 后续加入的节点。
    *   **作用**: 加入 Mesh 网络，同步路由表，承载应用负载。
    *   **特性**: 加入后与引导节点地位平等。任何节点都可以作为后续新节点的“接入点 (Entrypoint)”。

#### 2. 构建流程 (Construction Workflow)
构建过程通过 `uc` CLI 编排，但在逻辑上遵循以下 Gossip 传播路径：

1.  **初始化种子 (Seed Initialization)**:
    *   执行 `uc machine add <Node-A>`。
    *   系统识别这是第一个节点，将其标记为 **Bootstrap Node**。
    *   生成初始集群密钥和 WireGuard 配置。

2.  **扩展网格 (Mesh Expansion)**:
    *   执行 `uc machine add <Node-B>`。
    *   `uc` CLI 读取集群现有状态（从本地缓存或查询 Node-A）。
    *   `uc` 配置 Node-B，使其 Gossip `join` 地址指向 Node-A。
    *   **结果**: Node-B 与 Node-A 建立连接，同步全量集群状态。

3.  **全网格形成 (Full Mesh Convergence)**:
    *   执行 `uc machine add <Node-C>`。
    *   Node-C 可以指向 Node-A 或 Node-B 加入。
    *   通过 Gossip 协议，Node-C 的信息（公钥、端点）迅速传播给 A 和 B。
    *   所有节点自动更新 WireGuard Peer 列表，形成全互联 (Full Mesh) 或中继网络。

### 步骤 3: 部署应用 (Deploy Applications)
Uncloud 使用标准 Docker Compose 文件 (或 `uncloud.yml`) 进行部署。

1.  **创建部署文件** (`compose.yml`):
    ```yaml
    services:
      whoami:
        image: traefik/whoami
        ports:
          - "80:80"
        deploy:
          replicas: 2
    ```

2.  **部署到集群**:
    ```bash
    # 部署当前目录 (查找 compose.yml)
    uc service start . 
    # 或者，如果您的版本中有 'uc deploy'：
    # uc deploy .
    ```

3.  **检查服务状态**:
    ```bash
    uc service ls
    uc ps
    ```

4.  **访问服务**:
    *   如果使用 Uncloud 的内置 Ingress (Caddy)，它可能会自动配置域名或在公共节点上暴露端口。
    *   验证连接性：`curl http://<public-node-ip>`

## 4. OneSystem 集成 (Phase 2)
在 OneSystem 的背景下，`uc` 充当 **数据平面驱动 (Data Plane Driver)**。

-   **驱动实现**: `pkg/drivers/uncloud` 组件将封装 `uc` CLI 命令。
-   **节点发现**: `uc machine ls` -> 映射到 OneSystem `Node` 资源。
-   **工作负载调度**: `uc service start` -> 映射到 OneSystem `Deployment` 资源。

### 自动化设置脚本 (草案)
对于 Phase 2 测试，创建一个脚本 `scripts/setup_uncloud.sh` 以自动化租户上线流程：

```bash
#!/bin/bash
# 用法: ./setup_uncloud.sh <tenant_id> <node_list_file>

TENANT=$1
NODES=$2

echo "Initializing Uncloud for Tenant: $TENANT"
# 循环遍历节点并添加它们
while read -r node; do
  echo "Adding node: $node"
  uc machine add $node --name "${TENANT}-$(hostname)"
done < "$NODES"

echo "Cluster ready."
uc machine ls
```
