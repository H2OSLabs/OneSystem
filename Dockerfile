# ---- Admin frontend build ----
FROM registry.synnovator.com/node:24 AS admin-builder

WORKDIR /app/web/admin
COPY web/admin/package.json web/admin/package-lock.json ./
RUN npm ci --prefer-offline
COPY web/admin/ .
RUN npm run build

# ---- Console frontend build ----
FROM registry.synnovator.com/node:24 AS console-builder

WORKDIR /app/web/console
COPY web/console/package.json web/console/package-lock.json ./
RUN npm ci --prefer-offline
COPY web/console/ .
RUN npm run build

# ---- Go backend build ----
FROM registry.synnovator.com/golang:1.25.7 AS builder

ENV GOPROXY=https://goproxy.cn,direct

WORKDIR /app

# Go modules (cached unless go.mod/go.sum change)
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

# Copy source code
COPY . .

# Copy frontend dist into embed directories
COPY --from=admin-builder /app/web/admin/dist ./cmd/api-server/admin_dist
COPY --from=console-builder /app/web/console/dist ./cmd/api-server/console_dist

# Build with admin_embed tag + Go build cache
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -tags admin_embed -installsuffix cgo -o one-system ./cmd/api-server

# ---- Runtime ----
FROM registry.synnovator.com/ubuntu:24.04

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    && rm -rf /var/lib/apt/lists/*

# Install only tctl for Certificate Bridge (not the full Teleport suite)
ARG TELEPORT_VERSION=16.4.10
RUN curl -fsSL "https://cdn.teleport.dev/teleport-v${TELEPORT_VERSION}-linux-amd64-bin.tar.gz" -o /tmp/teleport.tar.gz \
    && tar -xzf /tmp/teleport.tar.gz -C /tmp --strip-components=1 teleport/tctl \
    && mv /tmp/tctl /usr/local/bin/tctl \
    && chmod +x /usr/local/bin/tctl \
    && rm -f /tmp/teleport.tar.gz

WORKDIR /root/

# Copy the binary (admin + console SPA embedded inside)
COPY --from=builder /app/one-system .

EXPOSE 8080

CMD ["./one-system"]
