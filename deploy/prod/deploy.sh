#!/bin/bash
set -e

# ============================================
# OneSystem Production Deployment Script
# ============================================
#
# Usage:
#   bash deploy.sh [TAG] [OPTIONS]
#
# Options:
#   --build     Build image from source
#   --push      Push image to registry (requires --build)
#   --traefik   Deploy Traefik reverse proxy
#
# Examples:
#   bash deploy.sh latest --build          # Build and deploy
#   bash deploy.sh v1.2.0 --build --push   # Build, push, deploy
#   bash deploy.sh latest --traefik        # Deploy with Traefik

DEPLOY_ROOT="/app/one-system"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
REGISTRY="registry.synnovator.com"
IMAGE_NAME="one-system"
IMAGE_TAG="${1:-latest}"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

log()  { echo -e "${GREEN}[✓]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }
err()  { echo -e "${RED}[✗]${NC} $1"; exit 1; }

# Parse options
DEPLOY_TRAEFIK=false
DO_BUILD=false
DO_PUSH=false
for arg in "$@"; do
    case $arg in
        --traefik) DEPLOY_TRAEFIK=true ;;
        --build)   DO_BUILD=true ;;
        --push)    DO_PUSH=true ;;
    esac
done

# ---- Pre-flight checks ----
echo "=========================================="
echo "  OneSystem Production Deployment"
echo "=========================================="
echo ""

command -v docker >/dev/null 2>&1 || err "Docker not installed"
docker compose version >/dev/null 2>&1 || err "Docker Compose V2 not available"
log "Docker ready"

if command -v psql >/dev/null 2>&1; then
    if pg_isready -q 2>/dev/null; then
        log "PostgreSQL running"
    else
        warn "PostgreSQL not running: sudo systemctl start postgresql"
    fi
else
    warn "psql not found, ensure PostgreSQL is running on host"
fi

# ---- Create directory structure ----
echo ""
echo "--- Creating directories ---"
mkdir -p "${DEPLOY_ROOT}/config"
mkdir -p "${DEPLOY_ROOT}/teleport/identity"
mkdir -p "${DEPLOY_ROOT}/teleport/bot"
mkdir -p "${DEPLOY_ROOT}/traefik/letsencrypt"
mkdir -p "${DEPLOY_ROOT}/traefik/conf.d"
mkdir -p "${DEPLOY_ROOT}/traefik/logs"
mkdir -p "${DEPLOY_ROOT}/logs"
log "Directories created at ${DEPLOY_ROOT}"

# ---- Copy config files ----
echo ""
echo "--- Configuring ---"

# .env
if [ ! -f "${DEPLOY_ROOT}/.env" ]; then
    cp "${SCRIPT_DIR}/.env.example" "${DEPLOY_ROOT}/.env"
    warn ".env created — EDIT: vi ${DEPLOY_ROOT}/.env"
    ENV_NEEDS_EDIT=true
else
    log ".env exists"
fi

# tbot.yaml
if [ ! -f "${DEPLOY_ROOT}/config/tbot.yaml" ]; then
    cp "${SCRIPT_DIR}/tbot.yaml" "${DEPLOY_ROOT}/config/tbot.yaml"
    warn "tbot.yaml created — EDIT: vi ${DEPLOY_ROOT}/config/tbot.yaml"
    TBOT_NEEDS_EDIT=true
else
    log "tbot.yaml exists"
fi

# docker-compose
cp "${SCRIPT_DIR}/docker-compose.yml" "${DEPLOY_ROOT}/docker-compose.yml"
log "docker-compose.yml updated"

# Traefik config
if [ "$DEPLOY_TRAEFIK" = true ]; then
    cp "${SCRIPT_DIR}/docker-compose.traefik.yml" "${DEPLOY_ROOT}/docker-compose.traefik.yml"
    cp "${SCRIPT_DIR}/traefik/conf.d/onesystem.yml" "${DEPLOY_ROOT}/traefik/conf.d/onesystem.yml"
    log "Traefik config copied"
