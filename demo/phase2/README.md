# OneSystem Phase 2 Demo

> **演示目标**: 展示 Namespace 资源隔离、团队 RBAC、资源转移、EventBus 适配器的端到端能力
> **API Server**: `https://api.h2os.cloud`
> **OneAuth**: `https://one-auth.h2os.cloud`
> **Teleport Hub**: `teleport.h2os.cloud:3022`
> **Incus**: `https://180.152.69.194:8443`
> **物理节点**: `180.152.69.206` (NVIDIA Jetson ARM64)

---

## 前置条件

### 1. 构建 CLI

```bash
make build
# 产出: ./bin/one
```

### 2. 配置 CLI 指向演示环境

```bash
# 配置演示上下文
./bin/one config set-context demo \
  --server https://api.h2os.cloud \
  --oneauth-url https://one-auth.h2os.cloud

./bin/one config use-context demo

# 验证配置
./bin/one config view
```

### 3. 验证 API 可达

```bash
curl https://api.h2os.cloud/health
# 期望: {"status":"healthy","version":"v1.0.0"}
```

---

## 演示用户角色说明

本次演示使用三个用户账号模拟多租户场景：

| 用户 | 角色说明 |
|------|---------|
| `alice` | Namespace owner，演示创建和管理 |
| `bob` | 被邀请的 editor，演示写权限 |
| `carol` | 被邀请的 viewer，演示只读边界 |

---

## 🎬 Phase 2 演示流程

### Act 1: 身份认证

```bash
# 以 alice 身份登录（浏览器 OAuth2 流程）
./bin/one login

# 验证身份
./bin/one whoami
# 期望: alice@h2os.cloud

# 查看配置状态
./bin/one config view
```

---

### Act 2: 资源管理基础（个人 Namespace）

Phase 2 的资源以 `kind + name + namespace` 三元组唯一标识。
未指定 namespace 时，默认使用个人 namespace（`user-<username>`）。

```bash
# 创建加密 Secret（写入个人 namespace）
./bin/one apply -f demo/phase2/resources/01-nvidia-node-secret.yaml

# 期望输出:
# ✓ Created Secret/nvidia-node-secret (namespace: user-alice)
# {
#   "kind": "Secret",
#   "metadata": { "name": "nvidia-node-secret", "namespace": "user-alice", ... },
#   "data": { "password": "ENC[SOPS,...]" }
# }

# 查看 Secret（默认 JSON 格式）
./bin/one get secret nvidia-node-secret
# 查看 Secret（YAML 格式，可见加密内容）
./bin/one get secret nvidia-node-secret -o yaml
# 期望: data.password: ENC[...]（SOPS 加密）

# 注册物理节点（BareMetalServer）
./bin/one apply -f demo/phase2/resources/02-nvidia-arm64-node.yaml

# 期望输出:
# ✓ Created BareMetalServer/nvidia-arm64-node (namespace: user-alice)

# 列出个人 namespace 中的资源（默认返回 user-alice 名空间）
./bin/one get secret
./bin/one get bms
```

> **注意**: `one get <type>` 默认只返回个人 namespace（`user-alice`）的资源。
> 要查看其他 namespace 的资源，需使用 OneQL 过滤（见下文）。

---

### Act 3: Namespace 团队管理 ⭐ Phase 2 新特性

```bash
# ── 创建团队 Namespace ──────────────────────────────────────────────

./bin/one ns create team-ops
# 期望: [OK] Namespace 'team-ops' created
# alice 自动成为 admin

# 查看所有可见 Namespace
./bin/one ns list
# 期望:
# NAME                 OWNER           MEMBERS
# user-alice           alice           1         (active)
# team-ops             alice           1

# 查看 team-ops 详情
./bin/one ns get team-ops
# 期望:
# Namespace: team-ops
# Owner:     alice
# Members:
#   - alice (admin)


# ── 邀请团队成员 ────────────────────────────────────────────────────

# 添加 bob 为 editor（可创建/修改资源，不能管理成员）
./bin/one ns add-member team-ops bob --role editor
# 期望: [OK] Added bob to namespace team-ops with role editor

# 添加 carol 为 viewer（只读）
./bin/one ns add-member team-ops carol --role viewer
# 期望: [OK] Added carol to namespace team-ops with role viewer

# 再次查看成员列表
./bin/one ns get team-ops
# 期望:
# Namespace: team-ops
# Owner:     alice
# Members:
#   - alice (admin)
#   - bob (editor)
#   - carol (viewer)


# ── 切换工作 Namespace ──────────────────────────────────────────────
# 说明: ns use 影响 apply/move 命令的默认 namespace，不影响 get

./bin/one ns use team-ops
# 期望: [OK] Active namespace set to 'team-ops'

# ns list 会标注当前活跃 namespace
./bin/one ns list
# 期望:
# NAME                 OWNER           MEMBERS
# user-alice           alice           1
# team-ops             alice           3         (active)
```

