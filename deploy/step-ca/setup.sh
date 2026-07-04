#!/bin/bash
# ============================================================
# OneSystem step-ca SSH CA — 部署脚本
#
# 架构:
#   step-ca.h2os.cloud:8443  ← step-ca 直接暴露（自签 TLS）
#   api.h2os.cloud:443       ← Traefik/Nginx → API Server（不变）
#
# 前提:
#   - DNS: step-ca.h2os.cloud → 本机 IP（你去加）
#   - 本机已有 PostgreSQL
#   - 防火墙放通 8443 端口
#
# 用法:
#   sudo bash setup.sh                      # 交互模式
#   sudo bash setup.sh --defaults           # 使用默认值（快速部署）
#   sudo bash setup.sh --uninstall          # 卸载
# ============================================================
set -euo pipefail

# --- 颜色 ---
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; CYAN='\033[0;36m'; NC='\033[0m'
log()  { echo -e "${GREEN}[✓]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }
err()  { echo -e "${RED}[✗]${NC} $1"; exit 1; }
info() { echo -e "${CYAN}[i]${NC} $1"; }

# --- 默认配置 ---
CA_DOMAIN="step-ca.h2os.cloud"
CA_PORT=8443
CA_NAME="OneSystem SSH CA"
DB_HOST="127.0.0.1"
DB_PORT=5432
DB_USER="stepca"
DB_NAME="stepca"
PROVISIONER_NAME="onesystem-api"
STEPPATH="/etc/step-ca"
STEP_USER="step"
JWK_OUTPUT_DIR="/etc/onesystem"

USE_DEFAULTS=false
DO_UNINSTALL=false

for arg in "$@"; do
    case $arg in
        --defaults)   USE_DEFAULTS=true ;;
        --uninstall)  DO_UNINSTALL=true ;;
    esac
done

# --- 卸载 ---
if [ "$DO_UNINSTALL" = true ]; then
    echo "卸载 step-ca..."
    systemctl stop step-ca 2>/dev/null || true
    systemctl disable step-ca 2>/dev/null || true
    rm -f /etc/systemd/system/step-ca.service
    systemctl daemon-reload
    warn "systemd 服务已移除"
    warn "数据目录 $STEPPATH 未删除（手动 rm -rf $STEPPATH）"
    warn "数据库 $DB_NAME 未删除（手动 sudo -u postgres dropdb $DB_NAME）"
    exit 0
fi

# --- 交互收集配置 ---
echo ""
echo "=========================================="
echo "  OneSystem step-ca SSH CA 部署"
echo "=========================================="
echo ""

if [ "$USE_DEFAULTS" = false ]; then
    read -rp "step-ca 域名 [${CA_DOMAIN}]: " input
    CA_DOMAIN="${input:-$CA_DOMAIN}"

    read -rp "监听端口 [${CA_PORT}]: " input
    CA_PORT="${input:-$CA_PORT}"

    read -rp "PostgreSQL 主机 [${DB_HOST}]: " input
    DB_HOST="${input:-$DB_HOST}"

    read -rp "PostgreSQL 端口 [${DB_PORT}]: " input
    DB_PORT="${input:-$DB_PORT}"

    read -rp "PostgreSQL 用户名 [${DB_USER}]: " input
    DB_USER="${input:-$DB_USER}"

    read -rsp "PostgreSQL 密码: " DB_PASSWORD
    echo ""
    if [ -z "$DB_PASSWORD" ]; then
        err "密码不能为空"
    fi

    read -rp "JWK 密钥输出目录 [${JWK_OUTPUT_DIR}]: " input
    JWK_OUTPUT_DIR="${input:-$JWK_OUTPUT_DIR}"
else
    DB_PASSWORD="${STEP_CA_DB_PASSWORD:?请设置环境变量 STEP_CA_DB_PASSWORD}"
fi

CA_DNS="${CA_DOMAIN},localhost,$(hostname -f 2>/dev/null || hostname)"

echo ""
info "配置确认:"
info "  域名:       ${CA_DOMAIN}:${CA_PORT}"
info "  DNS Names:  ${CA_DNS}"
info "  PostgreSQL: ${DB_USER}@${DB_HOST}:${DB_PORT}/${DB_NAME}"
info "  数据目录:   ${STEPPATH}"
info "  JWK 输出:   ${JWK_OUTPUT_DIR}"
echo ""

if [ "$USE_DEFAULTS" = false ]; then
    read -rp "确认部署? [Y/n]: " confirm
    if [[ "$confirm" =~ ^[Nn] ]]; then
        echo "已取消"
        exit 0
    fi
fi

# ============================================================
# Step 1: 安装
# ============================================================
echo ""
echo "--- [1/9] 安装 step-ca + step CLI ---"

STEP_CLI_VER="0.30.2"
STEP_CA_VER="0.30.2"

install_deb() {
    local name="$1" url="$2" deb="/tmp/${name}.deb"
    info "下载 ${name}..."
    if ! wget -q -O "$deb" "$url"; then
        err "下载失败: $url"
    fi
    dpkg -i "$deb" >/dev/null 2>&1
    rm -f "$deb"
}

