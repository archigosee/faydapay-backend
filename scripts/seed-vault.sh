#!/usr/bin/env bash
# Seed Vault with RSA key for FaydaPay backend (dev/simulator).
# Run after: docker compose up -d
set -e
VAULT_ADDR="${VAULT_ADDR:-http://127.0.0.1:8200}"
VAULT_TOKEN="${VAULT_TOKEN:-fayda-root-token}"
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KEY_PATH="$SCRIPT_DIR/../faydapay-dev-key.pem"

if [ ! -f "$KEY_PATH" ]; then
  echo "Generating RSA key at $KEY_PATH ..."
  openssl genrsa 2048 > "$KEY_PATH"
fi

KEY_CONTENT=$(cat "$KEY_PATH")

# Enable KV v2 at "kv" (avoids conflict with default secret/)
vault secrets enable -path=kv kv-v2 2>/dev/null || true

# Write secret (backend reads from VAULT_FAYDA_KEYS_PATH=kv/data/faydapay/keys)
echo "$KEY_CONTENT" | vault kv put kv/faydapay/keys private_key=-

echo "Vault seeded. You can delete $KEY_PATH after backend starts."
