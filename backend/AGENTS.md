# Backend Agent Guide (`backend/`)

Go 1.27 backend (`module kachim/backend`) with vendored dependencies in `backend/vendor/` and embedded Goose SQL migrations in `backend/migrations/`.

---

## Binaries (`backend/cmd/`)

| Binary | Entry | Responsibility |
|---|---|---|
| `cmd/api` | `cmd/api/main.go` | Starts public (`API_PUBLIC_LISTEN`) and staff (`API_STAFF_LISTEN`) HTTP servers via `server.ServeAll`. |
| `cmd/worker` | `cmd/worker/main.go` | Single-ticker loop (`EXPIRY_INTERVAL`, default `5s`): `orders.ExpireDue(500)` → `payments.Reconcile(2m, 100)` → `payments.ProcessRefunds(50)` → `fulfil.Run(20)`. |
| `cmd/migrate` | `cmd/migrate/main.go` | Runs embedded Goose migrations (`up`, `down`, `status`). |
| `cmd/publish` | `cmd/publish/main.go` | Locks event, increments `published_revision`, writes `revisions/event-<n>.json` and atomic `event.json` into `PUBLISH_DIR`. |
| `cmd/staff` | `cmd/staff/main.go` | Bootstraps staff invitations: `staff invite <email> <name> <role>`. |

---

## Internal Package Map (`backend/internal/`)

- **Infrastructure**: `config` (env parsing, including opt-in `DEV_OUTBOX`), `cmdutil` (SIGINT/SIGTERM runner), `listen` (`unix:`/`tcp:` sockets), `server` (`http.Server` timeouts & graceful shutdown), `postgres` (`pgxpool` with `QueryExecModeExec`), `redisx` (lazy Redis client + Ping), `ratelimit` (Redis Lua fixed-window rate limiter), `dbx` (`InTx`, `All[T]`, `One[T]`, `IsUniqueViolation`), `sealbox` (versioned AES-256-GCM).
- **Auth & Sessions**: `session` (SCS `pgxstore` buyer/staff managers, `CheckWrite` Origin+CSRF guard, pickup grants in session), `staffauth` (Argon2id passwords with concurrency semaphore, 72h SHA-256 hashed invites that revoke prior tokens, `session_epoch` revocation, RBAC roles `organizer | finance | support | gate`).
- **Catalog & Orders**: `catalog` (event read/quote/availability, organizer `Update` & shard-safe `SetCapacity`, single-tier `Event.Tier()`), `publish` (`event.json` writer), `orders` (sharded `Reserve`, `Cancel`, `ExpireDue`, `SettleHold`, desk `SellOffline` with `channel='offline'`).
- **Payments & Refunds**: `payments` (`Gateway` & `Notifier` interfaces, `Service` checkout/return/notify/reconcile/refunds, minor-unit `FormatAmount`/`ParseAmount`, `GetLedger` + `Balanced()`), `payments/providers` (factory), `payments/fakegw`, `payments/bkash` (v2 tokenized checkout + Postgres `gateway_token` cache), `payments/paystation` (v1 + IPN).
- **Tickets, Delivery & Gate**: `tickets` (128-bit QR creds, 80-bit Crockford fallback codes with mod-37 check char, `Issuer.IssueInTx`, designed A4 poster + tear-off ticket PDF via `tdewolff/canvas` with pure-Go HarfBuzz Bangla shaping, embedded `SpecialElite` + `NotoSerifBengali` fonts, embedded concert artwork in `internal/tickets/art/` composited once into a 150 dpi backdrop, and vector High-ECC QR code), `outbox` (`FOR UPDATE SKIP LOCKED` leased job queue, `MaxAttempts=10`), `fulfil` (`render_tickets`, `deliver_email`, `deliver_sms`, `Resend` with 10m cooldown), `delivery` (`SMTP`, `DevMailer`, `DevSMS`, `/dev/outbox` handler), `admissions` (single-entry `Admit` with `(device_id, request_id)` idempotent replay, returning `HolderName`/`HolderAge` for photo-ID check, `GateCounts`), `ticketops` (`Void`, `Reissue`, `RequestRefund`), `ops` (dashboard summary, order search/detail, `Mask`, finance queue, gate assignments), `audit` (append-only `audit_event`).
- **HTTP Layer**: `httpapi` (`httpapi.go` shared mux/JSON/405 helpers, `public.go` buyer/payment/pickup/dev routes, `staff.go` staff auth/gate/ops/organizer routes).
- **Testing**: `pgtest` (throwaway DB per test, fixtures, `Faulty`/`EachFault` error-injection wrapper).

