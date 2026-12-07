# FaydaPay Backend — CLAUDE.md

## 1. What it is
- Go API for FaydaPay: Fayda (Ethiopia national ID) OIDC login via eSignet, FaydaScore credit scoring,
  cross-bank debt registry, CIBA-style consent, B2B verification, audit log, data-retention janitor.
- Demo MVP goal: runnable locally via Docker in simulator mode (fake citizens only). No free host;
  the public demo is the Flutter web/APK in `faydapay-app`, which uses an in-app mock API.
- SAFETY: never real money or real national-ID data. FAYDA_MODE=simulator + fake citizens only.

## 2. Stack
- Go 1.25 (`go.mod`), net/http ServeMux (no framework), lib/pq, golang-jwt v5, Vault api, godotenv
- Postgres 16 (docker, host port 5433), HashiCorp Vault dev mode (8200), golang-migrate

## 3. Commands (Windows, Git Bash)
- Build: `go build ./...`
- Test: `go test ./...` (tests in credit, idp, risk)
- Full stack: `docker compose up --build -d` (vault, postgres, migrate, vault-seed, faydapay-api). On this machine: `API_PORT=18080 IDP_PORT=18081 docker compose up --build -d` (Windows reserves 8000-8099). Verified 2026-11-05: /health UP, score, consent, b2b, metrics, OIDC discovery.
- Seed Vault keys: `scripts/seed-vault.ps1` (or `.sh`)
- Deploy: none (no free Go host). Document Docker run in README.

## 4. Key paths
- `cmd/api/main.go` — wiring + ALL HTTP routes (620 lines)
- `cmd/seed-vault/` — writes signing keys into Vault
- `internal/idp/` — Fayda OIDC simulator (`simulator.go`) + fake citizens (`citizens.go`)
- `internal/auth/` — eSignet client, OIDC service, consent (CIBA) service
- `internal/credit/` — score engine + `telecom_mock.go` (mock Telebirr data)
- `internal/risk/` — aggregator (RiskProfile), fraud checks
- `internal/storage/` — postgres + vault
- `internal/compliance/janitor.go` — redacts stale PII
- `migrations/` — 000001..000008 *.up.sql
- `web/templates/` — admin dashboard HTML

## 5. Architecture / API contract (consumed by faydapay-app)
- Simulator IdP (FAYDA_MODE=simulator, port 8081): `/authorize`, `/token`, `/userinfo`, `/.well-known/openid-configuration`
- API (port 8080):
  - `GET /health`, `GET /metrics`
  - `GET /v1/auth/login`, `GET /v1/auth/callback`
  - `GET /v1/credit/score?sub=<fayda_sub>` → RiskProfile JSON:
    `{fayda_sub, fayda_score (300–850), credit_limit_etb, global_debt_total, net_borrowing_power, risk_tier}`
    risk_tier ∈ PRIME / STANDARD / HIGH_RISK / OVER_LEVERAGED
  - `GET /v1/user/consent/pending?sub=` → list of consent requests (`id`, requester...)
  - `POST /v1/user/consent/approve` body `{consent_id}` → `{status:"APPROVED"}`
  - `POST /v1/b2b/verify` → `{verified, full_name, fayda_score, recommendation, timestamp}`
  - `POST /v1/bank/report-loan`, `GET /v1/bank/debts`
  - `POST /v1/admin/run-janitor`, `GET /v1/admin/risk-matrix` (both need the admin session), `/admin/login`, `/admin/dashboard`
- Credit limit = score × 100 ETB. Loan disbursal mocked via "TELEBIRR" audit event.
- Demo citizens (`internal/idp/citizens.go`): fayda_8822_9911 Abebe Bikila (backend score 643),
  fayda_4433_2211 Selamawit Tesfaye, fayda_7755_3322 Dawit Mulugeta (702 PRIME),
  fayda_6644_1100 Tigist Haile (531), fayda_admin_001 Kalkidan (FIN_ADMIN). Scores are deterministic
  (seeded rand in telecom_mock.go); the app's mock API uses its own values.

## 6. Conventions
- Env via `os.Getenv` (FAYDA_MODE, FAYDA_CLIENT_ID, FAYDA_*_URL, DB_HOST/PORT, POSTGRES_*)
- Errors: `http.Error` + `log.Printf`; JSON via `json.NewEncoder`
- Mocks: `internal/idp` (identity), `internal/credit/telecom_mock.go` (telecom/payments)
- Never commit `.env`, `secrets/`, `*.pem` (gitignored)

## 7. MVP checklist
- [x] Builds, tests pass
- [x] Simulator IdP with fake citizens
- [x] Credit score / risk profile / consent endpoints
- [x] README: what it is + how to run with Docker in simulator mode
- [x] `.env.example` with placeholders
- [ ] Docker compose run verified end to end

## 8. Gotchas
- The old root notes (`allinone.txt`, `proposal.txt`) are gone; the investor brief was scrubbed from git history on 2026-12-07 before the repo went public.
- Admin console: the cookie holds our own HS256 session (`cmd/api/admin_session.go`, key from `ADMIN_SESSION_SECRET` or random per start), never the IdP's ID token. `/v1/admin/*` needs that session.
- docker-compose uses dev Vault root token + dev Postgres password (local demo only).
- Dockerfile + vault-seed use golang:1.25-alpine (go.mod needs 1.25.6; 1.22 broke `go mod download`).
- Migrations are idempotent (IF NOT EXISTS indexes, CREATE OR REPLACE RULE); a dirty old volume needs `migrate ... force 1` (README).
- Compose service is `faydapay-api` (not `api`).
- App's model historically read `credit_limit`; backend sends `credit_limit_etb` (app fixed to accept both).

## 9. Last updated
- 2026-11-05: docker compose verified end to end; Go 1.25 image, idempotent migrations, overridable host ports.
