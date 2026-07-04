# ================================================================
# OneSystem Makefile
# ================================================================
#
# 常用命令:
#   make              构建全部 (server + web + cli)
#   make server       仅构建 API Server (无前端)
#   make cli          仅构建 CLI 工具
#   make web          构建 Admin + Console 前端
#   make dev          启动 API Server 本地开发
#   make test         运行全部测试
#   make release      构建发布版本 (stripped)
#   make docker       构建 Docker 镜像
#   make help         查看所有命令
#
# ================================================================

.PHONY: help all build server server-full cli cli-plugins web admin-build admin-dev console-build console-dev \
        run dev test test-coverage clean tidy fmt lint install-tools \
        docker docker-push docker-up docker-down docker-logs docker-rebuild \
        release release-server release-cli release-plugins migrate

# ── 变量 ──────────────────────────────────────────────────────
LDFLAGS        ?= -s -w
GCFLAGS        ?=
IMAGE_REGISTRY ?= registry.h2os.cloud
IMAGE_TAG      ?= latest

# ── 默认目标 ──────────────────────────────────────────────────

all: server-full cli ## 构建全部: API Server (含前端) + CLI

build: all ## 同 all

# ── 核心构建 ──────────────────────────────────────────────────

server: ## 构建 API Server (不含前端)
	@echo "Building API Server..."
	@go build -ldflags="$(LDFLAGS)" -gcflags="$(GCFLAGS)" -o bin/one-system ./cmd/api-server
	@echo "[OK] bin/one-system"

server-full: web ## 构建 API Server (含 Admin + Console 前端)
	@echo "Building API Server (with web UI)..."
	@go build -ldflags="$(LDFLAGS)" -gcflags="$(GCFLAGS)" -tags admin_embed -o bin/one-system ./cmd/api-server
	@echo "[OK] bin/one-system (with web UI)"

cli: ## 构建 CLI 工具 (one)
	@echo "Building CLI..."
	@go build -ldflags="$(LDFLAGS)" -gcflags="$(GCFLAGS)" -o bin/one ./cmd/one
	@echo "[OK] bin/one"

cli-plugins: ## 构建 CLI 插件 (one-secret)
	@echo "Building CLI plugins..."
	@go build -ldflags="$(LDFLAGS)" -gcflags="$(GCFLAGS)" -o bin/one-secret ./cmd/one-secret
	@echo "[OK] bin/one-secret"

agent: ## 构建 Agent 二进制 (Linux amd64 + arm64)
	@echo "Building Agent (linux/amd64)..."
	@CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o bin/onesystem-agent-linux-amd64 ./cmd/agent
	@echo "Building Agent (linux/arm64)..."
	@CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o bin/onesystem-agent-linux-arm64 ./cmd/agent
	@echo "[OK] bin/onesystem-agent-linux-{amd64,arm64}"

# ── 前端构建 ──────────────────────────────────────────────────

web: admin-build console-build ## 构建全部前端 (Admin + Console)

admin-build: ## 构建 Admin Dashboard → cmd/api-server/admin_dist/
	@echo "Building Admin Dashboard..."
	@cd web/admin && npm ci --silent && npx vite build
	@rm -rf cmd/api-server/admin_dist
	@cp -r web/admin/dist cmd/api-server/admin_dist
	@echo "[OK] Admin Dashboard built"

console-build: ## 构建 User Console → cmd/api-server/console_dist/
	@echo "Building User Console..."
	@cd web/console && npm ci --silent && npx vite build
	@rm -rf cmd/api-server/console_dist
	@cp -r web/console/dist cmd/api-server/console_dist
	@echo "[OK] User Console built"

admin-dev: ## Admin 前端开发模式 (HMR, 代理到 Go 后端)
	cd web/admin && npm run dev

console-dev: ## Console 前端开发模式 (HMR, 代理到 Go 后端)
	cd web/console && npm run dev

# ── 开发 & 测试 ───────────────────────────────────────────────

run: ## 启动 API Server (go run)
	go run ./cmd/api-server/main.go

dev: run ## 同 run (开发别名)

test: ## 运行全部测试
	go test -v ./...

test-coverage: ## 运行测试并生成覆盖率报告
	go test -v -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "[OK] Coverage report: coverage.html"

tidy: ## 整理 Go 依赖
	go mod tidy

fmt: ## 格式化代码
	go fmt ./...

lint: ## 运行 linter
	golangci-lint run

install-tools: ## 安装开发工具 (golangci-lint)
	go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# ── Docker ────────────────────────────────────────────────────

docker: ## 构建 Docker 镜像
	docker build -t $(IMAGE_REGISTRY)/one-system:$(IMAGE_TAG) .
	@echo "[OK] $(IMAGE_REGISTRY)/one-system:$(IMAGE_TAG)"

docker-push: docker ## 构建并推送 Docker 镜像
	docker push $(IMAGE_REGISTRY)/one-system:$(IMAGE_TAG)
	@echo "[OK] Pushed $(IMAGE_REGISTRY)/one-system:$(IMAGE_TAG)"

docker-up: ## 启动 Docker Compose 服务
	docker compose up -d

docker-down: ## 停止 Docker Compose 服务
	docker compose down

docker-logs: ## 查看 Docker Compose 日志
	docker compose logs -f

docker-rebuild: ## 重建并重启 Docker Compose 服务
	docker compose down
	docker compose up -d --build

# ── 发布构建 ──────────────────────────────────────────────────

release: release-server release-cli release-plugins ## 构建发布版本 (stripped, 含前端)

release-server: web ## 发布版 API Server (含前端, stripped)
	@echo "Building release server..."
	@CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -tags admin_embed -o bin/one-system ./cmd/api-server
	@echo "[OK] Release: bin/one-system"

release-cli: ## 发布版 CLI (stripped)
	@echo "Building release CLI..."
	@CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o bin/one ./cmd/one
	@echo "[OK] Release: bin/one"

release-plugins: ## 发布版 CLI 插件 (stripped)
	@echo "Building release plugins..."
	@CGO_ENABLED=0 go build -ldflags="-s -w" -trimpath -o bin/one-secret ./cmd/one-secret
	@echo "[OK] Release: bin/one-secret"

# ── 数据库 ────────────────────────────────────────────────────

migrate: ## 运行数据库迁移
	go run ./cmd/api-server/main.go migrate

# ── 清理 ──────────────────────────────────────────────────────

clean: ## 清理构建产物
	rm -rf bin/
	rm -rf cmd/api-server/admin_dist cmd/api-server/console_dist
	rm -f coverage.out coverage.html
	@echo "[OK] Cleaned"

# ── 帮助 ──────────────────────────────────────────────────────

help: ## 显示帮助信息
	@echo ""
	@echo "OneSystem Makefile"
	@echo "=================="
	@echo ""
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'
	@echo ""
