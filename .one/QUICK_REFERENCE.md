# OneSystem CLI Configuration - Quick Reference

## 📍 Config File Location

```
~/.one/config.json
```

- **Windows**: `C:\Users\<username>\.one\config.json`
- **Linux**: `/home/<username>/.one/config.json`
- **macOS**: `/Users/<username>/.one/config.json`

---

## 🔧 Minimal Configuration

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

**That's it!** Just two URLs needed.

---

## 🎯 Key Configuration Fields

| Field | Default Port | Purpose |
|-------|--------------|---------|
| `server` | 8090 | OneSystem API server |
| `oneauth_url` | **8080** | OneAuth unified proxy (handles everything) |

---

## 🚀 Quick Start

### 1. Initialize Config

```bash
mkdir -p ~/.one
cp .one/config.json.template ~/.one/config.json
```

### 2. Edit URLs (if needed)

```bash
vim ~/.one/config.json
# or
code ~/.one/config.json
```

### 3. Login

```bash
# OAuth2 browser flow
one login

# Native login
one login -u admin@example.com -p password
```

---

## 🔍 OneAuth Unified Proxy

**No more multiple URLs!** OneAuth now has a unified proxy:

```
┌─────────────────────────────────────────────┐
│   OneAuth Unified Proxy (port 8080)         │
├─────────────────────────────────────────────┤
│  /api/oauth2/*    → Hydra (OAuth2)          │
│  /api/kratos/*    → Kratos (Identity)       │
│  /api/auth/*      → OneAuth APIs            │
│  /.well-known/*   → OIDC Discovery          │
│                     (auto URL rewriting)    │
└─────────────────────────────────────────────┘
```

### All Login Flows Use Same URL

**OAuth2 Login** (`one login`):
```
CLI → OneAuth:8080/.well-known → Discover endpoints
CLI → Browser → OneAuth:8080/api/oauth2/auth
OneAuth → Callback → CLI:8888
CLI → OneAuth:8080/api/oauth2/token → Get tokens
```

**Native Login** (`one login -u -p`):
```
CLI → OneAuth:8080/api/auth/login-native → Get tokens
```

---

## 🌐 Production Configuration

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

---

## 🐛 Troubleshooting

### Login Fails

```bash
# 1. Verify config
cat ~/.one/config.json | jq .

# 2. Check OneAuth is running
curl http://localhost:8080/.well-known/openid-configuration

# 3. Test native login
curl -X POST http://localhost:8080/api/auth/login-native \
  -H "Content-Type: application/json" \
  -d '{"username":"test","password":"test"}'
```

### Override with Flags

```bash
# Priority: Flags > Config File > Defaults
one login \
  --oneauth-url http://custom:8080 \
  --server http://custom:8090
```

---

## 📚 See Also

- [README.md](README.md) - Detailed configuration guide
- [CLI Reference](../docs/MVP/OneSystem_CLI_Reference.md) - All CLI commands
