# OneSystem Phase 1 Implementation Check (Aligned with OneSystem_Phase1_Effort_Estimation.md)

Updated: 2026-01-06
Scope: Repository scan against docs/MVP/OneSystem_Phase1_Effort_Estimation.md

## 1. Core Foundation (Core Foundation)

### 1.1 API Server & DocumentDB
Status: Partial

Implemented:
- Go API server and REST routes: cmd/api-server/main.go, pkg/handlers/resource.go
- PostgreSQL JSONB model and CRUD repository: pkg/models/resource.go, pkg/db/database.go, pkg/db/repository.go
- OneQL basic parser + label/metadata filters: pkg/oneql/parser.go, pkg/handlers/resource.go

Missing / Gaps:
- JSON Schema validation for resources (no validator wired in CRUD handlers)
- OneQL spec filters/operators/fields not wired to repository search (SearchResources uses repo.List; spec filters unused)

### 1.2 User & Auth
Status: Partial

Implemented:
- OneAuth client + /auth/login-native, /auth/refresh, /auth/me: pkg/auth/client.go, pkg/handlers/auth.go, cmd/api-server/main.go
- Token verification middleware with cache: pkg/middleware/auth.go

Missing / Gaps:
- RBAC owner checks not enforced in CRUD handlers (TODOs in pkg/handlers/resource.go)
- CRUD endpoints currently use OptionalAuth (cmd/api-server/main.go); owner gating not enforced

### 1.3 Secret Manager
Status: Partial

Implemented:
- SOPS-based manager scaffold and secret utility endpoints: pkg/secret/manager.go, pkg/handlers/secret.go, cmd/api-server/main.go
- stringData -> data processing helper available: pkg/secret/manager.go

Missing / Gaps:
- Full SOPS encryption workflow is stubbed (Encrypt uses SOPS[PENDING,...])
- Secret resource encryption is not integrated into CRUD flow
- Secret read permission control for resource GET is not implemented

## 2. CLI (One CLI)

### 2.1 Framework
Status: Done (core)

Implemented:
- Cobra root + config management: cmd/one/main.go, cmd/one/commands/*.go, pkg/cli/config.go

Note:
- Config file path is ~/.one/config.json (spec mentions ~/.one/config)

### 2.2 Resource Cmds
Status: Done (core)

Implemented:
- one get/apply/delete with JSON/YAML input/output: cmd/one/commands/get.go, apply.go, delete.go

### 2.3 SSH Client
Status: Not started

Gaps:
- No direct SSH or sidecar SSH implementation in CLI or server

## 3. Event Bus + Docker Delivery (US-2.1)

### 3.1 Event Bus
Status: Not started

Gaps:
- No event bus package or in-memory channel implementation found

### 3.2 DockerHost Driver
Status: Not started

Gaps:
- No Docker API integration, provisioning, sidecar injection, key injection, or reconcile loop

## Overall Notes
- Foundation (API server, DB, OneQL parser) is present, but OneQL spec filters and auth/secret wiring need completion for MVP scope.
- CLI core commands exist; SSH flow and Docker delivery remain unimplemented.
