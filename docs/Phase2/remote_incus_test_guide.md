# 远端裸金属环境部署与验证指南 (Incus + Teleport + OneSystem)

本文档指导您在一台全新的远端裸金属服务器上部署 Incus 和 Teleport，并配置 OneSystem 进行远程纳管、资源创建及 SSH 连接测试。

## 1. 远端服务器准备 (Server setup)

我们假设您有一台 **Ubuntu 22.04 LTS** (推荐) 服务器，拥有公网 IP 或 OneSystem 可访问的 IP。

### 1.1 安装与初始化 (OS 版本异构处理)

#### 方案 A: Ubuntu 22.04+ (推荐 - 使用 Incus)
Incus 是下一代 LXD，我们在 Phase 2 优先适配。
```bash
# ... (原 Incus 安装命令)
```

#### 方案 B: Ubuntu 20.04 / NVIDIA Jetson (必须使用 LXD)
Zabbly 源不再支持 Ubuntu 20.04。请使用系统自带的 Snap 安装 LXD：

```bash
# 1. 安装 LXD
sudo snap install lxd

# 2. 检查命令
# LXD 的客户端命令是 `lxc`，服务端命令是 `lxd`
lxc version

# 3. 初始化
# 一路回车，或者在 Networking 选默认 lxdbr0
sudo lxd init
```

### 1.2 暴露 API 端口 (关键)
为了让本地运行的 OneSystem 能连接此服务器，必须暴露 HTTPS 接口。

**对于 Incus**:
```bash
incus config set core.https_address 0.0.0.0:8443
incus config set core.trust_password your-secure-password
```

**对于 LXD**:
```bash
lxc config set core.https_address 0.0.0.0:8443
lxc config set core.trust_password your-secure-password
```
*(注意：端口建议一致设为 8443，方便统一配置)*


### 1.3 防火墙配置
确保防火墙放行 `8443` (Incus API) 和 `3022` (Teleport SSH) 端口。
```bash
sudo ufw allow 8443/tcp
sudo ufw allow 3022/tcp
sudo ufw allow 22/tcp
sudo ufw reload
```

---

## 2. 证书配置 (Trust Setup)

OneSystem 通过双向 TLS 连接 Incus。您需要在 OneSystem 侧生成证书，并在远端服务器信任它。

### 步骤 A: 在本地 (OneSystem 运行端) 生成证书
*(如果您还没有证书)*
```bash
# 生成客户端证书 (client.crt) 和 私钥 (client.key)
openssl req -new -newkey rsa:4096 -days 3650 -nodes -x509 \
    -subj "/C=CN/ST=Beijing/L=Beijing/O=OneSystem/CN=onesystem-admin" \
    -keyout client.key -out client.crt
```

### 步骤 B: 在远端服务器信任证书
将本地生成的 `client.crt` 内容复制到远端服务器，然后执行：
```bash
# 在远端服务器执行
incus config trust add-certificate client.crt
```
或者，如果您不想复制文件，可以直接在 OneSystem 侧使用 `incus` 客户端工具远程添加 (需输入 1.2 设置的密码):
```bash
# 在本地执行
incus remote add my-remote https://<REMOTE-IP>:8443
# 提示输入 trust password，输入后即可自动建立信任
```
*(注意：OneSystem 后端代码直接读取 crt/key 文件，不需要本地安装 incus 客户端工具，但为了测试 `client.crt` 是否有效，建议先手动添加信任)*

---

## 3. 部署 Teleport (集成 OneAuth OIDC)

**架构说明 (Hub-and-Spoke 模型)**:
您提到的“10个节点注册10个Client”确实是不合理的。在生产环境 (Phase 2) 中，架构如下：
1.  **Central Cluster (Hub)**: 部署在 OneSystem 侧，**只有它** 需要作为 OIDC Client 对接 OneAuth。
2.  **Remote Nodes (Spoke)**: 10个、100个远端节点只需运行 `ssh_service`，通过 Token 加入 Central Cluster。**节点本身不需要配置 OIDC**，也不消耗 OneAuth Client 配额。

本指南为了方便单机闭环测试，采用了 **"Standalone 模式"** (即把自己既当 Hub 又当 Node)。

---

### 场景 A: 生产模式 - 加入现有集群 (推荐)
*如果您已经有一个对接好 OneAuth 的 Teleport 中心集群 (假设地址为 `teleport.onesystem.com:3025`)*，则远端部署非常简单，**无需注册 Hydra Client**：

```bash
# 1. 在中心集群生成 Token
# tctl tokens add --type=node --ttl=1h

# 2. 在远端节点配置 /etc/teleport.yaml
version: v3
teleport:
  nodename: tegra-ubuntu-10
  auth_servers: ["teleport.onesystem.com:3025"] # 指向中心集群
  auth_token: "<TOKEN>"

ssh_service:
  enabled: "yes"
  labels:
    env: prod
    type: bare-metal
    
# Proxy 和 Auth 服务统统关闭
proxy_service:
  enabled: "no"
auth_service:
  enabled: "no"
```
这样，用户登录中心集群 (通过 OneAuth) 后，即可直接跳转访问此节点。

---

