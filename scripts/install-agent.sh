#!/bin/bash
# OneSystem Agent Installation Script
# Usage:
#   curl -sfL https://one-system.h2os.cloud/install-agent.sh | sudo bash -s -- \
#     --server https://one-system.h2os.cloud --token <bootstrap-token>
#
#   Or manually:
#     sudo bash install-agent.sh --server https://one-system.h2os.cloud --token <bootstrap-token>

set -e

# ── Colors ──
RED='\033[0;31m'; GREEN='\033[0;32m'; CYAN='\033[0;36m'; YELLOW='\033[1;33m'; NC='\033[0m'
log()  { echo -e "${GREEN}[✓]${NC} $1"; }
info() { echo -e "${CYAN}[→]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }
err()  { echo -e "${RED}[✗]${NC} $1"; exit 1; }

# ── Defaults ──
AGENT_BIN="/usr/local/bin/onesystem-agent"
DOWNLOAD_BASE=""
SERVER_URL=""
TOKEN=""
NAMESPACE=""

# ── Parse args ──
while [[ $# -gt 0 ]]; do
    case $1 in
        --server)   SERVER_URL="$2"; shift 2 ;;
        --token)    TOKEN="$2"; shift 2 ;;
        --namespace) NAMESPACE="$2"; shift 2 ;;
        --download) DOWNLOAD_BASE="$2"; shift 2 ;;
        *)          err "Unknown option: $1" ;;
    esac
done

[ -z "$SERVER_URL" ] && err "--server is required"
[ -z "$TOKEN" ] && err "--token is required"

# ── Check root ──
[ "$(id -u)" -ne 0 ] && err "This script must be run as root (use sudo)"

echo ""
echo -e "${CYAN}==========================================${NC}"
echo -e "${CYAN}  OneSystem Agent Installation${NC}"
echo -e "${CYAN}==========================================${NC}"
echo ""
echo "  Server:    ${SERVER_URL}"
echo "  Namespace: ${NAMESPACE:-<auto>}"
echo ""

# ── Detect architecture ──
ARCH=$(uname -m)
case "$ARCH" in
    x86_64)  ARCH_SUFFIX="linux-amd64" ;;
    aarch64) ARCH_SUFFIX="linux-arm64" ;;
    *)       err "Unsupported architecture: $ARCH" ;;
esac
info "Architecture: ${ARCH} (${ARCH_SUFFIX})"

# ── Download or check binary ──
if [ -f "$AGENT_BIN" ]; then
    log "Agent binary already exists: $AGENT_BIN"
    $AGENT_BIN version
else
    if [ -n "$DOWNLOAD_BASE" ]; then
        info "Downloading agent from ${DOWNLOAD_BASE}..."
        curl -sfL "${DOWNLOAD_BASE}/onesystem-agent-${ARCH_SUFFIX}" -o "$AGENT_BIN" || err "Download failed"
    elif [ -f "/tmp/onesystem-agent" ]; then
        info "Using /tmp/onesystem-agent"
        cp /tmp/onesystem-agent "$AGENT_BIN"
    else
        err "Agent binary not found. Either:\n  1. Place it at /tmp/onesystem-agent\n  2. Use --download <url> to specify download URL\n  3. Install manually: scp onesystem-agent-${ARCH_SUFFIX} root@node:/usr/local/bin/onesystem-agent"
    fi
    chmod +x "$AGENT_BIN"
    log "Agent binary installed: $AGENT_BIN"
    $AGENT_BIN version
fi

# ── Run agent install ──
info "Running agent install..."
INSTALL_CMD="$AGENT_BIN install --server $SERVER_URL --token $TOKEN"
[ -n "$NAMESPACE" ] && INSTALL_CMD="$INSTALL_CMD --namespace $NAMESPACE"

$INSTALL_CMD

echo ""
echo -e "${GREEN}==========================================${NC}"
echo -e "${GREEN}  Installation Complete!${NC}"
echo -e "${GREEN}==========================================${NC}"
echo ""
echo "  Verify:  systemctl status onesystem-agent"
echo "  Logs:    journalctl -u onesystem-agent -f"
echo "  Status:  onesystem-agent status"
echo ""
