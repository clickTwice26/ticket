---
name: kachim-db-migration
description: >-
  Use this skill when creating, modifying, or testing PostgreSQL schema changes
  and embedded Goose SQL migrations under backend/migrations/.
---

# Kachim Database Migration Runbook

## 1. Conventions & Constraints

- Migrations live in `backend/migrations/` as `0000N_<snake_case>.sql` and are embedded into Go binaries via `backend/migrations/migrations.go`.
- Every migration **must** include both `-- +goose Up` and `-- +goose Down` sections.
- Wrap PL/pgSQL functions (`CREATE FUNCTION ... $$ ... $$`) in `-- +goose StatementBegin` / `-- +goose StatementEnd`.
- Preserve PgBouncer transaction-pooling compatibility (`pgx.QueryExecModeExec`): avoid session-level `SET`, temporary tables across transactions, or prepared statements.
- Store timestamps as `timestamptz` (UTC) and money as `bigint` minor units (`*_minor >= 0`).

## 2. Schema Invariants to Preserve

- **Capacity sum invariant**: `sum(inventory_shard.capacity) = ticket_type.capacity <= event.capacity`, enforced by deferred `check_capacity_sums()` triggers (`00002_reservations.sql`).
- **Mandatory lock order**: Any SQL or Go code mutating inventory and orders must lock `inventory_shard` ascending by `(ticket_type_id, shard)` before `ticket_order`.
- **Append-only & immutable tables**:
  - `audit_event`: `BEFORE UPDATE OR DELETE` and `BEFORE TRUNCATE` via `audit_event_append_only()`.
  - `payment_event`: append-only via `audit_event_append_only()`.
  - `order_line`, `hold`, `ticket_document`, `admission`, `scan_attempt`: immutable via `reject_update()`.
- **Staff constraints**: `staff.email` must be lowercase (`email = lower(email)`), and check `CHECK (status = 'invited' OR password_hash IS NOT NULL)` whenever modifying `staff.status` transitions.
- **UUID columns**: Index and query UUID columns as `uuid`, not `::text`.

## 3. Authoring & Testing Steps

1. Check the highest existing migration number in `backend/migrations/` and create the next sequential file (`00009_<name>.sql`).
2. Add or update tests in `backend/migrations/migrations_test.go` covering:
   - Applying the new migration up, down, and up again cleanly.
   - Exercising every new `CHECK`, `UNIQUE`, foreign key, and trigger constraint against real PostgreSQL.
3. Run migration tests and full backend verification:
   ```bash
   make up
   docker run --rm -u $(id -u):$(id -g) --network kachim_default \
     -v $(pwd):/repo -e HOME=/repo/.cache/home -w /repo/backend \
     -e GOPATH=/repo/.cache/go -e GOCACHE=/repo/.cache/go-build \
     -e GOTOOLCHAIN=local -e CGO_ENABLED=1 \
     -e TEST_DATABASE_URL='postgres://app:dev-only-password@db:5432/tickets?sslmode=disable' \
     -e TEST_REDIS_URL='redis://:dev-only-redis@redis:6379/0' \
     golang:1.27.4-bookworm go test -race -v ./migrations
   make migrate
   make verify-go
   ```
4. If the schema change alters seed assumptions, update `backend/seed/dev.sql` and test `make seed`.
