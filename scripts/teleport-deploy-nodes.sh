#!/bin/bash
# Teleport Node Agent 批量部署脚本
# 在 Teleport Hub (tegra-ubuntu-10) 上执行
# 部署 Teleport v16.4.10 到集群中所有节点
set -e

TELEPORT_VERSION="16.4.10"
PROXY_SERVER="teleport.h2os.cloud:13443"
SSH_USER="nvidia"
SSH_PASS="${SSH_PASS:?Set SSH_PASS in the environment before running this script}"

# 节点列表 (排除 tegra-ubuntu-10 即 Hub 自身)
declare -A NODES=(
  ["tegra-ubuntu-01"]="180.152.69.206"
  ["tegra-ubuntu-02"]="180.152.69.198"
  ["tegra-ubuntu-03"]="180.152.69.234"
  ["tegra-ubuntu-04"]="180.152.69.238"
  ["tegra-ubuntu-05"]="180.152.69.218"
  ["tegra-ubuntu-06"]="180.152.69.214"
  ["tegra-ubuntu-07"]="180.152.69.210"
  ["tegra-ubuntu-08"]="180.152.69.222"
  ["tegra-ubuntu-09"]="180.152.69.202"
)

echo "========================================="
echo "Teleport Node Agent Batch Deployment"
echo "Hub: ${PROXY_SERVER}"
echo "Version: ${TELEPORT_VERSION}"
echo "Nodes: ${#NODES[@]}"
echo "========================================="

# 确保 sshpass 可用
if ! command -v sshpass &>/dev/null; then
  echo "[*] Installing sshpass..."
  sudo apt-get update -qq && sudo apt-get install -y -qq sshpass
fi

# Step 1: 检查已注册的节点
echo ""
echo "[Step 1] Checking existing Teleport nodes..."
EXISTING_NODES=$(sudo tctl nodes ls --format=text 2>/dev/null || true)
echo "$EXISTING_NODES"

# Step 2: 生成 join token (24h 有效)
echo ""
echo "[Step 2] Generating join token..."
TOKEN_OUTPUT=$(sudo tctl tokens add --type=node --ttl=24h 2>&1)
echo "$TOKEN_OUTPUT"
TOKEN=$(echo "$TOKEN_OUTPUT" | grep -oE '[a-f0-9]{32,}' | head -1)

if [ -z "$TOKEN" ]; then
  echo "ERROR: Failed to extract join token automatically."
  read -p "Please paste the token manually: " TOKEN
fi

echo "Join Token: ${TOKEN:0:8}..."

# Step 3: 部署到每个节点
SSH_OPTS="-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=10 -o LogLevel=ERROR"