if ! command -v step &>/dev/null; then
    install_deb "step-cli" \
        "https://github.com/smallstep/cli/releases/download/v${STEP_CLI_VER}/step-cli_${STEP_CLI_VER}-1_amd64.deb"
    command -v step &>/dev/null || err "step CLI 安装失败"
    log "step CLI 已安装: $(step version 2>/dev/null | head -1)"
else
    log "step CLI 已安装: $(step version 2>/dev/null | head -1)"
fi

if ! command -v step-ca &>/dev/null; then
    install_deb "step-ca" \
        "https://github.com/smallstep/certificates/releases/download/v${STEP_CA_VER}/step-ca_${STEP_CA_VER}-1_amd64.deb"
    command -v step-ca &>/dev/null || err "step-ca 安装失败"
    log "step-ca 已安装: $(step-ca version 2>/dev/null | head -1)"
else
    log "step-ca 已安装: $(step-ca version 2>/dev/null | head -1)"
fi

# ============================================================
# Step 2: 系统用户
# ============================================================
echo ""
echo "--- [2/9] 创建系统用户 ---"

if ! id "$STEP_USER" &>/dev/null; then
    useradd --system --home "$STEPPATH" --shell /bin/false "$STEP_USER"
    log "用户 $STEP_USER 已创建"
else
    log "用户 $STEP_USER 已存在"
fi
mkdir -p "$STEPPATH"

# ============================================================
# Step 3: PostgreSQL
# ============================================================
echo ""
echo "--- [3/9] 配置 PostgreSQL ---"

if command -v psql &>/dev/null; then
    sudo -u postgres psql -tc "SELECT 1 FROM pg_roles WHERE rolname='$DB_USER'" | grep -q 1 || {
        sudo -u postgres psql -c "CREATE USER $DB_USER WITH PASSWORD '$DB_PASSWORD';"
        log "数据库用户 $DB_USER 已创建"
    }
    sudo -u postgres psql -tc "SELECT 1 FROM pg_database WHERE datname='$DB_NAME'" | grep -q 1 || {
        sudo -u postgres psql -c "CREATE DATABASE $DB_NAME OWNER $DB_USER;"
        log "数据库 $DB_NAME 已创建"
    }
    log "PostgreSQL 就绪"
else
    warn "psql 未找到，请确保 PostgreSQL 已手动配置"
fi

# ============================================================
# Step 4: 初始化 CA
# ============================================================
echo ""
echo "--- [4/9] 初始化 CA ---"

if [ ! -f "$STEPPATH/config/ca.json" ]; then
    # 生成密码
    openssl rand -hex 32 > "$STEPPATH/password.txt"
    chmod 600 "$STEPPATH/password.txt"

    STEPPATH="$STEPPATH" step ca init \
        --name "$CA_NAME" \
        --dns "$CA_DNS" \
        --address ":$CA_PORT" \
        --provisioner "admin" \
        --password-file "$STEPPATH/password.txt" \
        --ssh

    log "CA 初始化完成"
else
    log "CA 配置已存在，跳过初始化"
fi

# ============================================================
# Step 5: 配置 PostgreSQL 后端
# ============================================================
echo ""
echo "--- [5/9] 切换 PostgreSQL 存储 ---"

DB_URL="postgresql://${DB_USER}:${DB_PASSWORD}@${DB_HOST}:${DB_PORT}/${DB_NAME}?sslmode=disable"

python3 -c "
import json
ca_json = '$STEPPATH/config/ca.json'
with open(ca_json, 'r') as f:
    cfg = json.load(f)

# 切换到 PostgreSQL
cfg['db'] = {
    'type': 'postgresql',
    'dataSource': '$DB_URL',
    'database': '$DB_NAME'
}

# SSH 证书时长
claims = cfg.setdefault('authority', {}).setdefault('claims', {})
claims.update({
    'enableSSHCA': True,
    'minUserSSHCertDuration': '5m',
    'maxUserSSHCertDuration': '24h',
    'defaultUserSSHCertDuration': '8h',
    'minHostSSHCertDuration': '1h',
    'maxHostSSHCertDuration': '8760h',
    'defaultHostSSHCertDuration': '720h'
})

with open(ca_json, 'w') as f:
    json.dump(cfg, f, indent=2)
"
log "PostgreSQL 后端已配置"

# ============================================================
# Step 6: Provisioners
# ============================================================
echo ""
echo "--- [6/9] 添加 Provisioners ---"

# JWK Provisioner (API Server 代理签发证书)
info "添加 JWK Provisioner: $PROVISIONER_NAME"
STEPPATH="$STEPPATH" step ca provisioner add "$PROVISIONER_NAME" \
    --type JWK \
    --ssh \
    --create \
    --password-file "$STEPPATH/password.txt" 2>/dev/null && \
    log "JWK Provisioner 已添加" || \
    log "JWK Provisioner 已存在"

