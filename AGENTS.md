# Kachim Comms Ticketing — Agent Guide

Buyer site, organizer dashboard, and gate scanner for a single concert.

- **Frontends (`web/buyer`, `web/staff`)**: Next.js 16 static exports (`output: 'export'`, `trailingSlash: true`). No Node server runs in production; NGINX serves `out/` directly and proxies `/api/` and `/payments/` to Go.
- **Backend (`backend/`)**: Go 1.27 API (`cmd/api`), background worker (`cmd/worker`), migration runner (`cmd/migrate`), event publisher (`cmd/publish`), and staff bootstrap CLI (`cmd/staff`).
- **State**: PostgreSQL 17 is the **only** source of truth (inventory, holds, payments, refunds, tickets, sessions, outbox jobs, audit log). Redis 8 is wired for readiness (`/api/v1/ready`) and fixed-window rate limiting (`internal/ratelimit`); waiting room and display counters are planned (not yet implemented).

Read the scoped guide for the area you are editing:
- Go backend & SQL migrations: `backend/AGENTS.md`
- Buyer web app (plain CSS): `web/buyer/AGENTS.md`
- Staff web app (Material UI v9): `web/staff/AGENTS.md` and `docs/DESIGN_GUIDELINES.md`

On-demand runbooks live in `.agents/skills/`:
- `kachim-verify` — verification gate, local stack (`make app-up`), debugging 100% coverage failures
- `kachim-db-migration` — writing and testing embedded Goose SQL migrations
- `kachim-payments` — payment gateways (`fake`, `bkash`, `paystation`), reconciliation, refunds, ledger
- `kachim-staff-page` — adding/changing `web/staff` screens per `docs/DESIGN_GUIDELINES.md`

---

## Non-Negotiable Working Rules

1. **Test first.** Write a failing test, make it pass, then refactor.
2. **100% coverage gate with zero escape hatches.**
   - Go statement coverage across `./...` must be exactly `100.0%` (`scripts/check-go-coverage.sh`).
   - Frontend (`web/buyer` and `web/staff`) `lines`, `statements`, `functions`, and `branches` must each be `100%`.
   - `scripts/check-no-ignore-pragmas.sh` rejects `v8/c8/istanbul ignore`, `eslint-disable`, `@ts-ignore`, `@ts-nocheck`, `//nolint`, and `//go:build ignore` across `backend/`, `web/`, and `api/`.
   - Never exclude code from coverage. Restructure untestable paths using dependency seams (see `exit`, `newPool`, `pgtest.Faulty`, and injectable props).
3. **Real PostgreSQL & Redis for backend tests.** Database and concurrency tests run against the Docker Compose PostgreSQL 17 and Redis 8 containers via `internal/pgtest`, which creates a throwaway database per test. Never substitute SQLite or DB mocks for repository/concurrency logic.
4. **Pinned container toolchains via `Makefile`.** Every `make` target runs Go (`golang:1.27.4-bookworm`) and Node (`node:24.22.3-bookworm-slim`) inside Docker on the `kachim_default` network so local runs match `.github/workflows/ci.yml` exactly.
5. **Commit small, never push automatically.** Make small local Conventional Commits after each test → code → refactor slice. Only push manually after `make verify` passes.
6. **Keep secrets out of git.** Put real provider/SMTP credentials only in gitignored `.env` (never `.env.example`, code, or frontend bundles).
7. **Strict UI isolation between `web/buyer` and `web/staff`.** Never import Material UI, Emotion, or `web/staff` components/styles into `web/buyer`.

---

## Repository Layout

| Path | Role |
|---|---|
| `backend/cmd/api` | Dual-listener HTTP server: public buyer listener (`API_PUBLIC_LISTEN`) + isolated VPN-only staff listener (`API_STAFF_LISTEN`) |
| `backend/cmd/worker` | Background ticker loop: hold expiry, payment reconciliation, refund retries, PDF rendering & email/SMS fulfilment |
| `backend/cmd/migrate` | Goose migration CLI (`up`, `down`, `status`) using embedded SQL in `backend/migrations/` |
| `backend/cmd/publish` | CLI publishing `event.json` + versioned `revisions/event-<n>.json` into `PUBLISH_DIR` |
| `backend/cmd/staff` | Bootstrap CLI to invite the first staff member (`staff invite <email> <name> <role>`) |
| `backend/internal/` | Domain packages (`admissions`, `audit`, `catalog`, `config`, `dbx`, `delivery`, `fulfil`, `httpapi`, `listen`, `ops`, `orders`, `outbox`, `payments`, `pgtest`, `postgres`, `publish`, `ratelimit`, `redisx`, `sealbox`, `server`, `session`, `staffauth`, `ticketops`, `tickets`) |
| `backend/migrations/` | Goose SQL migrations (`00001`–`00009`), embedded into Go binaries |
| `backend/seed/dev.sql` | Idempotent local development event (`kachim-live` / Kuasha Bondi Shohor, Khulna Zilla Stadium, 620 BDT, 200 capacity across 16 shards) |
| `backend/vendor/` | Vendored Go dependencies (tracked in git) |
| `web/buyer/` | Buyer Next.js static export (`@kachim/buyer`, plain CSS + Hugeicons) |
| `web/staff/` | Organizer/Finance/Support/Gate Next.js static export (`@kachim/staff`, MUI v9 + Emotion + ZXing) |
| `api/openapi.yaml` | OpenAPI 3.1 contract covering system, public buyer, and staff API routes |
| `infra/nginx/` | Local NGINX dev mirrors (`buyer-dev.conf` on `:8088`, `staff-dev.conf` on `:8089`, shared security header includes) |
| `infra/ansible/` | Placeholder for staging/production host provisioning (not yet implemented) |
| `docs/DESIGN_GUIDELINES.md` | Authoritative UI contract for `web/staff` |
| `scripts/` | Verification gates (`check-go-coverage.sh`, `check-no-ignore-pragmas.sh`) |

