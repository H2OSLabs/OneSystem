# OneSystem CLI Configuration

This directory contains the OneSystem CLI configuration template.

## Configuration File

The CLI configuration is stored in `~/.one/config.json` (user's home directory).

### Location

- **Windows**: `C:\Users\<username>\.one\config.json`
- **Linux**: `/home/<username>/.one/config.json`
- **macOS**: `/Users/<username>/.one/config.json`

## Configuration Structure

```json
{
  "current_context": "default",
  "contexts": {
    "default": {
      "server": "http://localhost:8090",
      "oneauth_url": "http://localhost:8080",
      "access_token": "",
      "refresh_token": "",
      "user": "",
      "expires_at": 0
    }
  }
}
```

## Field Descriptions

| Field | Type | Description |
|-------|------|-------------|
| `current_context` | string | The name of the currently active context |
| `contexts` | object | Map of context configurations |

### Context Fields

| Field | Type | Description | Example |
|-------|------|-------------|---------|
| `server` | string | OneSystem API server URL | `http://localhost:8090` |
| `oneauth_url` | string | **OneAuth unified proxy** - Single entry point for all auth | `http://localhost:8080` |
| `access_token` | string | OAuth2 access token (auto-filled after login) | `ory_at_xxx...` |
| `refresh_token` | string | OAuth2 refresh token (auto-filled after login) | `ory_rt_xxx...` |
| `user` | string | Username (auto-filled after login) | `admin@example.com` |
| `expires_at` | int64 | Token expiration timestamp (auto-filled after login) | `1704463200` |

## OneAuth Unified Proxy Architecture

OneAuth provides a **unified proxy** that routes all authentication requests to the appropriate backend service (Hydra/Kratos). This means you only need **one URL** for all authentication operations.

```
OneAuth (http://localhost:8080)
├── /api/oauth2/*           → Proxied to Hydra (OAuth2)
├── /api/kratos/*           → Proxied to Kratos (Identity)
├── /api/auth/*             → OneAuth native APIs
├── /.well-known/*          → OIDC Discovery (with URL rewriting)
└── Web UI (login pages)
```

### Key Endpoints

| Endpoint | Description |
|----------|-------------|
| `GET /.well-known/openid-configuration` | OIDC Discovery (auto-rewrites Hydra URLs) |
| `GET /api/oauth2/auth` | OAuth2 Authorization |
| `POST /api/oauth2/token` | OAuth2 Token Exchange |
| `POST /api/auth/login-native` | Native username/password login |

### Benefits of Unified Proxy

1. **Simpler Configuration**: Only one URL to configure
2. **Automatic URL Rewriting**: OIDC Discovery returns correct public URLs
3. **Consistent Authentication**: All auth flows go through same entry point
4. **Easier Deployment**: No need to expose Hydra/Kratos directly

## Usage

### Initialize Configuration

Copy the template to your home directory:

```bash
# Windows
mkdir %USERPROFILE%\.one
copy .one\config.json.template %USERPROFILE%\.one\config.json

# Linux/macOS
mkdir -p ~/.one
cp .one/config.json.template ~/.one/config.json
```

### Edit Configuration

Edit `~/.one/config.json` to match your environment:

```json
{
  "current_context": "default",
  "contexts": {
    "default": {
      "server": "http://localhost:8090",
      "oneauth_url": "http://localhost:8080"
    }
  }
}
```

### Login

After configuring, run:

```bash
# OAuth2 browser flow
one login

# Native login
one login -u admin@example.com -p password
```

The CLI will automatically:
1. Read configuration from `~/.one/config.json`
2. Discover OIDC endpoints via `/.well-known/openid-configuration`
3. Perform authentication through OneAuth unified proxy
4. Save tokens back to the configuration file

## Multiple Environments

You can configure multiple environments in the same file:

```json
{
  "current_context": "production",
  "contexts": {
    "development": {
      "server": "http://localhost:8090",
      "oneauth_url": "http://localhost:8080"
    },
    "staging": {
      "server": "https://api-staging.onesystem.corp",
      "oneauth_url": "https://auth-staging.onesystem.corp"
    },
    "production": {
      "server": "https://api.onesystem.corp",
      "oneauth_url": "https://auth.onesystem.corp"
    }
  }
}
```

**Note**: Context switching (`one config use-context <name>`) is planned for future implementation.

## Configuration Priority

When the CLI determines URLs, it follows this priority:

```
1. Command-line flags (highest)
   --server, --oneauth-url

2. Configuration file
   ~/.one/config.json

3. Hardcoded defaults (lowest)
   server: http://localhost:8090
   oneauth_url: http://localhost:8080
```

## Examples

### Example 1: Override with Flags

```bash
# Use custom URLs without modifying config file
one login \
  --oneauth-url http://custom:8080 \
  --server http://custom:8090
```

### Example 2: Production Deployment

```json
{
  "production": {
    "server": "https://api.onesystem.corp",
    "oneauth_url": "https://auth.onesystem.corp"
  }
}
```

## Security

- The configuration file is automatically created with `0600` permissions (owner read/write only)
- **Never commit** `~/.one/config.json` to version control (contains tokens)
- This template file (`.one/config.json.template`) is safe to commit

## Troubleshooting

### Issue: Login fails with connection error

**Solution**:
1. Verify OneAuth is running: `curl http://localhost:8080/.well-known/openid-configuration`
2. Check `oneauth_url` in config points to correct address
3. Ensure no firewall blocking

### Issue: Config not found

**Solution**:
1. Initialize config: `mkdir -p ~/.one && cp .one/config.json.template ~/.one/config.json`
2. Or let CLI create it: `one login` will auto-create with defaults

### Issue: Token expired

**Solution**:
1. Run `one login` again to get fresh tokens
2. (Future) Automatic refresh will be implemented

## See Also

- [CLI Login Usage Guide](../docs/MVP/CLI_Login_Usage.md)
- [CLI Reference](../docs/MVP/OneSystem_CLI_Reference.md)
- [OneAuth Proxy Implementation](../../one-auth/internal/server/proxy.go)
