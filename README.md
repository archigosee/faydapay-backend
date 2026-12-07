# FaydaPay API

[![ci](https://github.com/archigosee/faydapay-backend/actions/workflows/ci.yml/badge.svg)](https://github.com/archigosee/faydapay-backend/actions/workflows/ci.yml)

The Go service behind [FaydaPay](https://github.com/archigosee/faydapay-app). The question I was
working on: now that Ethiopia has Fayda, a national digital ID, can someone who has never had a bank
loan carry a credit profile from one lender to the next?

The API signs people in with Fayda (eSignet OpenID Connect), builds a FaydaScore from alternative
data, keeps a registry of the loans banks report, and only lets a bank read a person's profile after
that person approves the request on their phone.

> Portfolio project, not a licensed product. With `FAYDA_MODE=simulator` it runs its own fake
> Fayda identity provider with made-up citizens, and the Telebirr payout is mocked. No real ID data
> or money goes anywhere. The app's public demo ([faydapay-demo.vercel.app](https://faydapay-demo.vercel.app))
> uses an in-app mock of this API, since this stack (Postgres + Vault) has no free host.

## What it does

- **Fayda sign-in.** Authorization-code flow against eSignet with a `state` cookie, and a
  `private_key_jwt` client assertion (RFC 7523) signed with a key that lives in HashiCorp Vault,
  not in an env var.
- **A local identity provider.** `internal/idp` serves `/authorize`, `/token`, `/userinfo` and the
  discovery document, so the whole login works on a laptop. Five fake citizens, one of them an admin.
- **FaydaScore.** `internal/credit` fetches telecom and utility signals in parallel with `errgroup`
  (the first error cancels the other call) and weights them 70/30 into a 300–850 score.
  Credit limit is score × 100 ETB.
- **Cross-bank debt registry.** Banks report loans; `internal/risk` subtracts what a person owes
  across all banks from their limit and puts them in a tier: `PRIME`, `STANDARD`, `HIGH_RISK` or
  `OVER_LEVERAGED`.
- **Consent before access.** A bank that calls `/v1/b2b/verify` without consent gets
  `CONSENT_REQUIRED` and nothing else; a request shows up in the person's app (CIBA-style).
- **Audit trail.** Sign-ups, record lookups, consent, loan decisions and janitor runs are written
  to `audit_log` before the response goes out, not fire-and-forget.
- **Retention janitor.** A daily job blanks the names of users inactive for 5 years and deletes
  them after 10, and logs both counts. Data minimisation under Ethiopia's data protection law
  pulls one way and banking record-keeping the other; this is the compromise.

## How a bank check works

```mermaid
sequenceDiagram
    participant Bank
    participant API as FaydaPay API
    participant App as FaydaPay app
    participant DB as Postgres
    Bank->>API: POST /v1/b2b/verify {bank_id, fayda_sub}
    API->>DB: approved, unexpired consent for this bank?
    alt no consent yet
        API->>DB: insert pending consent request
        API-->>Bank: verified=false, CONSENT_REQUIRED
        App->>API: GET /v1/user/consent/pending (polls every 5 s)
        App->>API: POST /v1/user/consent/approve
    else consent approved
        API->>DB: score inputs + debts reported by every bank
        API-->>Bank: name, FaydaScore, recommendation
    end
```

## Run it

You need Docker.

```bash
docker compose up --build
```

That starts Vault in dev mode (:8200), Postgres 16 (:5433 on the host), runs the migrations,
writes a signing key into Vault, and starts the API on :8080 with the simulator on :8081.

```bash
curl http://localhost:8080/health
curl "http://localhost:8080/v1/credit/score?sub=fayda_8822_9911"
```

To run the Flutter app against it: `flutter run --dart-define=DEMO_MODE=false` in
[faydapay-app](https://github.com/archigosee/faydapay-app).

<details>
<summary>Windows: port 8080 "access forbidden"</summary>

Windows often reserves 8000–8099 (`netsh interface ipv4 show excludedportrange protocol=tcp`).
Move the host ports:

```bash
API_PORT=18080 IDP_PORT=18081 docker compose up --build -d
curl http://localhost:18080/health
```

The browser login still redirects to `localhost:8081/authorize`; score, consent and B2B calls work
on the new ports.
</details>

<details>
<summary>Migration says "already exists" or "dirty"</summary>

An old `postgres_data` volume can leave golang-migrate marked dirty. The migrations are idempotent,
so clear the flag and start again:

```bash
docker compose run --rm migrate -path=/migrations "-database=postgres://fayda_admin:fayda_password@postgres:5432/faydapay?sslmode=disable" force 1
docker compose up -d
```
</details>

## Develop

```bash
go build ./...
go test -race ./...
```

Copy `.env.example` to `.env` to run `go run ./cmd/api` outside Docker (Postgres and Vault still
need to be up). Tests cover the score engine, the risk tiers, the OIDC simulator and the admin
session check.

```
cmd/api              wiring and every HTTP route (plain net/http, no framework)
cmd/seed-vault       writes the signing key into Vault
internal/idp         Fayda OIDC simulator and the fake citizens
internal/auth        eSignet client, OIDC token exchange, consent (CIBA)
internal/credit      score engine; telecom data is mocked
internal/risk        risk aggregator, per-bank velocity checks
internal/compliance  retention janitor
internal/audit       audit logger
internal/storage     Postgres and Vault clients
migrations           golang-migrate SQL: users, debts, audit log, consent, scores, loans, banks
web/templates        landing page, simulator login, admin console
```

## Endpoints

| Method | Path | |
| --- | --- | --- |
| GET | `/health`, `/metrics` | liveness; metrics are placeholder numbers for now |
| GET | `/v1/auth/login`, `/v1/auth/callback` | Fayda sign-in |
| GET | `/v1/credit/score?sub=` | risk profile: score, limit, debt across banks, borrowing power, tier |
| GET | `/v1/user/consent/pending?sub=` | consent requests waiting for this person |
| POST | `/v1/user/consent/approve` | approve one (`{"consent_id": ...}`) |
| POST | `/v1/b2b/verify` | bank checks a person; needs their consent |
| POST | `/v1/bank/report-loan` | bank reports a loan to the registry |
| GET | `/v1/bank/debts?sub=` | everything reported against a person |
| GET | `/admin/login`, `/admin/dashboard` | admin console, `FIN_ADMIN` only |
| POST | `/v1/admin/run-janitor` | run retention now (admin session) |
| GET | `/v1/admin/risk-matrix` | operational risk report (admin session) |

Demo citizens: `fayda_8822_9911` Abebe Bikila, `fayda_4433_2211` Selamawit Tesfaye,
`fayda_7755_3322` Dawit Mulugeta, `fayda_6644_1100` Tigist Haile, and `fayda_admin_001` Kalkidan,
the admin. Scores come out the same on every run.

## Known gaps

I'd rather list these than have someone find them:

- **Banks aren't authenticated.** `bank_id` comes from the request body. A real deployment needs
  per-bank credentials (mTLS or signed requests) before any of the B2B routes make sense.
- **Score inputs are mocked** (`internal/credit/telecom_mock.go`). Real ones need data-sharing
  agreements with Ethio Telecom and the utilities.
- **The consent "push" is a log line.** The app polls every 5 seconds instead of getting a push.
- **Dashboard numbers are placeholders.** `/metrics`, the admin console's counters and the
  risk-matrix response are static until they're wired to real queries.
- Cookies don't set `Secure` because local runs are plain http. Turn it on behind TLS.
