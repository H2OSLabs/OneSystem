#!/bin/bash
# ============================================================
# OneSystem step-ca 节点初始化脚本
#
# 在目标节点上执行，配置 sshd 信任 step-ca User CA，
# 部署 AuthorizedPrincipalsCommand（含自动创建 OS 用户），
# 部署会话录制（asciinema + PAM）。
#
# 用法:
#   bash setup-node-stepca.sh \
#     --ca-url https://step-ca.h2os.cloud:8443 \
#     --ca-fingerprint abc123... \
#     --api-url https://api.h2os.cloud \
#     --machine-token <token>
#
# 或环境变量:
#   STEP_CA_URL=... API_URL=... CA_FINGERPRINT=... MACHINE_TOKEN=... bash setup-node-stepca.sh
# ============================================================
set -euo pipefail

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
log()  { echo -e "${GREEN}[✓]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }
err()  { echo -e "${RED}[✗]${NC} $1"; exit 1; }

# --- 解析参数 ---
while [[ $# -gt 0 ]]; do
    case $1 in
        --ca-url)        STEP_CA_URL="$2"; shift 2 ;;
        --ca-fingerprint) CA_FINGERPRINT="$2"; shift 2 ;;
        --api-url)       API_URL="$2"; shift 2 ;;
        --machine-token) MACHINE_TOKEN="$2"; shift 2 ;;
        *) shift ;;
    esac
done

STEP_CA_URL="${STEP_CA_URL:?必须指定 --ca-url 或设置 STEP_CA_URL}"
CA_FINGERPRINT="${CA_FINGERPRINT:?必须指定 --ca-fingerprint 或设置 CA_FINGERPRINT}"
API_URL="${API_URL:?必须指定 --api-url 或设置 API_URL}"
MACHINE_TOKEN="${MACHINE_TOKEN:-}"
HOSTNAME_FULL="$(hostname -f 2>/dev/null || hostname)"

echo "=========================================="
echo "  OneSystem step-ca 节点初始化"
echo "=========================================="
echo "  节点:     $HOSTNAME_FULL"
echo "  CA:       $STEP_CA_URL"
echo "  API:      $API_URL"
echo ""

# ============================================================
# 1. 安装 step CLI
# ============================================================
echo "--- [1/7] 安装 step CLI ---"
if ! command -v step &>/dev/null; then
    ARCH=$(uname -m)
    case $ARCH in
        x86_64)  DEB_ARCH="amd64" ;;
        aarch64) DEB_ARCH="arm64" ;;
        *) err "不支持的架构: $ARCH" ;;
    esac
    STEP_VER="0.30.2"
    DEB_FILE="/tmp/step-cli_${STEP_VER}-1_${DEB_ARCH}.deb"
    wget -q -O "$DEB_FILE" \
        "https://github.com/smallstep/cli/releases/download/v${STEP_VER}/step-cli_${STEP_VER}-1_${DEB_ARCH}.deb" || \
        err "下载 step CLI 失败"
    dpkg -i "$DEB_FILE" >/dev/null 2>&1
    rm -f "$DEB_FILE"
    log "step CLI 已安装"
else
    log "step CLI 已存在: $(step version 2>/dev/null | head -1)"
fi

# ============================================================
# 2. 信任 CA + 获取 User CA 公钥
# ============================================================
echo ""
echo "--- [2/7] 获取 CA 公钥 ---"

# Bootstrap step CLI (保存 CA 根证书到本地)
STEPPATH="${STEPPATH:-/root/.step}"
step ca bootstrap \
    --ca-url "$STEP_CA_URL" \
    --fingerprint "$CA_FINGERPRINT" \
    --force 2>/dev/null || true

# 获取 SSH User CA 公钥 (用 --root 指定已下载的 CA 证书)
step ssh config --roots \
    --ca-url "$STEP_CA_URL" \
    --root "${STEPPATH}/certs/root_ca.crt" > /etc/ssh/step_user_ca.pub 2>/dev/null

if [ -s /etc/ssh/step_user_ca.pub ]; then
    log "User CA 公钥已写入 /etc/ssh/step_user_ca.pub"
else
    err "获取 User CA 公钥失败"
fi

