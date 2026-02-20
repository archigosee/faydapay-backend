# Seed Vault with RSA key for FaydaPay backend (dev/simulator).
# Run after: docker compose up -d
# Requires: vault in PATH, or run from Docker

$ErrorActionPreference = "Stop"
$VAULT_ADDR = "http://127.0.0.1:8200"
$VAULT_TOKEN = "fayda-root-token"

# Generate RSA 2048 key (PKCS#1) for client assertion signing
$keyPath = Join-Path (Join-Path $PSScriptRoot "..") "faydapay-dev-key.pem"
if (-not (Test-Path $keyPath)) {
    Write-Host "Generating RSA key at $keyPath ..."
    openssl genrsa 2048 | Out-File -FilePath $keyPath -Encoding ASCII
}

$keyContent = Get-Content $keyPath -Raw

# Enable KV v2 at "kv" (avoids conflict with default secret/)
Write-Host "Enabling KV v2 at kv/ ..."
try {
  Invoke-RestMethod -Uri "$VAULT_ADDR/v1/sys/mounts/kv" -Method Post `
    -Headers @{ "X-Vault-Token" = $VAULT_TOKEN } `
    -ContentType "application/json" `
    -Body '{"type":"kv","options":{"version":"2"}}'
} catch { Write-Host "Mount kv/ may already exist." }

Write-Host "Writing secret to kv/data/faydapay/keys ..."
$body = @{ data = @{ private_key = $keyContent } } | ConvertTo-Json -Depth 5
Invoke-RestMethod -Uri "$VAULT_ADDR/v1/kv/data/faydapay/keys" -Method Post `
    -Headers @{ "X-Vault-Token" = $VAULT_TOKEN } `
    -ContentType "application/json" `
    -Body $body

Write-Host "Vault seeded. You can delete $keyPath after backend starts."