---

### Act 4: Namespace 资源隔离 ⭐ Phase 2 新特性

```bash
# ── 在 team-ops namespace 中创建资源 ────────────────────────────────

# 方式一：YAML 内嵌 namespace（声明式，推荐）
# 05-team-ops-secret.yaml 中声明了 metadata.namespace: team-ops
./bin/one apply -f demo/phase2/resources/05-team-ops-secret.yaml
# 期望:
# ✓ Created Secret/ops-db-creds (namespace: team-ops)

# 方式二：-n flag 覆盖（优先级高于 YAML 内嵌值和活跃 namespace）
./bin/one apply -f demo/phase2/resources/06-team-ops-node.yaml -n team-ops
# 期望:
# ✓ Created BareMetalServer/ops-compute-node (namespace: team-ops)

# namespace 优先级：-n flag > 活跃 namespace (ns use) > YAML metadata.namespace > user-<username>


# ── 查看 team-ops 内的资源（使用 OneQL namespace 过滤）────────────────

./bin/one get secret -q "namespace:team-ops"
# 期望: 只看到 ops-db-creds

./bin/one get bms -q "namespace:team-ops"
# 期望: 只看到 ops-compute-node


# ── 演示隔离效果 ────────────────────────────────────────────────────

# 查看个人 namespace 资源（默认行为）
./bin/one get secret
# 期望: 只看到 nvidia-node-secret（个人），看不到 ops-db-creds

./bin/one get bms
# 期望: 只看到 nvidia-arm64-node

# 查看 team-ops 资源（需指定 namespace）
./bin/one get secret -q "namespace:team-ops"
# 期望: 只看到 ops-db-creds
```

**亮点**: 同一 `kind/name` 可在不同 namespace 中独立存在，互不干扰。
资源隔离完全由服务端 RBAC 和 namespace 过滤保证。

---

### Act 5: RBAC 权限边界验证 ⭐ Phase 2 新特性

```bash
# ── 以 bob (editor) 身份登录 ────────────────────────────────────────

./bin/one login   # 使用 bob 账号
./bin/one whoami  # 期望: bob@h2os.cloud

# bob 可以在 team-ops 中创建资源（editor 权限）
./bin/one apply -f demo/phase2/resources/05-team-ops-secret.yaml
# 期望: ✓ Created/Updated Secret/ops-db-creds (namespace: team-ops)

# bob 不能管理成员（需要 admin）
./bin/one ns add-member team-ops dave --role viewer
# 期望: Error: failed to add member (status 403): {"error":"you must be a namespace admin to manage members"}

# bob 不能删除 namespace（只有 owner 可以）
./bin/one ns delete team-ops
# 期望: Error: failed (status 403): {"error":"only the namespace owner can delete it"}


# ── 以 carol (viewer) 身份登录 ──────────────────────────────────────

./bin/one login   # 使用 carol 账号
./bin/one whoami  # 期望: carol@h2os.cloud

# carol 可以查看 team-ops 资源（viewer 可读）
./bin/one get secret -q "namespace:team-ops"
# 期望: 返回资源列表（但 Secret data 不解密）

# carol 不能创建/修改资源（viewer 只读）
./bin/one apply -f demo/phase2/resources/05-team-ops-secret.yaml
# 期望: Error: failed to create resource (status 403): {"error":"you need editor or admin role in namespace 'team-ops'"}


# ── 切回 alice ──────────────────────────────────────────────────────
./bin/one login   # 重新以 alice 登录
./bin/one ns use team-ops
```