deploy_node() {
  local NAME=$1
  local IP=$2

  echo ""
  echo "========================================="
  echo "[${NAME}] Deploying to ${IP}..."
  echo "========================================="

  # 检查连通性
  if ! sshpass -p "$SSH_PASS" ssh $SSH_OPTS ${SSH_USER}@${IP} "echo ok" &>/dev/null; then
    echo "[${NAME}] ✗ Cannot connect via SSH. Skipping."
    return 1
  fi

  # 检查是否已经安装并运行 (用 echo password | sudo -S)
  TELEPORT_STATUS=$(sshpass -p "$SSH_PASS" ssh $SSH_OPTS ${SSH_USER}@${IP} \
    "echo '${SSH_PASS}' | sudo -S systemctl is-active teleport 2>/dev/null || echo 'not-installed'" 2>/dev/null | tail -1)

  if [ "$TELEPORT_STATUS" = "active" ]; then
    echo "[${NAME}] Teleport already running, checking version..."
    REMOTE_VERSION=$(sshpass -p "$SSH_PASS" ssh $SSH_OPTS ${SSH_USER}@${IP} \
      "teleport version 2>/dev/null | grep -oP 'v\K[0-9.]+'" 2>/dev/null | tr -d '[:space:]')
    echo "[${NAME}] Current version: ${REMOTE_VERSION}"
    if [ "$REMOTE_VERSION" = "$TELEPORT_VERSION" ]; then
      # 还需确认 nodename 和 proxy_server 配置正确
      echo "[${NAME}] ✓ Already deployed with correct version. Skipping."
      return 0
    fi
    echo "[${NAME}] Version mismatch (${REMOTE_VERSION} != ${TELEPORT_VERSION}), upgrading..."
  fi

  echo "[${NAME}] Starting deployment..."

  # 生成远程部署脚本内容 (变量在本地展开)
  cat <<REMOTE_SCRIPT | sshpass -p "$SSH_PASS" ssh $SSH_OPTS ${SSH_USER}@${IP} "echo '${SSH_PASS}' | sudo -S bash -s"
set -e

echo "[${NAME}] Installing Teleport ${TELEPORT_VERSION}..."

# 检查架构
ARCH=\$(uname -m)
echo "[${NAME}] Architecture: \${ARCH}"

# 安装 Teleport
if ! command -v teleport &>/dev/null || ! teleport version 2>/dev/null | grep -q "${TELEPORT_VERSION}"; then
  cd /tmp
  if [ "\${ARCH}" = "aarch64" ]; then
    TELEPORT_PKG="teleport-${TELEPORT_VERSION}-linux-arm64-bin.tar.gz"
  else
    TELEPORT_PKG="teleport-${TELEPORT_VERSION}-linux-amd64-bin.tar.gz"
  fi
  TELEPORT_URL="https://cdn.teleport.dev/\${TELEPORT_PKG}"

  echo "[${NAME}] Downloading \${TELEPORT_URL}..."
  curl -sL -O "\${TELEPORT_URL}"
  tar xzf "\${TELEPORT_PKG}"
  cd teleport
  ./install
  cd /tmp && rm -rf teleport "\${TELEPORT_PKG}"
  echo "[${NAME}] Teleport installed."
else
  echo "[${NAME}] Teleport ${TELEPORT_VERSION} already installed."
fi

# 写入配置 (注意: 变量在 Hub 侧展开)
cat > /etc/teleport.yaml <<TELEPORT_CFG
version: v3
teleport:
  nodename: ${NAME}
  data_dir: /var/lib/teleport
  proxy_server: ${PROXY_SERVER}
  auth_token: ${TOKEN}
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
    env: production
    location: shanghai
    arch: aarch64
    gpu: nvidia-orin
    cluster: tegra
TELEPORT_CFG

echo "[${NAME}] Configuration written."

# 创建 systemd 服务 (如果不存在)
if [ ! -f /etc/systemd/system/teleport.service ]; then
cat > /etc/systemd/system/teleport.service <<'SVC'
[Unit]
Description=Teleport SSH Service
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/teleport start --config=/etc/teleport.yaml
ExecReload=/bin/kill -HUP \$MAINPID
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
SVC
  systemctl daemon-reload
fi

# 停止旧实例 + 清理旧 state (重新 join)
if [ -d /var/lib/teleport ] && [ -f /var/lib/teleport/host_uuid ]; then
  echo "[${NAME}] Cleaning old Teleport state for re-join..."
  systemctl stop teleport 2>/dev/null || true
  rm -rf /var/lib/teleport
fi

# 启动
systemctl enable teleport
systemctl restart teleport
sleep 3

if systemctl is-active teleport >/dev/null 2>&1; then
  echo "[${NAME}] ✓ Teleport started successfully."
else
  echo "[${NAME}] ✗ Teleport failed to start. Checking logs..."
  journalctl -u teleport --no-pager -n 20
  exit 1
fi
REMOTE_SCRIPT

  if [ $? -eq 0 ]; then
    echo "[${NAME}] ✓ Deployment complete."
  else
    echo "[${NAME}] ✗ Deployment FAILED."
  fi
}

# 逐个部署
for NAME in $(echo "${!NODES[@]}" | tr ' ' '\n' | sort); do
  IP=${NODES[$NAME]}
  deploy_node "$NAME" "$IP"
done

# Step 4: 验证所有节点
echo ""
echo "========================================="
echo "[Step 4] Verifying all nodes..."
echo "========================================="
sleep 5
sudo tctl nodes ls

echo ""
echo "Done! All nodes processed."
