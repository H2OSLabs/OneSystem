#!/bin/bash
set -euo pipefail

# ============================================
# OneSystem Production Update Script
# ============================================
#
# 环境依赖 (线上服务器):
#   - Docker Engine 20+
#   - Docker Compose V2 (docker compose)
#   - PostgreSQL 15+ (宿主机运行，非 Docker)
#   - Traefik 已运行，docker network "traefik" 已存在
#   - curl (健康检查用)
#   - /app/one-system/.env 已配置
#   - /app/one-system/docker-compose.traefik.yml 已就位
#
# 环境依赖 (本地开发机):
#   - Docker Desktop / Docker Engine (构建镜像)
#   - SSH 密钥认证到线上服务器
#   - docker login registry.synnovator.com (推送镜像)
#
# Usage:
#   bash update.sh [TAG] [OPTIONS]
#
# Options:
#   --build        Build image locally
#   --push         Push image to registry
#   --host USER@IP SSH to remote host for deployment
#   --rollback     Rollback to previous image
#
# Examples:
#   bash update.sh latest --build --push --host root@prod  # 一键部署
#   bash update.sh latest --host root@prod                 # 仅远程拉取重启
#   bash update.sh latest --build                          # 本地构建并部署
#   bash update.sh --rollback --host root@prod             # 远程回滚

# ---- Configuration ----
REGISTRY="registry.synnovator.com"
IMAGE_NAME="one-system"
DEPLOY_ROOT="/app/one-system"
COMPOSE_FILE="docker-compose.traefik.yml"   # 线上默认 Traefik 模式
HEALTH_URL="http://localhost:8080/health"
HEALTH_TIMEOUT=30
HEALTH_INTERVAL=3
LAST_IMAGE_FILE="${DEPLOY_ROOT}/.last-image"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

log()  { echo -e "${GREEN}[✓]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }
err()  { echo -e "${RED}[✗]${NC} $1"; exit 1; }
info() { echo -e "${CYAN}[→]${NC} $1"; }

# ---- Parse options ----
IMAGE_TAG="latest"
SSH_HOST=""
DO_BUILD=false
DO_PUSH=false
DO_ROLLBACK=false
_EXPECT_HOST=false

for arg in "$@"; do
    if [ "$_EXPECT_HOST" = true ]; then
        SSH_HOST="$arg"
        _EXPECT_HOST=false
        continue
    fi
    case $arg in
        --build)    DO_BUILD=true ;;
        --push)     DO_PUSH=true ;;
        --rollback) DO_ROLLBACK=true ;;
        --host)     _EXPECT_HOST=true ;;
        --host=*)   SSH_HOST="${arg#*=}" ;;
        -*)         ;;
        *)          IMAGE_TAG="$arg" ;;
    esac
done

FULL_IMAGE="${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}"

# ---- Remote execution helper ----
remote_exec() {
    if [ -n "$SSH_HOST" ]; then
        ssh -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new "$SSH_HOST" "$@"
    else
        eval "$@"
    fi
}

# ---- Sync config files to remote ----
sync_configs() {
    if [ -z "$SSH_HOST" ]; then
        return
    fi
    local script_dir
    script_dir="$(cd "$(dirname "$0")" && pwd)"

    info "Syncing config files to remote..."
    remote_exec "mkdir -p ${DEPLOY_ROOT}"

    # docker-compose files
    scp -q "${script_dir}/docker-compose.yml" "${SSH_HOST}:${DEPLOY_ROOT}/docker-compose.yml" 2>/dev/null && \
        log "Synced docker-compose.yml" || true
    scp -q "${script_dir}/docker-compose.traefik.yml" "${SSH_HOST}:${DEPLOY_ROOT}/docker-compose.traefik.yml" 2>/dev/null && \
        log "Synced docker-compose.traefik.yml" || true

    # .env (only if not exists, never overwrite)
    remote_exec "test -f ${DEPLOY_ROOT}/.env" 2>/dev/null || {
        scp -q "${script_dir}/.env.example" "${SSH_HOST}:${DEPLOY_ROOT}/.env"
        warn ".env created from template — EDIT: ssh ${SSH_HOST} vi ${DEPLOY_ROOT}/.env"
    }
}

# ---- Pre-flight checks ----
preflight() {
    info "Pre-flight checks..."

    # Local: docker for build/push
    if [ "$DO_BUILD" = true ] || [ "$DO_PUSH" = true ]; then
        command -v docker >/dev/null 2>&1 || err "Docker not installed locally"
    fi

    # Remote: docker compose + traefik network + config files
    info "Deploy root: ${DEPLOY_ROOT}"
    info "Compose file: ${DEPLOY_ROOT}/${COMPOSE_FILE}"
    remote_exec "docker compose version >/dev/null 2>&1" || err "Remote: Docker Compose V2 not available"
    remote_exec "docker network ls --format '{{.Name}}' | grep -q traefik" || err "Remote: No traefik network found. Run 'docker network ls' to check."
    remote_exec "test -f ${DEPLOY_ROOT}/.env" || err "Remote: ${DEPLOY_ROOT}/.env not found."
    remote_exec "test -f ${DEPLOY_ROOT}/${COMPOSE_FILE}" || err "Remote: ${DEPLOY_ROOT}/${COMPOSE_FILE} not found."
    log "Pre-flight OK"
}

# ---- Functions ----

backup_current_image() {
    info "Backing up current image..."
    local digest
    digest=$(remote_exec "docker inspect one-system --format '{{.Image}}' 2>/dev/null || echo ''")
    if [ -n "$digest" ] && [ "$digest" != "" ]; then
        remote_exec "echo '${digest}' > ${LAST_IMAGE_FILE}"
        log "Backup: ${digest:0:24}..."
    else
        warn "No running container, skipping backup"
    fi
}