### 场景 B: 测试模式 - 独立单机集群 (本测试使用)
*如果您还没有中心集群，或者想验证“由 OneSystem 纳管**全新的**独立集群”*，则需要按以下步骤配置 (即把远端当做一个微型中心集群)。

**注意**: 这需要注册 Hydra Client，仅用于测试或“边缘自治集群”场景。

#### 3.1 准备 OneAuth Client (仅场景 B 需要)
```bash
# ... (Hydra client registration command)
hydra clients create ... --callbacks https://<REMOTE-IP>:3080/...
```

#### 3.2 配置 Standalone 集群
```bash
# /etc/teleport.yaml (包含 auth_service 和 proxy_service 的完整配置)
# ... (Reference previous config)
```
*(详细配置见上文快照或保持不变)*

### 3.3 验证登录
1. 访问 `https://180.152.69.194:3080`。
2. 选择 "Login with OneAuth"。
3. 跳转至 OneAuth 登录并同意授权。
4. 成功登录 Teleport Dashboard。

---

## 4. OneSystem 验证测试

回到**本地运行 OneSystem 的环境**。

### 4.1 编写 `incus_config.json`
OneSystem CLI 目前尚未完全暴露 Incus 驱动的动态注册命令 (CLI目前主要针对 AWS/Aliyun)，我们直接通过 `one apply` 资源定义来验证，或者修改源码硬编码配置进行测试。
**为了标准化测试，我们假设您使用 `kubectl` 风格的资源定义**。

请确保您本地有 `client.crt` 和 `client.key`。

### 4.2 创建资源定义文件 `demo-incus.yaml`

```yaml
# 1. 定义 Provider (假设 OneSystem 已实现 Provider CRD，或通过配置加载)
# 目前 Phase 2 主要是硬编码 Driver init。
# 可以在 pkg/controller/manager.go 或 main.go 中找到 Incus Provider 的初始化位置
# 临时修改 cmd/one/main.go 或相关启动参数指向您的 ip/crt/key
```

**测试方案调整**:
由于目前 CLI `config` 主要存储 API Server 的 AccessToken，而 Driver 的配置是在 API Server 启动时加载的。为了测试方便，请按以下步骤操作：

1.  **启动 API Server 时注入配置**:
    修改 `cmd/api-server/main.go` (或配置文件 `config.yaml`)，初始化 Incus 驱动：
    ```go
    // 伪代码示例
    incusDriver, _ := incus.NewIncusProvider("https://<REMOTE-IP>:8443", "./client.crt", "./client.key")
    manager.RegisterDriver(incusDriver)
    ```

2.  **创建 Container 资源 (`one apply -f container.yaml`)**:
    ```yaml
    apiVersion: v1
    kind: Machine
    metadata:
      name: test-container-01
      labels:
        type: container  # 指定为容器模式
    spec:
      provider: incus
      image: "images:ubuntu/22.04" # Incus 镜像别名
      sku: "default"               # Profile
      sshKey: "ssh-rsa AAAAB3Nza..." # 您的本地公钥
    ```

3.  **创建 VM 资源 (`one apply -f vm.yaml`)**:
    ```yaml
    apiVersion: v1
    kind: Machine
    metadata:
      name: test-vm-01
      labels:
        type: vm         # 指定为 VM 模式 (关键!)
    spec:
      provider: incus
      image: "images:ubuntu/22.04"
      sku: "default"
      sshKey: "ssh-rsa AAAAB3Nza..."
    ```

### 4.4 验证连接：直连模式 vs Proxy 模式

您有公网 IP，因此可以测试两种模式：

#### 方案 A: **Proxy 模式 (标准)**
使用 Teleport 反向隧道。
1.  确保 VM 内 Teleport Node 启动并连接 Center Proxy。
2.  `one ssh <vm-name>` (无需关心 IP)。

#### 方案 B: **直连模式 (Manual Port Mapping)**
如果您想绕过 Proxy 直接测试 SSH 连接：

1.  **宿主机直连**:
    ```bash
    ssh root@<REMOTE-PUBLIC-IP>
    ```

2.  **VM 直连 (需端口映射)**:
    由于 VM 在私有网段 (`10.x.x.x`)，需要将其端口暴露到公网。
    ```bash
    # 在远端服务器执行
    # 将 VM 的 22 端口映射到宿主机的 10022 端口
    incus config device add test-vm-01 ssh-port proxy listen=tcp:0.0.0.0:10022 connect=tcp:127.0.0.1:22
    ```
    
    然后直接连接：
    ```bash
    ssh root@<REMOTE-PUBLIC-IP> -p 10022
    ```

    或者更新 OneSystem 资源定义 (`one edit machine test-vm-01`)：
    ```yaml
    spec:
      sshPort: 10022
      hostname: <REMOTE-PUBLIC-IP>
    ```
    然后执行 `one ssh test-vm-01`。

## 总结步骤

1.  [远端] `apt install incus` & `incus admin init`
2.  [远端] `incus config set core.https_address :8443` & `core.trust_password`
3.  [本地] 生成 `client.crt/key`。
4.  [远端] `incus config trust add-certificate client.crt`
5.  [本地] 更新 API Server 配置指向远端 IP 和证书。
6.  [本地] `one apply` 创建 VM/容器。
7.  [远端] `incus list` 确认实例运行。
