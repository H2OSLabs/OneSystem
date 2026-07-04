# Phase 1 Remaining Work Plan: CLI & DockerHost

**Goal**: Complete the pending MVP features defined in `OneSystem_Phase1_Effort_Estimation.md`, focusing on the CLI Toolchain and DockerHost Driver.

## 1. CLI Toolchain Enhancements

### 1.1 Config Management Commands
*   **Requirement**: "Framework: Cobra 框架搭建，配置文件 (`~/.one/config`) 管理".
*   **Current State**: `pkg/cli/config.go` exists, but no CLI commands expose it.
*   **New Commands**:
    *   `one config view`: Display current configuration (masked tokens).
    *   `one config get-contexts`: List available contexts.
    *   `one config use-context <name>`: Switch active context.
    *   `one config set-context <name> --server=... --token=...`: Create/Update context.

### 1.2 SSH Client
*   **Requirement**: "Direct SSH" and "Sidecar SSH".
*   **New Command**: `one ssh <kind>/<name> [flags]`
*   **Logic**:
    1.  **Get Resource**: Fetch resource from API.
    2.  **Resolve Endpoint**:
        *   If `kind=DockerHost` or `spec.type=Docker`: Look for `status.address` or `spec.address`.
        *   If "Sidecar": Resolve mapped port (US-4.2).
    3.  **Get Credentials**:
        *   Check `spec.sshSecretRef`.
        *   Fetch Secret.
        *   Decrypt private key using local Age key (or ask user for password if password-protected).
    4.  **Connect**: Establish interactive SSH session using `golang.org/x/crypto/ssh` or exec `ssh` binary.

## 2. Event Bus Integration

### 2.1 Integrate with Resource Handler
*   **Current State**: `pkg/eventbus` exists but is unused. `pkg/handlers/resource.go` performs DB operations directly.
*   **Change**:
    *   Inject `eventbus.Bus` into `ResourceHandler`.
    *   Publish events on mutation: `resource.created`, `resource.updated`, `resource.deleted`.
    *   Payload: Resource Object (or minimal ID+Metadata).

## 3. DockerHost Driver Implementation

### 3.1 Driver Interface
*   **Location**: `pkg/drivers/interfaces.go` (Create if missing/empty).
*   **Interface**:
    ```go
    type Driver interface {
        Name() string
        Reconcile(ctx context.Context, resource *models.Resource) error
    }
    ```

### 3.2 Docker Driver Logic
*   **Location**: `pkg/drivers/docker/driver.go`.
*   **Functionality**:
    *   **Listen**: Subscribe to `resource.created/updated` for `kind=Container` or `kind=DockerHost` (depending on finalized resource model).
    *   **Provision**:
        *   Use Docker SDK.
        *   `docker run ...` based on Spec.
    *   **Sidecar Injection** (The "Hard Part"):
        *   When creating a user-container, create a `sshd` sidecar.
        *   `--network container:<target_id>`.
        *   Mount `authorized_keys` (from `User` resource or `Secret`).

### 3.3 Controller / Manager
*   **Location**: `pkg/controller/manager.go`.
*   **Role**: Initialize Drivers and bind them to Event Bus topics.

## 4. Implementation Steps

### Step 1: CLI Config Commands
- [ ] Implement `cmd/one/commands/config.go`.
- [ ] Add subcommands: `view`, `get-contexts`, `use-context`.

### Step 2: Event Bus Integration
- [ ] Update `NewResourceHandler` to accept `Bus`.
- [ ] Publish events in `CreateResource`, `UpdateResource`, `DeleteResource`.

### Step 3: Docker Driver Skeleton
- [ ] Define `Driver` interface.
- [ ] Create `DockerDriver` struct with Docker Client.
- [ ] implement `Reconcile` stub.

### Step 4: Provisioning Logic
- [ ] Implement `Reconcile`: Create Docker container from Resource Spec.
- [ ] Handle "Idempotency" (Check if exists before creating).

### Step 5: SSH Sidecar Logic
- [ ] Enhance `Reconcile` to launch `sshd` sidecar attached to main container.
- [ ] Handle Key Injection (pass public key env var or mount volume).

### Step 6: CLI SSH Command
- [ ] Implement `cmd/one/commands/ssh.go`.
- [ ] Implement connection logic.

## 5. Verification Plan
- **Unit Tests**: Driver logic (mock Docker client), CLI commands.
- **Integration Test**:
    1.  Start Server.
    2.  `one apply -f docker-resource.yaml`.
    3.  Verify container running (via `docker ps`).
    4.  `one ssh container/my-app`.
    5.  Verify successful login.