build_image() {
    info "Building: ${FULL_IMAGE}"
    local project_root
    project_root="$(cd "$(dirname "$0")/../.." && pwd)"
    if [ "$DO_PUSH" = true ]; then
        # buildx container driver: build and push directly from cache
        docker buildx build --push -t "${FULL_IMAGE}" -f "${project_root}/Dockerfile" "${project_root}"
        log "Image built & pushed"
        _ALREADY_PUSHED=true
    else
        # build and load into local docker for deployment
        docker buildx build --load -t "${FULL_IMAGE}" -f "${project_root}/Dockerfile" "${project_root}"
        log "Image built (loaded locally)"
    fi
}

push_image() {
    if [ "${_ALREADY_PUSHED:-false}" = true ]; then
        info "Already pushed during build, skipping"
        return
    fi
    info "Pushing: ${FULL_IMAGE}"
    docker push "${FULL_IMAGE}"
    log "Image pushed"
}

pull_and_restart() {
    info "Pulling and restarting (${COMPOSE_FILE})..."
    remote_exec "cd ${DEPLOY_ROOT} && docker compose -f ${COMPOSE_FILE} pull 2>/dev/null; docker compose -f ${COMPOSE_FILE} up -d"
    log "Container restarted"
}

health_check() {
    info "Health check (${HEALTH_TIMEOUT}s timeout)..."
    local elapsed=0
    while [ $elapsed -lt $HEALTH_TIMEOUT ]; do
        if remote_exec "curl -sf ${HEALTH_URL} >/dev/null 2>&1"; then
            log "Health check passed"
            return 0
        fi
        sleep $HEALTH_INTERVAL
        elapsed=$((elapsed + HEALTH_INTERVAL))
    done
    return 1
}

rollback() {
    warn "Rolling back..."
    local prev_image
    prev_image=$(remote_exec "cat ${LAST_IMAGE_FILE} 2>/dev/null || echo ''")
    if [ -z "$prev_image" ]; then
        err "No backup at ${LAST_IMAGE_FILE}. Cannot rollback."
    fi
    info "Restoring: ${prev_image:0:24}..."
    remote_exec "docker tag '${prev_image}' '${FULL_IMAGE}' 2>/dev/null || true"
    remote_exec "cd ${DEPLOY_ROOT} && docker compose -f ${COMPOSE_FILE} up -d"

    info "Verifying rollback..."
    if health_check; then
        log "Rollback successful"
    else
        err "Rollback failed! Manual fix needed:\n  ssh ${SSH_HOST:-localhost}\n  docker logs one-system"
    fi
}

show_status() {
    echo ""
    remote_exec "docker ps --filter 'name=one-system' --format 'table {{.Status}}\t{{.Image}}'" 2>/dev/null || true
}

# ---- Main ----
echo ""
echo -e "${CYAN}===========================================${NC}"
echo -e "${CYAN}  OneSystem Update${NC}"
echo -e "${CYAN}===========================================${NC}"
echo ""
echo "  Image:    ${FULL_IMAGE}"
echo "  Compose:  ${COMPOSE_FILE}"
[ -n "$SSH_HOST" ] && echo "  Host:     ${SSH_HOST}" || echo "  Host:     localhost"
echo "  Build:    ${DO_BUILD}  Push: ${DO_PUSH}"
echo ""

# Rollback mode
if [ "$DO_ROLLBACK" = true ]; then
    rollback
    show_status
    exit 0
fi

# Determine if we need remote deployment (anything beyond build+push)
NEED_DEPLOY=true
if [ "$DO_BUILD" = true ] || [ "$DO_PUSH" = true ]; then
    # If ONLY build/push (no --host, no remote deploy), skip remote checks
    if [ -z "$SSH_HOST" ] && [ "$DO_BUILD" = true ] && [ "$DO_PUSH" = true ]; then
        NEED_DEPLOY=false
    fi
fi

# Step 1: Build (local)
if [ "$DO_BUILD" = true ]; then
    command -v docker >/dev/null 2>&1 || err "Docker not installed locally"
    build_image
fi

# Step 2: Push (local → registry)
if [ "$DO_PUSH" = true ]; then
    command -v docker >/dev/null 2>&1 || err "Docker not installed locally"
    push_image
fi

# If only build/push, we're done
if [ "$NEED_DEPLOY" = false ]; then
    echo ""
    echo -e "${GREEN}===========================================${NC}"
    echo -e "${GREEN}  Build & Push Complete!${NC}"
    echo -e "${GREEN}===========================================${NC}"
    echo "  Image: ${FULL_IMAGE}"
    echo ""
    exit 0
fi

# Sync config files to remote (auto-create dirs, push compose files)
sync_configs

# Pre-flight (remote deployment checks)
preflight

# Step 3: Backup current image (remote)
backup_current_image

# Step 4: Pull and restart (remote)
pull_and_restart

# Step 5: Health check (remote)
if health_check; then
    echo ""
    echo -e "${GREEN}===========================================${NC}"
    echo -e "${GREEN}  Update Complete!${NC}"
    echo -e "${GREEN}===========================================${NC}"
    show_status
    echo ""
    [ -n "$SSH_HOST" ] && echo "  Logs: ssh ${SSH_HOST} docker logs -f one-system"
    echo "  URL:  https://one-system.h2os.cloud"
    echo ""
else
    warn "Health check failed after ${HEALTH_TIMEOUT}s!"
    rollback
    exit 1
fi