---

### Act 6: 资源转移（跨 Namespace）⭐ Phase 2 新特性

```bash
# 当前: nvidia-arm64-node 在 alice 个人 namespace (user-alice)

# 切回个人 namespace（移动操作使用当前活跃 namespace 作为 from）
./bin/one ns use user-alice

# 将节点转移到 team-ops
./bin/one move bms nvidia-arm64-node --to team-ops
# 期望: [OK] BareMetalServer/nvidia-arm64-node moved: user-alice → team-ops

# 验证：team-ops 中出现该节点
./bin/one get bms -q "namespace:team-ops"
# 期望: 包含 nvidia-arm64-node

# 验证：个人 namespace 中节点已消失
./bin/one get bms
# 期望: 空（无 BareMetalServer）

# 精确转移（当需要明确指定来源 namespace 时）
./bin/one move secret nvidia-node-secret \
  --from user-alice \
  --to team-ops
# 期望: [OK] Secret/nvidia-node-secret moved: user-alice → team-ops
```

**注意事项**:
- 资源类型使用小写（`secret`、`bms`、`machine` 等），CLI 自动归一化
- `--from` 可省略，默认从活跃 namespace 查找
- 转移条件：拥有资源所有权（或 admin）+ 目标 namespace 的 editor 以上权限
- 转移保留所有元数据，仅变更归属 namespace

---

### Act 7: SSH 直连（密码认证）

```bash
# 切换到 team-ops（nvidia-arm64-node 已在此 namespace）
./bin/one ns use team-ops

# SSH 到物理节点（密码自动从加密 Secret 读取解密）
./bin/one ssh bms nvidia-arm64-node

# 期望:
# Connecting to nvidia@180.152.69.206:22...
# [进入远程 shell]

# 验证:
# $ hostname   → tegra-ubuntu-10
# $ uname -m   → aarch64
# $ docker ps  → 查看运行中的容器
# $ exit
```

> **密码解密流程**: CLI 从 API 获取关联 Secret (`nvidia-node-secret`)，
> 自动解密 `data.password` 并用于 SSH 认证，整个过程无需手动操作。

---

### Act 8: Teleport SSH（证书认证 + 多租户隔离）

> **前提**: API Server 需配置 `TELEPORT_AUTH_SERVER` 和 `TELEPORT_BOT_IDENTITY_FILE`

```bash
# Teleport 模式：OneAuth 身份 → SSH 证书 → 直连节点 Teleport Agent (port 3022)
./bin/one ssh bms nvidia-arm64-node --teleport

# 期望:
# 🔐 Requesting Teleport certificate...
# ✅ Certificate issued for user: alice (expires: ...)
# Connecting to alice@180.152.69.206:3022 (Teleport cert auth)...
# [进入远程 shell，系统用户为 OneAuth 身份]

# 验证:
# $ whoami     → 基于 OneAuth 身份自动创建的系统用户（如 alice）
# $ ls -la ~   → 独立 home 目录（多租户隔离）
# $ exit
```

**Teleport 工作原理**:
1. CLI → API Server Certificate Bridge → 生成 SSH 证书（含 OneAuth 用户身份）
2. CLI 使用证书直接连接 `node:3022`（Teleport SSH agent 端口）
3. Teleport 验证证书，自动创建或映射系统用户

**EventBus 自动同步**: 当 alice 将 bob 加入 `team-ops` 时，
`namespace.member_added` 事件经 EventBus → TeleportAdapter → `tctl`，
自动在 Teleport 中创建 `onesystem-team-ops-editor` 角色并绑定给 bob。
bob 无需任何手动 Teleport 配置即可通过证书 SSH。

---

### Act 9: SSHFS 远程文件系统挂载

```bash
# SSH 同时将本地目录暴露给远端（反向 SFTP 隧道）
./bin/one ssh bms nvidia-arm64-node \
  --expose-fs \
  --local-dir ./demo/phase2

# 期望:
# SFTP Listening on remote: 127.0.0.1:22022 (Mapped to /path/to/demo/phase2)
# Connecting to nvidia@180.152.69.206:22...

# 在远程节点上挂载本地目录:
# $ mkdir -p /mnt/dev
# $ sshfs -p 22022 -o StrictHostKeyChecking=no root@127.0.0.1:/ /mnt/dev
# $ ls /mnt/dev           → 看到本地 demo/phase2 内容
# $ cat /mnt/dev/README.md
# $ fusermount -u /mnt/dev
# $ exit
```