---

## Common Commands

```bash
make up           # Start PostgreSQL 17 and Redis 8 (Docker Compose)
make migrate      # Apply embedded Goose migrations to local DB
make seed         # Apply migrations + load idempotent dev event (kachim-live)
make publish-dev  # Publish event.json into .cache/site/event.json
make app-up       # Seed, publish, build web exports, start api + worker + nginx (:8088 buyer, :8089 staff)
make app-down     # Stop app stack (keeps DB/Redis volumes)
make reset        # Stop all containers and delete DB/Redis volumes

make staff-invite EMAIL=a@b.org NAME="A B" ROLE=organizer  # Generate 72h staff invite URL

make verify       # Full pre-push gate: no-pragmas + verify-go + verify-web
make verify-go    # go-fmt, go-vet, go-test (-race) + 100% go-cover, go-vulncheck, go-build
make verify-web   # web-lint (max-warnings=0), web-test (100% coverage), web-audit, web-build (static exports)
make go-fmt-fix   # Auto-format Go files with gofmt
```

Local URLs after `make app-up`:
- Buyer site: `http://localhost:8088/`
- Staff site: `http://localhost:8089/`
- Dev outbox (fake email/SMS + rendered PDFs): `http://localhost:8088/dev/outbox`

---

## Architectural Invariants

### Dual-Listener Security Boundary
- `httpapi.NewPublic` and `httpapi.NewStaff` build completely separate `http.ServeMux` handlers served on separate sockets (`API_PUBLIC_LISTEN` vs `API_STAFF_LISTEN`). Staff routes are **never** reachable on the buyer listener.
- Every API response sets `Cache-Control: no-store` and `X-Content-Type-Options: nosniff` (`httpapi.withDefaults`) and caps request bodies at `64 KiB`.
- State-changing `POST` routes require **both** exact `Origin` matching (`PUBLIC_ORIGIN` for buyer, `GATE_ORIGIN` for staff) and a constant-time `X-CSRF-Token` verified against the SCS session (`session.CheckWrite`).
- Buyer sessions (`kc_buyer`, `SameSite=Lax`, 24h lifetime / 12h idle) and staff sessions (`kc_staff`, `SameSite=Strict`, 12h lifetime / 2h idle) are stored in separate PostgreSQL tables (`buyer_session`, `staff_session`).
- Staff authentication is **password-only** (Argon2id, min 12 chars); WebAuthn was dropped in migration `00007_drop_webauthn.sql`. Revoking a staff member bumps `session_epoch`, immediately invalidating active sessions.

### Data Integrity & Concurrency
- **Sharded inventory**: Each `ticket_type` splits capacity across `inventory_shard` rows (`0..63`) so concurrent holds avoid single-row contention. Deferred triggers (`check_capacity_sums`) guarantee `sum(inventory_shard.capacity) = ticket_type.capacity <= event.capacity`.
- **Mandatory lock order**: Always lock `inventory_shard` rows ascending by `(ticket_type_id, shard)` **before** locking `ticket_order` to prevent deadlocks.
- **PgBouncer compatibility**: `postgres.Open` uses `pgx.QueryExecModeExec` (simple protocol, no prepared-statement cache) for transaction-pooling safety.
- **Append-only / immutable tables**: `audit_event` and `payment_event` reject `UPDATE`/`DELETE` via DB triggers (`audit_event` also rejects `TRUNCATE`). `order_line`, `hold`, `ticket_document`, `admission`, and `scan_attempt` reject mutations via `reject_update()`.
- **Encrypted ticket credentials**: `TICKET_KEY` (32 random bytes, base64) seals QR + fallback credentials via AES-256-GCM (`sealbox`). Only SHA-256 digests are queried at the gate.

### Known Project Gaps (Track Before Production)
- **Not yet started** (see `PROGRESS.md`): Redis waiting room, `/basic/book` no-JS flow, OG tag rewrite, shard rebalancing, real SMS aggregator, Ansible/WireGuard/backups, mutation-score gates, contract tests, build-time CSP script hashes/nonces.
- **Dev outbox**: `/dev/outbox` is disabled by default and requires explicit `DEV_OUTBOX=true` (set only in `docker-compose.yml`); never set `DEV_OUTBOX=true` in production.
