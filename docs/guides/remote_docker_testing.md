# Remote Docker Testing Guide

This guide explains how to configure your local Windows environment to run OneSystem Docker Driver tests against a remote Ubuntu server using SSH.

## Prerequisites

1.  **Remote Ubuntu Server**:
    *   IP Address: e.g., `192.168.1.100` (Replace with your actual IP).
    *   User: `root` or a user with `docker` group privileges.
    *   Docker installed (`curl -fsSL get.docker.com | sh`).
2.  **Local Windows Machine**:
    *   OpenSSH Client installed (standard on Windows 10/11).
    *   SSH Key configured for passwordless login to the remote server (Recommended).

## Configuration Steps

### 1. Verify SSH Connection
Ensure you can SSH into the remote server without a password (using keys) or have the password ready.
```powershell
ssh user@remote-ip docker info
```
If this commands outputs Docker system info, you are ready.

### 2. Set DOCKER_HOST Environment Variable
The OneSystem Docker Driver uses the standard Docker client, which respects the `DOCKER_HOST` variable. We will use the SSH protocol directly.

**PowerShell:**
```powershell
$env:DOCKER_HOST = "ssh://user@remote-ip"
```

**CMD:**
```cmd
set DOCKER_HOST=ssh://user@remote-ip
```

### 3. Verify Local Client Connection
Run the test command (without running tests yet) to check connection:
```powershell
go run cmd/one/main.go config view
# (Note: simpler verification below)
```
Better yet, if you have `docker` CLI locally (even without a daemon), it should now talk to remote:
```powershell
docker info
```

### 4. Run Integration Tests
Now you can run the Go integration tests. They will connect to the remote Docker daemon, create containers there, and verify SSH connectivity.

```powershell
go test -v ./pkg/drivers/docker/... -run TestDockerDriver_EndToEnd
```

## Troubleshooting

### "Host key verification failed"
If you see this error, it means your local SSH client doesn't trust the remote host yet.
Run this once manually to accept the fingerprint:
```powershell
ssh user@remote-ip date
```

### "docker: command not found" (On Remote)
Ensure `docker` is in the PATH of the user you are logging in as per SSH (non-interactive shell).

### Firewalls
Ensure port 22 (SSH) is open. No other ports (like 2375/2376) need to be opened because we are tunneling over SSH.