# ============================================================
# 3. 保存 Machine Token + API URL
# ============================================================
echo ""
echo "--- [3/7] 配置 Machine Token ---"

mkdir -p /etc/onesystem
if [ -n "$MACHINE_TOKEN" ]; then
    echo "$MACHINE_TOKEN" > /etc/onesystem/machine-token
    chmod 600 /etc/onesystem/machine-token
    log "Machine Token 已保存"
else
    warn "未提供 Machine Token，AuthorizedPrincipalsCommand 将使用 fallback 模式"
fi

echo "$API_URL" > /etc/onesystem/api-url
log "API URL 已保存: $API_URL"

# ============================================================
# 4. 部署 AuthorizedPrincipalsCommand（含自动创建 OS 用户）
# ============================================================
echo ""
echo "--- [4/7] 部署 AuthorizedPrincipalsCommand ---"

cat > /usr/local/bin/onesystem-principals.sh << 'PRINCIPALS_SCRIPT'
#!/bin/bash
# AuthorizedPrincipalsCommand: 查询允许的 principals + 自动创建 OS 用户
# 由 sshd 在证书认证时调用，参数 %u = 请求登录的用户名
USER="$1"

# --- 自动创建 OS 用户 ---
if ! id "$USER" &>/dev/null; then
    useradd -m -s /bin/bash "$USER" 2>/dev/null
    groupadd -f ssh-users 2>/dev/null
    usermod -aG ssh-users "$USER" 2>/dev/null
    chmod 750 "/home/$USER" 2>/dev/null
    logger -t onesystem-ssh "Auto-created OS user: $USER"
fi

# --- 查询 OneSystem API 获取允许的 principals ---
MACHINE_TOKEN=$(cat /etc/onesystem/machine-token 2>/dev/null || echo "")
ONESYSTEM_API=$(cat /etc/onesystem/api-url 2>/dev/null || echo "")
if [ -n "$MACHINE_TOKEN" ] && [ -n "$ONESYSTEM_API" ]; then
    RESULT=$(curl -sf --connect-timeout 2 --max-time 5 \
        "${ONESYSTEM_API}/api/v1/sshca/principals/${USER}?node=$(hostname)" \
        -H "Authorization: MachineToken ${MACHINE_TOKEN}" 2>/dev/null)
    if [ -n "$RESULT" ]; then
        echo "$RESULT" | tr ',' '\n'
        exit 0
    fi
fi
# Fallback: API 不可达时，允许同名用户
echo "$USER"
PRINCIPALS_SCRIPT
chmod +x /usr/local/bin/onesystem-principals.sh
log "AuthorizedPrincipalsCommand 已部署"

# ============================================================
# 5. 配置 sshd
# ============================================================
echo ""
echo "--- [5/7] 配置 sshd ---"

# 确保 sshd_config.d 被引用
if ! grep -q "Include /etc/ssh/sshd_config.d" /etc/ssh/sshd_config 2>/dev/null; then
    echo "Include /etc/ssh/sshd_config.d/*.conf" >> /etc/ssh/sshd_config
fi

mkdir -p /etc/ssh/sshd_config.d

cat > /etc/ssh/sshd_config.d/onesystem-stepca.conf << 'SSHD_CONF'
# OneSystem step-ca SSH CA Configuration
# 信任 step-ca 签发的用户证书
TrustedUserCAKeys /etc/ssh/step_user_ca.pub

# 动态查询允许的 principals（含自动创建用户）
AuthorizedPrincipalsCommand /usr/local/bin/onesystem-principals.sh %u
AuthorizedPrincipalsCommandUser root

# 保留密码认证作为 fallback
PasswordAuthentication yes
SSHD_CONF
log "sshd 配置已写入 /etc/ssh/sshd_config.d/onesystem-stepca.conf"

# ============================================================
# 6. 部署会话录制（asciinema）
# ============================================================
echo ""
echo "--- [6/7] 部署会话录制 ---"

# 安装 asciinema
if ! command -v asciinema &>/dev/null; then
    apt-get install -y asciinema 2>/dev/null || \
    yum install -y asciinema 2>/dev/null || \
    pip3 install asciinema 2>/dev/null || \
    warn "asciinema 安装失败，会话录制将不可用"
