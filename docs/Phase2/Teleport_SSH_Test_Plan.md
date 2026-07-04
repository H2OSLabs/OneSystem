# Teleport SSH 访问测试方案

> 测试目标：通过 Teleport Hub 中转，SSH 访问位于电信宽带内网的服务器。

## 环境

| 角色 | 主机名 | IP | 说明 |
|------|--------|-----|------|
| Teleport Hub | tegra-ubuntu-10 | 180.152.69.194 | Auth+Proxy, 端口 13443 |
| 目标 Node | (待命名) | 180.152.69.206 | 测试 SSH 目标 |
| OneAuth Server | iZuf6j1sceb6djk5xd55ogZ | 阿里云 | tbot 运行处 |
| 测试客户端 | 本地 Windows | - | tsh 客户端 |

**关键点**: Node Agent 通过**反向隧道** (outbound) 连接 Hub，无需 Node 侧开放任何入站端口。

---

## 测试步骤

### 步骤 1: 生成 Node Join Token

📍 **Teleport Hub (180.152.69.194)**

```bash
sudo tctl tokens add --type=node --ttl=1h
# 记录输出的 token
```

### 步骤 2: 在目标服务器部署 Teleport Agent

📍 **目标服务器 (180.152.69.206)**

```bash
# 1. 安装 Teleport
curl https://goteleport.com/static/install.sh | bash -s 16.4.10

# 2. 写入配置 (Node Agent 模式)
cat <<'EOF' | sudo tee /etc/teleport.yaml
version: v3
teleport:
  nodename: node-nvidia-tegra-01
  data_dir: /var/lib/teleport
  # 通过反向隧道连接 Hub，Node 不需要开启任何入站端口
  proxy_server: teleport.h2os.cloud:13443
  auth_token: 303e1a8e1ca1114d579edc4d45d74523
  log:
    output: stderr
    severity: INFO

auth_service:
  enabled: false

proxy_service:
  enabled: false

ssh_service:
  enabled: true
  listen_addr: 0.0.0.0:3022
  labels:
    env: test
    location: shanghai
    os: ubuntu
    role: compute
EOF

# 3. 启动
sudo systemctl enable teleport
sudo systemctl start teleport

# 4. 验证
sudo systemctl status teleport
sudo journalctl -u teleport -f --no-pager -n 20
```

成功标志 (日志中应看到):
```
INFO Connected to cluster cluster_name:teleport.h2os.cloud
INFO Service is starting in tunnel mode.
```

### 步骤 3: 在 Hub 确认节点注册

📍 **Teleport Hub (180.152.69.194)**

```bash
sudo tctl nodes ls
# 应该看到 node-206
```

### 步骤 4: 创建管理员用户 (如尚未创建)

📍 **Teleport Hub (180.152.69.194)**

```bash
sudo tctl users add admin --roles=editor,access --logins=root,ubuntu,nvidia
# 记录 Invite URL，在浏览器中完成注册
# https://teleport.h2os.cloud:13443/web/invite/<token>
```

### 步骤 5: 客户端测试 SSH

📍 **本地电脑 (Windows)**

```powershell
# 下载 tsh (Windows): https://goteleport.com/download/
# 或使用 scoop: scoop install teleport

# 1. 登录 Teleport
tsh login --proxy=teleport.h2os.cloud:13443 --insecure --user=admin

# 2. 查看可用节点
tsh ls

# 预期输出:
# Node Name  Address        Labels
# ---------- -------------- ----------------
# node-206   ⟵ Tunnel       env=test, ...

# 3. SSH 连接
tsh ssh root@node-206

# 4. 带命令执行
tsh ssh root@node-206 "hostname && uname -a"
```

### 步骤 6: Web UI 测试

浏览器打开 `https://teleport.h2os.cloud:13443`：
1. 登录管理员账户
2. 点击左侧 "Servers"
3. 找到 node-206，点击 "Connect" → 选择用户 → 打开 Web Terminal

---

## 验证清单

| # | 检查项 | 预期结果 | 状态 |
|---|--------|----------|------|
| 1 | Node Agent 启动 | systemctl status 显示 active | ⬜ |
| 2 | Hub 节点列表 | `tctl nodes ls` 显示 node-206 | ⬜ |
| 3 | tsh 登录 | 成功获取证书 | ⬜ |
| 4 | tsh ls | 显示已注册节点 | ⬜ |
| 5 | tsh ssh | 成功 SSH 到 node-206 | ⬜ |
| 6 | Web UI SSH | 浏览器终端可用 | ⬜ |
| 7 | 审计日志 | Hub 上能查看 SSH 会话记录 | ⬜ |

---

## 故障排查

### Node Agent 无法连接 Hub

```bash
# 检查 Node 是否能连通 Hub
curl -v --connect-timeout 5 https://teleport.h2os.cloud:13443
# 如果超时，检查 Node 的出站网络

# 查看 Teleport Agent 日志
sudo journalctl -u teleport -f --no-pager
```

### tsh 报错 "certificate signed by unknown authority"

```bash
# 使用 --insecure 跳过证书验证 (测试阶段)
tsh login --proxy=teleport.h2os.cloud:13443 --insecure --user=admin
```

### Node 显示为 "⟵ Tunnel" 而非 IP 地址

这是**正常行为**，表示 Node 通过反向隧道连接，不需要直接网络可达。
