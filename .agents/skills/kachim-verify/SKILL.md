---
name: kachim-verify
description: >-
  Use this skill when running the Kachim Comms ticketing verification suite,
  starting or resetting the local Docker Compose stack, generating a local staff
  invite, or diagnosing 100% test coverage, lint, or pragma gate failures.
---

# Kachim Verification & Local Stack Runbook

## 1. Full Verification Gate (Pre-Push)

Run the exact same entry point as `.github/workflows/ci.yml`:

```bash
make verify
```

`make verify` runs in order:
1. `make no-pragmas` — runs `scripts/check-no-ignore-pragmas.sh` across `backend/`, `web/`, and `api/`.
2. `make verify-go` — `go-fmt`, `go-vet`, `go-test` (`-race` against Compose Postgres 17 & Redis 8), `go-cover` (100.0% statement coverage), `go-vulncheck`, `go-build`.
3. `make verify-web` — `web-install` (`npm ci`), `web-lint` (`eslint --max-warnings=0`), `web-test` (Vitest 100% V8 coverage across `buyer` and `staff`), `web-build` (Next.js static exports).

## 2. Targeted Checks During Development

### Backend (Go)
```bash
make up                  # Ensure Postgres 17 and Redis 8 are healthy
make go-fmt-fix          # Fix formatting
make go-vet              # Static analysis
make go-cover            # Full race test + 100% coverage report
make go-vulncheck        # Go vulnerability scan
make go-build            # Compile all binaries into backend/bin/
```

When `go-cover` fails, `scripts/check-go-coverage.sh` prints every function under `100.0%`. To inspect uncovered lines in one package:
```bash
docker run --rm -u $(id -u):$(id -g) --network kachim_default \
  -v $(pwd):/repo -e HOME=/repo/.cache/home -w /repo/backend \
  -e GOPATH=/repo/.cache/go -e GOCACHE=/repo/.cache/go-build \
  -e GOTOOLCHAIN=local -e CGO_ENABLED=1 \
  -e TEST_DATABASE_URL='postgres://app:dev-only-password@db:5432/tickets?sslmode=disable' \
  -e TEST_REDIS_URL='redis://:dev-only-redis@redis:6379/0' \
  golang:1.27.4-bookworm \
  sh -c 'go test -race -coverprofile=/tmp/c.out ./internal/<pkg> && go tool cover -func=/tmp/c.out'
```

### Ticket PDF Visual Preview
To generate sample A4 ticket previews (`backend/internal/tickets/testdata/ticket.pdf` and `ticket.png`, gitignored) inside the pinned Go container:
```bash
docker run --rm -u $(id -u):$(id -g) --network kachim_default \
  -v $(pwd):/repo -e HOME=/repo/.cache/home -w /repo/backend \
  -e GOPATH=/repo/.cache/go -e GOCACHE=/repo/.cache/go-build \
  -e GOTOOLCHAIN=local -e CGO_ENABLED=1 \
  golang:1.27.4-bookworm go test ./internal/tickets -run TestRenderGolden -update
```

### Frontend (`web/buyer` & `web/staff`)
```bash
make web-lint
make web-test
make web-build
```

To run one workspace without re-running `npm ci`:
```bash
docker run --rm -u $(id -u):$(id -g) --network kachim_default \
  -v $(pwd):/repo -e HOME=/repo/.cache/home -w /repo/web \
  -e npm_config_cache=/repo/.cache/npm -e NEXT_TELEMETRY_DISABLED=1 \
  node:24.22.3-bookworm-slim npm run test:coverage --workspace=@kachim/staff
```

## 3. Local End-to-End Stack

```bash
make app-up
```
This runs `seed` → `publish-dev` → `web-build` → starts `api`, `worker`, and `web` (NGINX):
- Buyer site: `http://localhost:8088/`
- Dev outbox (fake email/SMS + PDFs): `http://localhost:8088/dev/outbox`
- Staff site: `http://localhost:8089/`

Bootstrap the first organizer account:
```bash
make staff-invite EMAIL=org@example.org NAME="Organizer Name" ROLE=organizer
```
Valid roles: `organizer`, `finance`, `support`, `gate`.

Stop or wipe local services:
```bash
make app-down   # Stop api, worker, web (keeps DB/Redis volumes)
make down       # Stop all services (keeps volumes)
make reset      # Stop all services and delete volumes
```

## 4. Port Conflicts

If host ports `5432`, `6379`, `8088`, or `8089` are occupied, copy `.env.example` to gitignored `.env` and override `DB_HOST_PORT`, `REDIS_HOST_PORT`, `WEB_HOST_PORT`, and `STAFF_HOST_PORT`. If overriding `STAFF_HOST_PORT`, also set `GATE_ORIGIN=http://localhost:<STAFF_HOST_PORT>` so staff CSRF `Origin` checks pass.

## 5. Commit Checklist

- Verify `git status` has no `.env` or secret files.
- Confirm `make verify` passes cleanly.
- Commit small logical units with Conventional Commits (`feat(...)`, `fix(...)`, `refactor(...)`, `test(...)`, `chore(...)`).
- Never push automatically unless explicitly requested.