# SSHPOP Provisioner (Host 证书自动续签)
info "添加 SSHPOP Provisioner: host-renew"
STEPPATH="$STEPPATH" step ca provisioner add "host-renew" \
    --type SSHPOP \
    --ssh 2>/dev/null && \
    log "SSHPOP Provisioner 已添加" || \
    log "SSHPOP Provisioner 已存在"

# ============================================================
# Step 7: 生成 API Server 用的 JWK 密钥
# ============================================================
echo ""
echo "--- [7/9] 生成 API Server JWK 密钥 ---"

mkdir -p "$JWK_OUTPUT_DIR"
JWK_KEY_FILE="${JWK_OUTPUT_DIR}/stepca-jwk.pem"

if [ ! -f "$JWK_KEY_FILE" ]; then
    openssl ecparam -genkey -name prime256v1 -noout -out "$JWK_KEY_FILE" 2>/dev/null
    chmod 600 "$JWK_KEY_FILE"
    log "JWK 密钥已生成: $JWK_KEY_FILE"
else
    log "JWK 密钥已存在: $JWK_KEY_FILE"
fi

# ============================================================
# Step 8: systemd 服务
# ============================================================
echo ""
echo "--- [8/9] 配置 systemd ---"

# 设置文件权限
chown -R "$STEP_USER:$STEP_USER" "$STEPPATH"

# 写入 service 文件
cat > /etc/systemd/system/step-ca.service << EOF
[Unit]
Description=step-ca SSH CA for OneSystem
After=network-online.target postgresql.service
Wants=network-online.target

[Service]
Type=simple
User=${STEP_USER}
Group=${STEP_USER}
Environment=STEPPATH=${STEPPATH}
ExecStart=/usr/bin/step-ca ${STEPPATH}/config/ca.json --password-file ${STEPPATH}/password.txt
Restart=on-failure
RestartSec=5
TimeoutStopSec=30

# Security hardening
NoNewPrivileges=yes
ProtectSystem=full
ProtectHome=true
PrivateTmp=true
PrivateDevices=true
ReadWriteDirectories=${STEPPATH}

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable step-ca
log "systemd 服务已配置"

# ============================================================
# Step 9: 启动 + 验证
# ============================================================
echo ""
echo "--- [9/9] 启动并验证 ---"

systemctl restart step-ca
sleep 3

if systemctl is-active --quiet step-ca; then
    log "step-ca 运行中"
else
    err "step-ca 启动失败! 查看日志: journalctl -u step-ca -n 50"
fi

# 健康检查
if curl -sk "https://localhost:${CA_PORT}/health" | grep -q "ok"; then
    log "健康检查通过"
else
    warn "健康检查未通过（服务可能还在启动）"
fi

# 获取关键信息
CA_FINGERPRINT=$(step certificate fingerprint "$STEPPATH/certs/root_ca.crt" 2>/dev/null || echo "未知")

# 获取 User CA 公钥
USER_CA_PUB=$(STEPPATH="$STEPPATH" step ssh config --roots 2>/dev/null | head -1 || echo "")

# ============================================================
# 部署完成，输出摘要
# ============================================================
echo ""
echo "=========================================="
echo -e "${GREEN}  step-ca 部署成功!${NC}"
echo "=========================================="
echo ""
echo "  ┌─────────────────────────────────────────────────┐"
echo "  │  服务地址:  https://${CA_DOMAIN}:${CA_PORT}     "
echo "  │  内部地址:  https://localhost:${CA_PORT}        "
echo "  │  配置目录:  ${STEPPATH}                         "
echo "  │  CA 指纹:   ${CA_FINGERPRINT:0:24}...          "
echo "  │  JWK 密钥:  ${JWK_KEY_FILE}                    "
echo "  └─────────────────────────────────────────────────┘"
echo ""
echo "  ── 防火墙 ──"
echo "  确保端口 ${CA_PORT} 对外开放（节点需要访问）:"
echo "    ufw allow ${CA_PORT}/tcp"
echo "    # 或 iptables -A INPUT -p tcp --dport ${CA_PORT} -j ACCEPT"
echo ""
echo "  ── API Server .env 配置 ──"
echo "  将以下内容添加到 API Server 的 .env 文件:"
echo ""
echo "    STEP_CA_URL=https://localhost:${CA_PORT}"
echo "    STEP_CA_ROOT_FILE=${STEPPATH}/certs/root_ca.crt"
echo "    STEP_CA_JWK_KEY_FILE=${JWK_KEY_FILE}"
echo "    STEP_CA_PROVISIONER=${PROVISIONER_NAME}"
echo ""
echo "  ── 节点 sshd 配置 ──"
echo "  User CA 公钥（配置到节点 TrustedUserCAKeys）:"
if [ -n "$USER_CA_PUB" ]; then
    echo "    $USER_CA_PUB"
else
    echo "    (启动后执行: STEPPATH=$STEPPATH step ssh config --roots)"
fi
echo ""
echo "  ── 验证命令 ──"
echo "  curl -sk https://localhost:${CA_PORT}/health"
echo "  curl -sk https://${CA_DOMAIN}:${CA_PORT}/health   # 外部验证(DNS 生效后)"
echo "  systemctl status step-ca"
echo "  journalctl -u step-ca -f"
echo ""