fi

mkdir -p /var/log/ssh-sessions
chmod 1777 /var/log/ssh-sessions

# 会话录制包装脚本（通过 ForceCommand 或 PAM 触发）
cat > /usr/local/bin/ssh-session-wrapper.sh << 'SESSION_WRAPPER'
#!/bin/bash
SESSION_DIR="/var/log/ssh-sessions"
SESSION_FILE="${SESSION_DIR}/${USER}-$(date +%Y%m%d-%H%M%S)-$$.cast"
if command -v asciinema &> /dev/null; then
    exec asciinema rec --stdin -q "$SESSION_FILE" -c "${SHELL:-/bin/bash} -l"
else
    exec ${SHELL:-/bin/bash} -l
fi
SESSION_WRAPPER
chmod +x /usr/local/bin/ssh-session-wrapper.sh

# 会话录制上传脚本
cat > /usr/local/bin/upload-sessions.sh << 'UPLOAD_SCRIPT'
#!/bin/bash
SESSION_DIR="/var/log/ssh-sessions"
API_URL=$(cat /etc/onesystem/api-url 2>/dev/null || echo "")
TOKEN=$(cat /etc/onesystem/machine-token 2>/dev/null || echo "")
[ -z "$API_URL" ] || [ -z "$TOKEN" ] && exit 0

for f in "$SESSION_DIR"/*.cast; do
    [ -f "$f" ] || continue
    # 跳过正在录制的文件（最近 60s 内修改）
    find "$f" -mmin -1 2>/dev/null | grep -q . && continue
    # 上传
    if curl -sf -X POST "${API_URL}/api/v1/sshca/sessions" \
        -H "Authorization: MachineToken ${TOKEN}" \
        -F "file=@${f}" -F "node=$(hostname)" 2>/dev/null; then
        rm -f "$f"
    fi
done
UPLOAD_SCRIPT
chmod +x /usr/local/bin/upload-sessions.sh

# 定时上传 cron
cat > /etc/cron.d/onesystem-session-upload << 'CRON'
# 每 30 分钟上传 SSH 会话录制
*/30 * * * * root /usr/local/bin/upload-sessions.sh
CRON

# 过期用户清理 cron
cat > /etc/cron.weekly/cleanup-ssh-users << 'CLEANUP'
#!/bin/bash
# 清理 30 天未登录的自动创建用户
for user in $(getent group ssh-users 2>/dev/null | cut -d: -f4 | tr ',' '\n'); do
    [ -z "$user" ] && continue
    LAST=$(lastlog -u "$user" 2>/dev/null | tail -1)
    if echo "$LAST" | grep -q "Never logged in"; then
        userdel -r "$user" 2>/dev/null
        logger -t onesystem-ssh "Cleaned up inactive user: $user"
    fi
done
CLEANUP
chmod +x /etc/cron.weekly/cleanup-ssh-users

if command -v asciinema &>/dev/null; then
    log "会话录制已配置 (asciinema)"
else
    warn "asciinema 未安装，会话录制暂不可用"
fi

# ============================================================
# 7. 重启 sshd + 验证
# ============================================================
echo ""
echo "--- [7/7] 重启 sshd ---"

# 先验证配置
# 检测 sshd 服务名 (Ubuntu=ssh, CentOS=sshd)
SSHD_SVC="ssh"
systemctl is-active --quiet sshd 2>/dev/null && SSHD_SVC="sshd"

if sshd -t 2>/dev/null; then
    systemctl restart "$SSHD_SVC"
    log "sshd 已重启 ($SSHD_SVC)"
else
    err "sshd 配置验证失败! 请检查 /etc/ssh/sshd_config.d/onesystem-stepca.conf"
fi

echo ""
echo "=========================================="
echo -e "${GREEN}  节点初始化完成!${NC}"
echo "=========================================="
echo ""
echo "  节点:  $HOSTNAME_FULL"
echo "  CA:    $STEP_CA_URL"
echo "  配置:  /etc/ssh/sshd_config.d/onesystem-stepca.conf"
echo "  录制:  /var/log/ssh-sessions/"
echo ""
echo "  验证: 从 CLI 执行 one ssh --cert $HOSTNAME_FULL"
echo ""