> **原理**: `--expose-fs` 在 SSH 连接内建立反向端口转发，
> 在远端节点上监听 `127.0.0.1:22022`（默认），
> 远端可通过 SSHFS 连接该端口访问本地文件系统。
> 使用 `--remote-port` 自定义端口，`--local-dir` 指定本地目录。

---

### Act 10: Docker 容器管理（Namespace 作用域）

```bash
./bin/one ns use team-ops

# 在 team-ops namespace 中部署容器
./bin/one apply -f demo/phase2/resources/03-container-nginx.yaml -n team-ops
./bin/one apply -f demo/phase2/resources/04-container-alpine.yaml -n team-ops

# 查看容器状态（team-ops 下的容器）
./bin/one get container -q "namespace:team-ops"

# SSH 进入 Alpine 开发容器（自动检测 kind）
./bin/one ssh demo-alpine
# $ uname -m   → aarch64
# $ exit
```

---

### Act 11: Namespace 成员移除与权限回收

```bash
# 以 alice 身份操作（admin）
./bin/one login   # 确认 alice 登录

# 移除 carol 的访问权限
./bin/one ns remove-member team-ops carol
# 期望: [OK] Removed carol from namespace team-ops

# 验证 carol 的权限已失效：
# 以 carol 账号重新登录后:
# ./bin/one get secret -q "namespace:team-ops"
# → 返回空列表（已无访问权）

# EventBus 后台同步（约 1-3s）:
# namespace.member_removed → TeleportAdapter
#   → 自动撤销 carol 的 onesystem-team-ops-viewer 角色
```

---

### Act 12: 清理

```bash
# 以 alice 登录
./bin/one login
./bin/one ns use team-ops

# 删除演示容器
./bin/one delete container demo-nginx
./bin/one delete container demo-alpine

# 将资源移回个人 namespace（演示逆向转移）
./bin/one move bms nvidia-arm64-node --from team-ops --to user-alice
./bin/one move secret nvidia-node-secret --from team-ops --to user-alice

# 删除团队资源
./bin/one delete secret ops-db-creds
./bin/one delete bms ops-compute-node

# 删除 team-ops（仅 owner alice 可执行）
./bin/one ns delete team-ops
# 期望: [OK] Namespace 'team-ops' deleted

# 清理个人资源
./bin/one ns use user-alice
./bin/one delete bms nvidia-arm64-node
./bin/one delete secret nvidia-node-secret

./bin/one logout
```

---

## 架构总览

```
┌─── 用户 (alice / bob / carol) ─────────────────────────────────────┐
│                                                                     │
│  one login  ──→ OneAuth (one-auth.h2os.cloud)    OAuth2/OIDC       │
│  one ns     ──→ API Server (api.h2os.cloud)       Namespace RBAC   │
│  one apply  ──→ API Server                        声明式资源管理   │
│  one move   ──→ API Server                        跨 NS 资源转移   │
│  one get    ──→ API Server (OneQL 过滤)           资源查询         │
│  one ssh    ──→ 直连 / Teleport                   安全远程访问     │
│                                                                     │
└──────────────────────┬──────────────────────────────────────────────┘
                       │
                       ▼
┌─── OneSystem API Server (api.h2os.cloud) ──────────────────────────┐
│                                                                     │
│  ┌── Namespace RBAC ────────────────────────────────────────────┐  │
│  │  viewer / editor / admin  三级权限                            │  │
│  │  资源唯一键: kind + name + namespace                          │  │
│  │  列表查询: ?namespace=X 或 OneQL -q "namespace:X"            │  │
│  └──────────────────────────────────────────────────────────────┘  │
│                                                                     │
│  ┌── EventBus (Memory) ─────────────────────────────────────────┐  │
│  │  namespace.member_added   → TeleportAdapter → tctl 创建 Role │  │
│  │  namespace.member_removed → TeleportAdapter → tctl 撤销 Role │  │
│  │  resource.created         → IncusAdapter → Incus API         │  │
│  │  resource.updated         → IncusAdapter → Incus API         │  │
│  └──────────────────────────────────────────────────────────────┘  │
│                                                                     │
│  ┌── 驱动层 ────────────────────────────────────────────────────┐  │
│  │  Docker Driver  → 容器编排 (nvidia-arm64-node)               │  │
│  │  Incus Driver   → VM/LXC  (180.152.69.194:8443)             │  │
│  └──────────────────────────────────────────────────────────────┘  │
│                                                                     │
└─────────────────────────────────────────────────────────────────────┘
        │                     │                      │
        ▼                     ▼                      ▼
 Teleport Hub            Incus Server           NVIDIA Node
 teleport.h2os.cloud     180.152.69.194         180.152.69.206
 :3022 (SSH agent)       :8443 REST API         ARM64 / Ubuntu 22.04
```