---

## Database & Transaction Rules

- **Lock order**: Always acquire locks in the order `inventory_shard` (`ORDER BY ticket_type_id, shard FOR UPDATE`) → `ticket_order` (`FOR UPDATE`) → child tables (`payment_attempt`, `ticket`). Never invert this order across concurrent transactions.
- **No external I/O inside DB transactions**: Never hold a PostgreSQL transaction open across HTTP calls, SMTP, or disk syncs. Persist state (`starting`, `outbox_job`, `refund`), commit, perform the external call, then record the outcome in a second short transaction.
- **Money**: Always store and compute amounts in integer minor units (`bigint`, `*_minor`, e.g., paisa for BDT). Never use `float64` for money.
- **UUID queries**: Validate UUID strings and compare against `uuid` columns directly (`id = $1::uuid` or parsed UUID) rather than casting indexed columns to `::text` in `WHERE` clauses.
- **Audit trail**: Every sensitive staff, buyer, provider, or system state mutation must record an `audit.Record` entry inside the same transaction whenever possible.
- **SQL hygiene**: Escape `LIKE`/`ILIKE` wildcards (`%`, `_`, `\`) for user-provided search queries; keep all queries compatible with `pgx.QueryExecModeExec`.

---

## HTTP & Security Conventions

- **JSON 405s**: Always register routes using `get(mux, ...)`, `post(mux, ...)`, or `methods(mux, ...)` in `httpapi` so unsupported methods return JSON `405` with an `Allow` header.
- **Error responses**: Return `writeError` / `writeErrorWith` with stable `code`, safe human `message`, and optional `fields` map. Never leak internal DB/driver errors to clients.
- **CSRF protection**: Wrap every cookie-authenticated `POST` handler in `protect` (`session.CheckWrite`).
- **RBAC**: Wrap staff routes with `s.as(handler, roles...)`. `staffauth.Current` must verify both `status = 'active'` and matching `session_epoch`.
- **Health vs Readiness**: Keep `/api/v1/health` free of DB/Redis dependencies; `/api/v1/ready` checks PostgreSQL and Redis within `CheckTimeout` (2s) and names failing dependencies without error details.
- **Input validation**: Validate all request fields (trim whitespace, check bounds/formats like `device_id`, `request_id`, UUIDs, non-empty reasons) before hitting DB `CHECK` constraints so client mistakes return `400`/`422`, never `500`.

---

## Testing & 100% Coverage Rules

- Run via `Makefile` (from repo root):
  ```bash
  make go-fmt go-vet go-cover go-vulncheck go-build
  ```
- Single-package test inside the pinned container:
  ```bash
  docker run --rm -u $(id -u):$(id -g) --network kachim_default \
    -v $(pwd):/repo -e HOME=/repo/.cache/home -w /repo/backend \
    -e GOPATH=/repo/.cache/go -e GOCACHE=/repo/.cache/go-build \
    -e GOTOOLCHAIN=local -e CGO_ENABLED=1 \
    -e TEST_DATABASE_URL='postgres://app:dev-only-password@db:5432/tickets?sslmode=disable' \
    -e TEST_REDIS_URL='redis://:dev-only-redis@redis:6379/0' \
    golang:1.27.4-bookworm go test -race -v ./internal/<pkg>
  ```
- **Seams for 100% coverage**:
  - In `cmd/*`, keep `main()` minimal (`cmdutil.Main` + injectable `exit` / `newPool` seams) so startup/error paths are tested without spawning subprocesses.
  - Use `pgtest.EachFault` / `pgtest.Faulty` to cover DB error branches cleanly without mocks.
  - Never add `//nolint` or `//go:build ignore`; `make no-pragmas` will fail.
- **Ticket PDF preview & artwork**:
  - Ticket artwork (`internal/tickets/art/`), `headliner`, and `venueBangla` (`wording.go`) are currently tailored to the single concert (*Kuasha Bondi Shohor* at Khulna Zilla Stadium). Note `art.go` caches static art via `sync.Once`, and `draw.go` includes a workaround for `tdewolff/canvas`'s PDF writer opacity state after images.
  - To visually inspect rendered ticket PDFs/PNGs locally (written to gitignored `backend/internal/tickets/testdata/`):
    ```bash
    go test ./internal/tickets -run TestRenderGolden -update
    ```
- **Vendoring**: If `go.mod` changes, run `go mod tidy && go mod vendor` inside the Go container and verify `govulncheck` passes.
