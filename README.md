# FaydaPay Backend (Go)

Go API behind the [FaydaPay app](https://github.com/archigosee/faydapay-app): Fayda digital-ID
login (eSignet OIDC), FaydaScore credit scoring, a cross-bank debt registry, CIBA-style
consent for banks, B2B verification, an audit trail and a PII retention "janitor".

> **Demo / simulator only.** `FAYDA_MODE=simulator` runs a built-in fake Fayda OIDC
> provider with fictional citizens. Payments (Telebirr) are mocked. No real money and no
> real national-ID data. The public demo (web + APK) uses an in-app mock of this API,
> because there's no free host for this stack.

## Run with Docker
```bash
docker compose up --build
```
This starts Vault (dev mode, :8200), Postgres 16 (:5433), applies `migrations/`, seeds the
signing keys into Vault (`vault-seed` service), and starts the API on **:8080** with the Fayda
simulator on **:8081**.

**Windows: "ports are not available ... access forbidden" on 8080?** Windows often reserves
8000-8099 (check with `netsh interface ipv4 show excludedportrange protocol=tcp`). Pick other host ports:
```bash
API_PORT=18080 IDP_PORT=18081 docker compose up --build -d
curl http://localhost:18080/health
```
(The browser OIDC login still redirects to `localhost:8081/authorize`; the score, consent and B2B
endpoints work fine on the remapped ports.)

**Migration "already exists" / dirty version** with an old `postgres_data` volume: migrations are
idempotent, so clear the dirty flag and re-run:
```bash
docker compose run --rm migrate -path=/migrations "-database=postgres://fayda_admin:fayda_password@postgres:5432/faydapay?sslmode=disable" force 1
docker compose up -d
```

Try it:
```bash
curl http://localhost:8080/health
curl "http://localhost:8080/v1/credit/score?sub=fayda_8822_9911"
```

Then point the app at it: `flutter run --dart-define=DEMO_MODE=false`.

## Develop
```bash
go build ./...
go test ./...
```
Copy `.env.example` to `.env` to run `go run ./cmd/api` outside Docker.

## Demo citizens (fake)
| sub | name | score |
|---|---|---|
| fayda_8822_9911 | Abebe Bikila | ~680 |
| fayda_6644_1100 | Tigist Haile | ~820 |
| fayda_4433_2211 | Selamawit Tesfaye | ~520 |
| fayda_7755_3322 | Dawit Mulugeta | ~350 |
| fayda_admin_001 | Kalkidan (admin) | — |

## Main endpoints
- `GET /v1/credit/score?sub=` returns the risk profile (score, limit, debt, borrowing power, tier)
- `GET /v1/user/consent/pending?sub=`, `POST /v1/user/consent/approve`
- `POST /v1/b2b/verify`, `POST /v1/bank/report-loan`, `GET /v1/bank/debts`
- `GET /v1/admin/risk-matrix`, `POST /v1/admin/run-janitor`, `/admin/dashboard`