---

## Phase 2 新增能力总览

| 能力 | CLI 命令 | 实现文件 |
|------|---------|---------|
| Namespace 创建/管理 | `one ns create/list/get/delete` | `pkg/handlers/namespace.go` |
| 团队成员 RBAC | `one ns add-member/remove-member` | `pkg/handlers/namespace.go` |
| 切换工作 Namespace | `one ns use <name>` | `cmd/one/commands/namespace.go` |
| Namespace 资源隔离 | `one apply -n <ns>` / `one get secret -q "namespace:<ns>"` | `pkg/handlers/resource.go` |
| 跨 NS 资源转移 | `one move <type> <name> --to <ns>` | `pkg/handlers/resource.go` |
| EventBus 解耦 | 内部自动触发 | `pkg/eventbus/`, `pkg/extension/` |
| Teleport Role 自动同步 | NS 成员变更时自动执行 | `pkg/extension/teleport_adapter.go` |
| Incus Project 自动同步 | 资源生命周期自动触发 | `pkg/extension/incus_adapter.go` |
| Teleport 证书 SSH | `one ssh --teleport <node>` | `cmd/one/commands/ssh.go` |
| SSHFS 反向隧道 | `one ssh --expose-fs <node>` | `cmd/one/commands/ssh.go` |

---

## CLI 命令速查

```bash
# Namespace 管理
one ns create <name>                              # 创建 namespace
one ns list                                       # 列出所有可见 namespace
one ns get <name>                                 # 查看 namespace 详情
one ns delete <name>                              # 删除 namespace（仅 owner）
one ns add-member <ns> <user> --role <role>       # 添加成员（viewer/editor/admin）
one ns remove-member <ns> <user>                  # 移除成员
one ns use <name>                                 # 切换活跃 namespace（影响 apply/move）

# 资源管理
one apply -f <file>                               # 创建/更新资源
one apply -f <file> -n <ns>                       # 指定 namespace（最高优先级）
one get <type>                                    # 列出个人 namespace 资源
one get <type> -q "namespace:<ns>"                # 列出指定 namespace 资源
one get <type> -q "label.env:demo"                # OneQL 标签过滤
one get <type> <name>                             # 查看单个资源
one get <type> <name> -o yaml                     # YAML 格式输出
one delete <type> <name>                          # 删除资源

# 资源转移
one move <type> <name> --to <ns>                  # 从活跃 namespace 移动到目标
one move <type> <name> --from <src> --to <dst>    # 精确指定来源 namespace

# SSH 访问
one ssh <name>                                    # 密码认证 SSH（自动检测 kind）
one ssh <type> <name>                             # 指定类型的密码认证 SSH
one ssh <name> --teleport                         # Teleport 证书认证 SSH
one ssh <name> --expose-fs                        # SSH + 反向 SSHFS 隧道
one ssh <name> --expose-fs --local-dir <dir>      # 指定暴露的本地目录
one ssh <name> --expose-fs --remote-port <port>   # 指定远端监听端口（默认 22022）
```

---

## 资源文件清单