fi

# ---- Build or Pull image ----
echo ""
echo "--- Preparing image ---"

if [ "$DO_BUILD" = true ]; then
    PROJECT_ROOT="$(cd "${SCRIPT_DIR}/../.." && pwd)"
    log "Building: ${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}"
    docker build -t "${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}" -f "${PROJECT_ROOT}/Dockerfile" "${PROJECT_ROOT}"
    log "Image built"

    if [ "$DO_PUSH" = true ]; then
        docker push "${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}"
        log "Image pushed"
    fi
else
    log "Using image: ${REGISTRY}/${IMAGE_NAME}:${IMAGE_TAG}"
fi

# ---- Setup PostgreSQL database ----
echo ""
echo "--- Database ---"

if command -v psql >/dev/null 2>&1 && pg_isready -q 2>/dev/null; then
    if sudo -u postgres psql -lqt | cut -d \| -f 1 | grep -qw onesystem; then
        log "Database 'onesystem' exists"
    else
        warn "Creating database..."
        sudo -u postgres psql -c "CREATE USER onesystem WITH PASSWORD 'onesystem';" 2>/dev/null || true
        sudo -u postgres psql -c "CREATE DATABASE onesystem OWNER onesystem;" 2>/dev/null || true
        log "Database created (remember to update password in .env)"
    fi
else
    warn "Skipping database check"
fi

# ---- Check if config needs editing ----
if [ "$ENV_NEEDS_EDIT" = true ] || [ "$TBOT_NEEDS_EDIT" = true ]; then
    echo ""
    echo "=========================================="
    echo -e "${YELLOW}  ACTION REQUIRED: Edit config files${NC}"
    echo "=========================================="
    echo ""
    [ "$ENV_NEEDS_EDIT" = true ]  && echo "  1. vi ${DEPLOY_ROOT}/.env"
    [ "$TBOT_NEEDS_EDIT" = true ] && echo "  2. vi ${DEPLOY_ROOT}/config/tbot.yaml"
    echo ""
    echo "  Then run: cd ${DEPLOY_ROOT} && docker compose up -d"
    [ "$DEPLOY_TRAEFIK" = true ] && echo "  Traefik:  cd ${DEPLOY_ROOT} && docker compose -f docker-compose.traefik.yml up -d"
    echo ""
    exit 0
fi

# ---- Deploy ----
echo ""
echo "--- Deploying ---"
cd "${DEPLOY_ROOT}"

# One-System
docker compose pull 2>/dev/null || true
docker compose up -d
log "One-System started"

# Traefik
if [ "$DEPLOY_TRAEFIK" = true ]; then
    docker compose -f docker-compose.traefik.yml up -d
    log "Traefik started"
fi

# ---- Verify ----
echo ""
echo "--- Verifying ---"
sleep 3

if docker ps --filter "name=one-system" --format "{{.Status}}" | grep -q "Up"; then
    log "One-System running"
else
    err "One-System failed. Check: docker logs one-system"
fi

if [ "$DEPLOY_TRAEFIK" = true ]; then
    if docker ps --filter "name=onesystem-traefik" --format "{{.Status}}" | grep -q "Up"; then
        log "Traefik running"
    else
        warn "Traefik not running. Check: docker logs onesystem-traefik"
    fi
fi

sleep 2
if curl -sf http://localhost:8080/health >/dev/null 2>&1; then
    log "Health check passed"
else
    warn "Health check pending (server may still be starting)"
fi

echo ""
echo "=========================================="
echo -e "${GREEN}  Deployment Complete!${NC}"
echo "=========================================="
echo ""
echo "  One-System: http://localhost:8080"
echo "  Health:      http://localhost:8080/health"
[ "$DEPLOY_TRAEFIK" = true ] && echo "  Traefik:     https://one-system.h2os.cloud"
echo "  Logs:        docker logs -f one-system"
echo "  Stop:        cd ${DEPLOY_ROOT} && docker compose down"
echo ""
