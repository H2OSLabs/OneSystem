# OneSystem Agent 设计方案

> 版本：v1.0 | 日期：2026-03-27
> 状态：**待确认** — 确认后进入实施
> 定位：节点轻量级 Agent，自动注册资源 + SSH 用户管理 + 状态上报

---

## 目录

1. [设计目标与约束](#一设计目标与约束)
2. [整体架构](#二整体架构)
3. [Agent 核心功能](#三agent-核心功能)
4. [认证与通信](#四认证与通信)
5. [Agent 生命周期](#五agent-生命周期)
6. [API Server 侧改造](#六api-server-侧改造)
7. [CLI 集成](#七cli-集成)
8. [代码结构](#八代码结构)
9. [部署方案](#九部署方案)
10. [阶段性实施计划](#十阶段性实施计划)
11. [风险与缓解](#十一风险与缓解)

---

## 一、设计目标与约束

### 1.1 核心目标

| # | 目标 | 说明 |
|---|------|------|
| G1 | 资源自动注册 | Agent 启动时自动采集硬件信息，注册为 BareMetalServer/HostNode |
| G2 | SSH 用户管理 | 接收 API 指令，本地创建/删除 OS 用户（解决 sshd 用户必须存在问题）|
| G3 | sshd CA 配置 | 首次启动自动配置 TrustedUserCAKeys，无需手动脚本 |
| G4 | 状态上报 | 定期上报 CPU/内存/磁盘/网络/进程，更新资源 Status |
| G5 | Host 证书续签 | 定时向 step-ca 续签 SSH Host 证书 |
| G6 | 会话录制上传 | 监控 asciinema 录制文件，上传到 API Server |

### 1.2 设计约束

| 约束 | 说明 |
|------|------|
| 单二进制 | Go 编译，一个文件 + 一个 systemd unit，无外部依赖 |
| 不替代 sshd | Agent 不接管 SSH 连接，sshd 仍然是标准 OpenSSH |
| 主动出站 | Agent 主动连接 API Server（HTTPS），不需要开放入站端口 |
| 微内核架构 | Agent 作为 Extension 接入，通过 EventBus 事件驱动 |
| 安全 | Machine Token 认证，单节点单 token，可随时吊销 |

---

## 二、整体架构

### 2.1 架构总览

```
┌──────────────────────────────────────────────────────────────┐
│                      目标节点                                 │
│                                                               │
│   ┌──────────────────────┐     ┌─────────────────────┐       │
│   │  onesystem-agent     │     │  sshd (port 22)     │       │
│   │  (systemd 管理)      │     │                     │       │
│   │                      │     │  TrustedUserCAKeys   │       │
│   │  ┌────────────────┐  │     │  (agent 自动配置)    │       │
│   │  │ 资源注册       │  │     │                     │       │
│   │  │ 硬件采集       │  │     │  用户 (agent 创建)   │       │
│   │  │ 用户管理       │  │     └─────────────────────┘       │
│   │  │ sshd 配置      │  │                                    │
│   │  │ 心跳上报       │  │                                    │
│   │  │ 证书续签       │  │                                    │
│   │  │ 会话录制上传    │  │                                    │
│   │  └────────────────┘  │                                    │
│   └──────────┬───────────┘                                    │
│              │ HTTPS (主动出站)                                │
└──────────────┼────────────────────────────────────────────────┘
               │
               ▼
┌──────────────────────────────────────────────────────────────┐
│                   OneSystem API Server                        │
│                                                               │
│   ┌────────────────┐  ┌────────────────┐  ┌──────────────┐  │
│   │ /api/v1/agent  │  │ /api/v1/sshca  │  │ EventBus     │  │
│   │  /register     │  │  /cert         │  │              │  │
│   │  /heartbeat    │  │  /ca-keys      │  │ agent.*      │  │
│   │  /tasks        │  │                │  │ events       │  │
│   └────────────────┘  └────────────────┘  └──────────────┘  │
│                                                               │
│   ┌────────────────┐                                         │
│   │ step-ca        │                                         │
│   │ (SSH CA)       │                                         │
│   └────────────────┘                                         │
└──────────────────────────────────────────────────────────────┘
```

### 2.2 核心流程

#### 首次注册流程

```
1. 管理员在节点上执行: onesystem-agent install --server https://one-system.h2os.cloud --token <bootstrap-token>
2. Agent 下载 CA 公钥，配置 sshd TrustedUserCAKeys
3. Agent 采集硬件信息 (hostname, IP, CPU, RAM, disk, OS, GPU)
4. Agent 调用 POST /api/v1/agent/register 注册节点
5. API Server 创建 BareMetalServer 资源，生成 Machine Token
6. Agent 保存 Machine Token 到 /etc/onesystem/agent.yaml
7. Agent 启动心跳循环
```

#### SSH 用户创建流程

```
1. 用户执行: one ssh --cert nhrouter
2. CLI 调用: POST /api/v1/sshca/cert {logins: ["testuser"]}
3. API Server:
   a. 签发证书 (step-ca)
   b. 调用: POST /api/v1/agent/<node>/ensure-user {username: "testuser"}
   c. 或: 发布 EventBus 事件 "agent.ensure_user"
4. Agent (轮询 /tasks 或 WebSocket):
   a. 收到 ensure-user 任务
   b. 本地执行 useradd -m -s /bin/bash testuser
   c. 上报任务完成
5. CLI 收到证书，SSH 连接节点 (用户已存在)
```

#### 心跳 & 状态上报流程

```
每 60 秒:
  Agent → POST /api/v1/agent/heartbeat
  {
    "machine_token": "xxx",
    "hostname": "nhrouter",
    "status": {
      "phase": "running",
      "cpu_usage": 23.5,
      "memory_total": 16384,
      "memory_used": 8192,
      "disk_total": 500000,
      "disk_used": 120000,
      "load_avg": [1.2, 0.8, 0.5],
      "uptime": 864000,
      "agent_version": "0.1.0"
    }
  }
  API Server → 更新资源 Status
```

---

## 三、Agent 核心功能

### 3.1 资源自动注册

Agent 启动时采集节点信息，调用 API 注册资源：

```yaml
apiVersion: v1
kind: BareMetalServer
metadata:
  name: nhrouter                    # hostname
  namespace: <from config>          # 注册到指定 namespace
  labels:
    sshca: "true"
    agent: "true"
    os: ubuntu-24.04
    arch: amd64
    gpu: nvidia-orin                # 如果检测到 GPU
spec:
  hostname: 14.103.140.194          # 主 IP
  sshPort: 22
  user: root                        # 默认 SSH 用户
  agent:
    version: "0.1.0"
    machineId: "abc123..."          # /etc/machine-id
status:
  phase: running
  cpu: "8 cores (AMD EPYC 7402P)"
  memory: "16384 MB"
  disk: "500 GB"
  os: "Ubuntu 24.04 LTS"
  kernel: "6.8.0-36-generic"
  lastHeartbeat: "2026-03-27T10:00:00Z"
```

**硬件采集项**：

| 信息 | 来源 |
|------|------|
| Hostname | `os.Hostname()` |
| IP 地址 | `net.Interfaces()` → 非 loopback 的第一个 IPv4 |
| CPU | `/proc/cpuinfo` 或 `runtime.NumCPU()` |
| 内存 | `/proc/meminfo` |
| 磁盘 | `syscall.Statfs("/")` |
| OS 版本 | `/etc/os-release` |
| 内核 | `syscall.Uname()` |
| GPU | `nvidia-smi` (如果存在) |
| Machine ID | `/etc/machine-id` |

### 3.2 SSH 用户管理

Agent 接收用户管理任务并本地执行：

| 操作 | 命令 | 触发方式 |
|------|------|---------|
| 创建用户 | `useradd -m -s /bin/bash <user>` | API Server 在签发证书时下发 |
| 删除用户 | `userdel -r <user>` | 管理员操作或租约过期 |
| 添加 sudo | `usermod -aG sudo <user>` | 按 namespace role 决定 |

**任务队列模型**：

```json
// Agent 轮询 GET /api/v1/agent/tasks
{
  "tasks": [
    {
      "id": "task-001",
      "type": "ensure_user",
      "params": {
        "username": "testuser",
        "shell": "/bin/bash",
        "sudo": false
      },
      "created_at": "2026-03-27T10:00:00Z"
    }
  ]
}

// Agent 完成后 POST /api/v1/agent/tasks/task-001/complete
{
  "status": "completed",
  "message": "user testuser created"
}
```

### 3.3 sshd CA 自动配置

Agent 首次启动时自动配置 sshd：

1. 从 API Server 获取 User CA 公钥（`GET /api/v1/sshca/ca-keys`）
2. 写入 `/etc/ssh/step_user_ca.pub`
3. 写入 `/etc/ssh/sshd_config.d/onesystem.conf`
4. 验证配置 `sshd -t`
5. 重启 sshd

配置内容（同现有脚本，但由 Agent 自动管理）：

```
TrustedUserCAKeys /etc/ssh/step_user_ca.pub
AuthorizedPrincipalsCommand /usr/local/bin/onesystem-principals.sh %u
AuthorizedPrincipalsCommandUser root
PasswordAuthentication yes
```

### 3.4 心跳 & 状态上报

```go
// 每 60 秒
ticker := time.NewTicker(60 * time.Second)
for range ticker.C {
    status := collectStatus()  // CPU, RAM, disk, load, uptime
    api.Heartbeat(machineToken, status)
}
```

API Server 收到心跳后更新资源 `status` 字段。如果超过 3 分钟无心跳，标记资源 `status.phase = "unreachable"`。

### 3.5 Host 证书续签

如果启用了 Host 证书：

```go
// 每周检查一次
if certExpiresWithin(7 * 24 * time.Hour) {
    step ssh renew /etc/ssh/ssh_host_ecdsa_key-cert.pub /etc/ssh/ssh_host_ecdsa_key --force
    systemctl restart sshd
}
```

### 3.6 会话录制上传

监控 `/var/log/ssh-sessions/*.cast`，完成的录制文件（超过 60 秒未修改）自动上传：

```go
// 每 5 分钟扫描
for _, file := range glob("/var/log/ssh-sessions/*.cast") {
    if fileAge(file) > 60*time.Second {
        api.UploadSession(machineToken, file)
        os.Remove(file)
    }
}
```

---

## 四、认证与通信

### 4.1 Bootstrap Token（一次性注册令牌）

管理员在 API Server 上生成，用于 Agent 首次注册：

```bash
# CLI 生成 bootstrap token
one agent create-token --namespace team-a --ttl 1h
# 输出: onesystem-bootstrap-xxxxxxxxxxxx (有效期 1 小时)
```

Agent 用 bootstrap token 注册后，获得长期 Machine Token。Bootstrap token 一次性使用，注册后自动失效。

### 4.2 Machine Token（长期凭证）

- 32 字节随机 hex，注册时由 API Server 生成
- 存储在 `/etc/onesystem/agent.yaml`（权限 0600）
- 用于所有后续 Agent → API 通信
- 可被管理员吊销（API Server 侧删除）

### 4.3 API 认证中间件

新增 `MachineTokenAuth` 中间件，识别 `Authorization: MachineToken <token>` 头：

```go
func MachineTokenAuth() gin.HandlerFunc {
    return func(c *gin.Context) {
        header := c.GetHeader("Authorization")
        if !strings.HasPrefix(header, "MachineToken ") {
            c.Next() // 不是 machine token，交给下一个中间件
            return
        }
        token := strings.TrimPrefix(header, "MachineToken ")
        // 查询 DB：哪个资源的 status.machineToken == token
        resource := findResourceByMachineToken(token)
        if resource == nil {
            c.AbortWithStatusJSON(401, gin.H{"error": "invalid machine token"})
            return
        }
        c.Set("machine_token", token)
        c.Set("agent_resource_id", resource.ID)
        c.Set("agent_namespace", resource.GetNamespace())
        c.Next()
    }
}
```

### 4.4 通信协议

Agent 与 API Server 之间使用 HTTPS REST API（简单、可靠、无需额外依赖）。

**为什么不用 WebSocket/gRPC**：
- Agent 数量初期 < 100 台，轮询完全够用
- REST 更容易调试、防火墙友好
- 后续需要实时性时可加 Server-Sent Events (SSE)

**轮询间隔**：
- 心跳：60 秒
- 任务轮询：5 秒（签发证书时短暂加速到 1 秒）
- 会话上传：5 分钟
- 证书续签：每天检查一次

---

## 五、Agent 生命周期

### 5.1 安装

```bash
# 方式 1: 一键安装（推荐）
curl -sfL https://one-system.h2os.cloud/install-agent.sh | \
  sudo bash -s -- --server https://one-system.h2os.cloud --token <bootstrap-token>

# 方式 2: 手动安装
wget https://one-system.h2os.cloud/releases/onesystem-agent-linux-amd64
chmod +x onesystem-agent-linux-amd64
sudo mv onesystem-agent-linux-amd64 /usr/local/bin/onesystem-agent
sudo onesystem-agent install --server https://one-system.h2os.cloud --token <bootstrap-token>
```

### 5.2 安装流程

`onesystem-agent install` 执行以下步骤：

```
1. 验证 bootstrap token (GET /api/v1/agent/verify-token)
2. 采集硬件信息
3. 注册节点 (POST /api/v1/agent/register)
   → 返回: machine_token, ca_public_key, agent_config
4. 保存配置到 /etc/onesystem/agent.yaml
5. 配置 sshd (TrustedUserCAKeys, AuthorizedPrincipalsCommand)
6. 安装 asciinema (会话录制)
7. 创建 systemd service
8. 启动 agent
```

### 5.3 配置文件

`/etc/onesystem/agent.yaml`：

```yaml
server: https://one-system.h2os.cloud
machine_token: "a1b2c3d4..."
namespace: team-a
node_name: nhrouter

# step-ca (由注册时 API 返回)
ca_url: https://step-ca.h2os.cloud:8443
ca_fingerprint: "9d6399e0..."

# 功能开关
features:
  heartbeat: true           # 心跳上报
  heartbeat_interval: 60s   # 心跳间隔
  task_poll: true            # 任务轮询
  task_poll_interval: 5s     # 任务轮询间隔
  session_upload: true       # 会话录制上传
  host_cert_renew: false     # Host 证书续签（默认关闭）
```

### 5.4 运行

```bash
# systemd 管理
systemctl start onesystem-agent
systemctl status onesystem-agent
journalctl -u onesystem-agent -f

# 手动运行（调试）
onesystem-agent run --config /etc/onesystem/agent.yaml
```

### 5.5 卸载

```bash
sudo onesystem-agent uninstall
# 1. 停止 systemd 服务
# 2. 移除 sshd 配置
# 3. 移除 agent 二进制 + 配置
# 4. (可选) 从 API Server 注销
```

---

## 六、API Server 侧改造

### 6.1 新增 Agent API 端点

| 方法 | 路径 | 认证 | 说明 |
|------|------|------|------|
| POST | `/api/v1/agent/register` | Bootstrap Token | Agent 首次注册 |
| GET | `/api/v1/agent/verify-token` | Bootstrap Token | 验证 bootstrap token |
| POST | `/api/v1/agent/heartbeat` | Machine Token | 心跳上报 |
| GET | `/api/v1/agent/tasks` | Machine Token | 获取待执行任务 |
| POST | `/api/v1/agent/tasks/:id/complete` | Machine Token | 上报任务完成 |
| GET | `/api/v1/agent/config` | Machine Token | 获取最新配置 |

### 6.2 新增 `pkg/handlers/agent.go`

```go
type AgentHandler struct {
    repo       *db.ResourceRepository
    nsRepo     *db.NamespaceRepository
    taskStore  *AgentTaskStore       // 内存任务队列
    bus        eventbus.Bus
}

// POST /api/v1/agent/register
// 请求: { bootstrap_token, hostname, hardware_info, namespace }
// 响应: { machine_token, ca_public_key, agent_config }
func (h *AgentHandler) Register(c *gin.Context) { ... }

// POST /api/v1/agent/heartbeat
// 请求: { machine_token, status }
// 响应: 200 OK
func (h *AgentHandler) Heartbeat(c *gin.Context) { ... }

// GET /api/v1/agent/tasks
// 响应: { tasks: [...] }
func (h *AgentHandler) GetTasks(c *gin.Context) { ... }
```

### 6.3 任务下发机制

当 API Server 签发 SSH 证书时，如果目标节点有 Agent，自动下发 `ensure_user` 任务：

```go
// 在 SSHCAHandler.GenerateCert 中
func (h *SSHCAHandler) GenerateCert(c *gin.Context) {
    // ... 签发证书 ...

    // 如果目标节点有 agent，下发 ensure_user 任务
    if req.Node != "" {
        for _, login := range req.Logins {
            h.taskStore.AddTask(req.Node, AgentTask{
                Type: "ensure_user",
                Params: map[string]string{"username": login},
            })
        }
    }
}
```

Agent 轮询 `/tasks` 获取任务，执行后上报完成。

### 6.4 证书签发等待用户创建

为了保证用户在 SSH 前已创建，CLI 侧需要短暂等待：

```go
// CLI: one ssh --cert
certResp := api.RequestSSHCACert(...)
// 等待 agent 完成用户创建 (最长 5 秒)
api.WaitForTask(certResp.TaskID, 5*time.Second)
// 连接 SSH
ssh.Dial(...)
```

或更简单的方案：API Server 在签发证书时同步等待 Agent 完成：

```
CLI → API /sshca/cert
         ↓
    1. 签发证书
    2. 下发 ensure_user 任务
    3. 等待 Agent 完成 (poll task status, 最长 5s)
    4. 返回证书
         ↓
CLI → SSH (用户已存在)
```

### 6.5 Bootstrap Token 管理

```go
// 新增 Kind: AgentToken (短期令牌)
// 存储在资源表，TTL 后自动过期
type AgentBootstrapToken struct {
    Token     string    // 32 字节 hex
    Namespace string    // 注册到的 namespace
    CreatedBy string    // 创建者 user_id
    ExpiresAt time.Time // 过期时间
    Used      bool      // 是否已使用
}
```

---

## 七、CLI 集成

### 7.1 Agent 管理命令

```bash
# 生成 bootstrap token（管理员）
one agent create-token --namespace team-a --ttl 1h

# 查看已注册的 agent 节点
one get agents
one get agents --all-namespaces

# 查看节点详情（含硬件信息、心跳状态）
one get agent nhrouter

# 在节点上执行命令（通过 agent 任务）
one agent exec nhrouter -- useradd testuser

# 注销节点
one agent deregister nhrouter
```

### 7.2 SSH 命令改进

`one ssh --cert` 不再需要 `--host` 和 `--ns`，Agent 注册的资源自带这些信息：

```bash
# Agent 注册后，直接用资源名
one ssh --cert nhrouter

# 指定登录用户
one ssh --cert nhrouter --login testuser
```

---

## 八、代码结构

### 8.1 新增文件

```
cmd/
  agent/                          # Agent 入口
    main.go                       # 主入口

pkg/
  agent/                          # Agent 核心逻辑
    agent.go                      # Agent 主结构 + 生命周期
    config.go                     # 配置加载 (agent.yaml)
    collector.go                  # 硬件信息采集
    sshd.go                       # sshd 配置管理
    user.go                       # OS 用户管理
    heartbeat.go                  # 心跳上报
    tasks.go                      # 任务轮询 + 执行
    session.go                    # 会话录制上传
    install.go                    # 安装/卸载逻辑

  handlers/
    agent.go                      # Agent API 端点 (服务端)

  middleware/
    machine_token.go              # MachineToken 认证中间件

deploy/
  agent/
    onesystem-agent.service       # systemd unit
    install.sh                    # 一键安装脚本
```

### 8.2 修改文件

| 文件 | 改动 |
|------|------|
| `cmd/api-server/main.go` | 添加 AgentHandler 初始化 + 路由 |
| `pkg/handlers/sshca.go` | 签发证书时下发 ensure_user 任务 |
| `cmd/one/commands/ssh.go` | 去掉 ensureRemoteUser，改为等待 agent 任务 |
| `cmd/one/commands/agent.go` | 新增 agent 子命令 |
| `pkg/models/kind_registry.go` | 注册 AgentToken kind |
| `Makefile` | 添加 agent 构建目标 |
| `Dockerfile` | 添加 agent 二进制构建 |

---

## 九、部署方案

### 9.1 构建

```makefile
# Makefile
agent: ## 构建 Agent 二进制
	@echo "Building Agent..."
	@CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" \
		-o bin/onesystem-agent-linux-amd64 ./cmd/agent
	@CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" \
		-o bin/onesystem-agent-linux-arm64 ./cmd/agent
	@echo "[OK] Agent built"
```

### 9.2 分发

```
选项 A: API Server 提供下载（推荐）
  https://one-system.h2os.cloud/releases/onesystem-agent-linux-amd64
  https://one-system.h2os.cloud/releases/onesystem-agent-linux-arm64

选项 B: 镜像仓库
  registry.h2os.cloud/onesystem-agent:latest

选项 C: 直接 scp
  scp bin/onesystem-agent-linux-amd64 user@node:/usr/local/bin/onesystem-agent
```

### 9.3 节点安装流程

```bash
# 1. 管理员生成 token
one agent create-token --namespace team-a --ttl 1h
# 输出: onesystem-bt-a1b2c3d4...

# 2. 在目标节点执行
curl -sfL https://one-system.h2os.cloud/install-agent.sh | \
  sudo bash -s -- \
    --server https://one-system.h2os.cloud \
    --token onesystem-bt-a1b2c3d4...

# 或手动
sudo onesystem-agent install \
  --server https://one-system.h2os.cloud \
  --token onesystem-bt-a1b2c3d4...

# 3. 验证
one get bms nhrouter  # 应该看到自动注册的资源
```

### 9.4 systemd unit

```ini
[Unit]
Description=OneSystem Agent
After=network-online.target sshd.service
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/onesystem-agent run --config /etc/onesystem/agent.yaml
Restart=always
RestartSec=10

# 安全加固
NoNewPrivileges=no        # 需要 useradd 权限
ProtectSystem=full
ProtectHome=read-only
PrivateTmp=true

[Install]
WantedBy=multi-user.target
```

---

## 十、阶段性实施计划

### Phase A：最小可用 ✅ 已完成（2026-03-28）

**目标**：Agent 能注册、配置 sshd、创建用户、心跳

- [x] `cmd/agent/main.go` — 入口 (install / run / uninstall 子命令)
- [x] `pkg/agent/config.go` — 配置加载
- [x] `pkg/agent/collector.go` — 硬件采集
- [x] `pkg/agent/agent.go` — 安装流程 + 主循环 (心跳 + 任务轮询)
- [x] `pkg/agent/user.go` — 用户创建/删除
- [x] `pkg/agent/sshd.go` — sshd CA 自动配置
- [x] `pkg/agent/client.go` — API 通信客户端
- [x] `pkg/handlers/agent.go` — API 端点 (register, heartbeat, tasks, bootstrap tokens)
- [x] `pkg/middleware/machine_token.go` — MachineToken + BootstrapToken 中间件
- [x] `pkg/handlers/sshca.go` — 签发时下发 ensure_user 任务
- [x] 测试：install → 注册 → ssh --cert → 自动创建用户 → 证书登录成功

**验收结果**：
```
onesystem-agent install --server ... --token ...  → 自动注册 BareMetalServer + 配置 sshd CA
POST /sshca/cert {logins:["testuser"], node:"nhrouter"}  → 签发证书 + 下发 ensure_user
Agent 轮询 /tasks → useradd testuser  → 用户自动创建
ssh testuser@nhrouter (证书)  → 免密登录成功
```

### Phase B：架构改进 — 消除密码依赖 + 实时状态

**目标**：利用 Agent 消除 API Server 存储节点密码/密钥的需求，实现实时状态监控

| # | 改进项 | 现状 | Agent 后 | 优先级 |
|---|--------|------|----------|:------:|
| B1 | SSH 密码存储 | Secret 资源存密码 | 证书直连，无密码 | P0 |
| B2 | 资源状态 | BareMetalServer 无实时状态 | 心跳实时更新 CPU/内存/磁盘/负载 | P0 |
| B3 | 心跳超时检测 | 无 | 3 分钟无心跳标记 unreachable | P0 |
| B4 | Namespace RBAC → 节点用户 | 手动管理 | namespace 加/移人 → Agent 自动 useradd/userdel | P1 |
| B5 | 会话录制上传 | cron 每 30 分钟 | Agent 监听文件变化，立即上传 | P1 |
| B6 | CLI `one get agents` | 无 | 查看所有 Agent 节点状态 | P1 |

**具体任务**：

- [ ] 完善心跳数据采集：CPU 使用率、内存使用、磁盘使用、负载、进程数
- [ ] API Server 心跳超时检测（goroutine 每分钟扫描，3 分钟无心跳 → phase=unreachable）
- [ ] EventBus 订阅 `namespace.member_added/removed` → 下发 ensure_user / delete_user 任务
- [ ] `pkg/agent/session.go` — inotify 监听 /var/log/ssh-sessions/*.cast，完成后立即上传
- [ ] CLI `one get agents` / `one get agent <name>` — 展示心跳状态、硬件信息、管理的用户列表
- [ ] API `one ssh --cert nhrouter` 简化 — Agent 注册的资源自带 hostname，不需要 `--host`
- [ ] 去掉 `one ssh` 密码模式对 Secret 资源的强依赖（Agent 节点优先用证书）

### Phase C：高级功能 — 远程运维 + 自动化

**目标**：Agent 成为节点运维的统一入口

| # | 功能 | 说明 | 优先级 |
|---|------|------|:------:|
| C1 | Host 证书签发 + 续签 | Agent 自动申请 Host 证书，定期续签 | P1 |
| C2 | 远程命令执行 | `one agent exec nhrouter -- apt update` | P2 |
| C3 | 标签同步 | API 侧修改 labels → Agent 同步到本地配置 | P2 |
| C4 | Agent 自动升级 | API Server 检测新版本 → 下发升级任务 | P2 |
| C5 | SSE 替代轮询 | Server-Sent Events 实时推送任务，降低延迟 | P3 |
| C6 | 软件部署 | Agent 拉取 Docker 镜像、安装包、修改配置 | P3 |
| C7 | 监控告警集成 | 心跳数据对接 Prometheus/Grafana | P3 |

### Phase D：多平台 + 规模化

- [ ] Windows Agent（RDP 证书、WinRM）
- [ ] macOS Agent
- [ ] Agent 集群管理（批量升级、滚动更新）
- [ ] Agent 通信加密（mTLS）
- [ ] 大规模部署优化（> 1000 节点，分层代理）

---

## 十一、风险与缓解

| # | 风险 | 概率 | 影响 | 缓解 |
|---|------|:----:|:----:|------|
| R1 | Agent 异常退出 | 中 | 低 | systemd Restart=always + 心跳超时告警 |
| R2 | Machine Token 泄露 | 低 | 中 | Token 仅允许 agent/* 端点；可随时吊销 |
| R3 | 任务轮询延迟 | 中 | 低 | 签发证书时等待最长 5s；用户创建通常 < 1s |
| R4 | 节点网络不通 | 中 | 低 | sshd 密码认证 fallback；证书 8h TTL 不受影响 |
| R5 | Agent 二进制体积 | 低 | 低 | Go 静态编译 ~10MB；无外部依赖 |
| R6 | 与现有 Teleport Agent 冲突 | 低 | 低 | 两者完全独立（不同端口、不同配置文件） |

---

## 附录 A：Agent API 请求/响应示例

### 注册

```
POST /api/v1/agent/register
Authorization: BootstrapToken onesystem-bt-a1b2c3d4...

{
  "hostname": "nhrouter",
  "namespace": "team-a",
  "hardware": {
    "cpu": "8 cores (AMD EPYC 7402P)",
    "memory_mb": 16384,
    "disk_gb": 500,
    "os": "Ubuntu 24.04 LTS",
    "kernel": "6.8.0-36-generic",
    "arch": "amd64",
    "ips": ["14.103.140.194", "10.0.0.5"],
    "machine_id": "abc123..."
  }
}

→ 201 Created
{
  "machine_token": "a1b2c3d4e5f6...",
  "resource_id": "uuid-xxx",
  "ca_public_key": "ecdsa-sha2-nistp256 AAAA...",
  "ca_url": "https://step-ca.h2os.cloud:8443",
  "ca_fingerprint": "9d6399e0..."
}
```

### 任务获取

```
GET /api/v1/agent/tasks
Authorization: MachineToken a1b2c3d4e5f6...

→ 200 OK
{
  "tasks": [
    {
      "id": "task-abc123",
      "type": "ensure_user",
      "params": {"username": "testuser", "shell": "/bin/bash"},
      "created_at": "2026-03-27T10:00:00Z"
    }
  ]
}
```

### 心跳

```
POST /api/v1/agent/heartbeat
Authorization: MachineToken a1b2c3d4e5f6...

{
  "status": {
    "phase": "running",
    "cpu_percent": 23.5,
    "memory_total_mb": 16384,
    "memory_used_mb": 8192,
    "disk_total_gb": 500,
    "disk_used_gb": 120,
    "load_avg": [1.2, 0.8, 0.5],
    "uptime_seconds": 864000,
    "agent_version": "0.1.0",
    "users_managed": ["testuser", "alice"]
  }
}

→ 200 OK
```