| 文件 | Kind | Namespace | 说明 |
|------|------|-----------|------|
| `01-nvidia-node-secret.yaml` | Secret | 个人 (user-alice) | SSH 密码，SOPS 加密存储 |
| `02-nvidia-arm64-node.yaml` | BareMetalServer | 个人 (user-alice) | NVIDIA Jetson 物理节点 |
| `03-container-nginx.yaml` | Container | team-ops | Nginx ARM64 容器 |
| `04-container-alpine.yaml` | Container | team-ops | Alpine 开发容器 |
| `05-team-ops-secret.yaml` | Secret | team-ops | 团队数据库凭证（内嵌 namespace） |
| `06-team-ops-node.yaml` | BareMetalServer | team-ops | 团队计算节点（含 secretRef） |

---

## 故障排查

### CLI 无法连接 API

```bash
curl https://api.h2os.cloud/health
# 期望: {"status":"healthy","version":"v1.0.0"}

./bin/one config view

# 重设 context
./bin/one config set-context demo \
  --server https://api.h2os.cloud \
  --oneauth-url https://one-auth.h2os.cloud
./bin/one config use-context demo
```

### Token 过期

```bash
./bin/one login    # 重新登录
./bin/one whoami   # 验证身份
```

### 403 Forbidden 诊断

| 操作 | 原因 | 解决方式 |
|------|------|---------|
| `apply -n team-ops` | 当前用户在 team-ops 无 editor/admin 角色 | alice 执行 `ns add-member team-ops <user> --role editor` |
| `ns add-member` | 当前用户不是该 namespace 的 admin | 需 owner 或 superadmin 账号 |
| `ns delete` | 当前用户不是 namespace owner | 需以 owner 账号操作 |
| `move --to team-ops` | 当前用户在目标 namespace 无 editor 权限 | 先被加入为 editor |
| `get Secret -q "namespace:X"` | 当前用户不是 namespace X 的成员 | 返回空列表（不报 403） |

### `one get` 只显示个人资源

`one get <type>` 默认只返回 `user-<username>` namespace 的资源。
要查看指定 namespace 的资源：

```bash
# 使用 OneQL namespace 过滤
./bin/one get secret -q "namespace:team-ops"
./bin/one get bms -q "namespace:team-ops"

# 使用多条件 OneQL
./bin/one get bms -q "namespace:team-ops label.role:compute"
```

### apply 时 namespace 优先级混淆

```
-n <flag> > one ns use（活跃 namespace） > YAML metadata.namespace > user-<username>
```

示例：
```bash
# 活跃 namespace 是 team-ops
./bin/one ns use team-ops

# YAML 内嵌 namespace: prod，但 -n 覆盖为 staging
./bin/one apply -f resource.yaml -n staging
# → 资源写入 staging（-n flag 优先级最高）

# 无 -n flag，YAML 内嵌 namespace: prod
./bin/one apply -f resource.yaml
# → 资源写入 team-ops（活跃 namespace 覆盖 YAML 内嵌值）
```

### EventBus / Teleport 同步未生效

```bash
# API Server 需设置以下环境变量才会启用 TeleportAdapter:
# TELEPORT_PROXY_ADDR=teleport.h2os.cloud:3022（任意非空值即可启用）
# TCTL_PATH=/usr/local/bin/tctl（可选，默认 tctl）

# API Server 需设置以下环境变量才会启用 Certificate Bridge:
# TELEPORT_AUTH_SERVER=teleport.h2os.cloud:3025
# TELEPORT_BOT_IDENTITY_FILE=/etc/teleport/bot.json

# 检查 API Server 启动日志:
# ✅ Teleport Certificate Bridge initialized (Auth: teleport.h2os.cloud:3025)
# ❌（若无此行则 Certificate Bridge 未启用，--teleport 模式不可用）
```

### SOPS 未配置（Secret 明文存储）

```bash
# 检查 API Server 日志:
# "Warning: SOPS not configured, using NoOp secret manager"
# → data.password 以 ENC[NOOP,...] 格式存储（非真实加密）

# 生产环境需配置（任选其一）:
# SOPS_AGE_KEY=<age-private-key>
# SOPS_AGE_KEY_FILE=/path/to/age.key
# AWS_ACCESS_KEY_ID=... (AWS KMS)
# GOOGLE_APPLICATION_CREDENTIALS=... (GCP KMS)
```
