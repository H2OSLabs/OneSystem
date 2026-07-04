#!/bin/bash
# OneSystem OAuth2 Client Registration Script
# Run on OneAuth server

set -e

HYDRA_ADMIN=${HYDRA_ADMIN:-http://127.0.0.1:4445}
SERVER_SECRET=${1:-$(openssl rand -hex 32)}

echo "=== Registering OneSystem OAuth2 Clients ==="
echo ""

# 1. onesystem-cli (Browser OAuth2 + PKCE)
echo "--- [1/3] onesystem-cli (Browser OAuth2) ---"
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id onesystem-cli \
  --name "OneSystem CLI (Browser OAuth2)" \
  --grant-type authorization_code,refresh_token \
  --response-type code \
  --scope openid,profile,offline \
  --redirect-uri http://localhost:8888/callback \
  --token-endpoint-auth-method none \
  2>/dev/null && echo "[OK] created" || echo "[SKIP] already exists"

# 2. cli-tool (Native Login)
echo "--- [2/3] cli-tool (Native Login) ---"
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id cli-tool \
  --name "OneSystem CLI (Native Login)" \
  --grant-type password,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method none \
  2>/dev/null && echo "[OK] created" || echo "[SKIP] already exists"

# 3. onesystem-server (API Server Backend)
echo "--- [3/3] onesystem-server (API Server) ---"
hydra create oauth2-client \
  --endpoint $HYDRA_ADMIN \
  --id onesystem-server \
  --name "OneSystem API Server" \
  --secret "$SERVER_SECRET" \
  --grant-type client_credentials,refresh_token \
  --response-type token \
  --scope openid,profile,offline \
  --token-endpoint-auth-method client_secret_post \
  2>/dev/null && echo "[OK] created" || echo "[SKIP] already exists"

echo ""
echo "=== Registration Complete ==="
echo ""
echo "Verify:"
echo "  curl $HYDRA_ADMIN/admin/clients | jq '.[].client_id'"
echo ""
echo "Update .env:"
echo "  ONEAUTH_CLIENT_ID=onesystem-server"
echo "  ONEAUTH_CLIENT_SECRET=$SERVER_SECRET"
echo ""
