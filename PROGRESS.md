# Progress — 2026-12-02

Repo: https://github.com/themetamorphosis/ticket (branch `main`).
Plan: Revision 7 (pasted, truncated in section 8). Rules: test-first, 100% coverage gates,
no ignore pragmas, real-PostgreSQL concurrency tests, local Conventional Commits, push
only manually after `make verify` passes. GitHub CI is ignored during development.

## Milestones

| Milestone | State |
|---|---|
| 1. Foundations (toolchain, config, API/worker skeleton, migrations, publish) | Done, pushed |
| Reservations (sharded inventory, holds, buyer booking flow) | Done, pushed |
| Payments (gateway interface, fake, bKash, PayStation, reconciliation, refunds, ledger) | Done, pushed |
| Ticket issuance and delivery (PDF + QR, outbox, email, SMS pickup, A4 Bangla PDF) | Done, pushed |
| Staff (gate scanner, organizer dashboard, roles, audit, void/reissue/refund, revocation, offline sales) | Done, pushed |
| Security & reliability audit hardening (rate limits, CSRF rotation, fencing, validation, CSP/NGINX) | Done locally (verify: OK) |

## Recent updates

- Password-only staff sign-in (`00007_drop_webauthn.sql`, `/api/v1/staff/login`, `/api/v1/staff/invite/accept`) with Redis fixed-window rate limits (`internal/ratelimit`) and a 4-slot Argon2id concurrency semaphore.
- Offline desk sales (`00008_offline_sales.sql`) with cash/bank/bKash ledger breakdown in Finance.
- Redesigned A4 ticket PDF with Bangla glyphs (`NotoSerifBengali`), QR Level H, and holder photo-ID check at the gate (`3fdfb85`).
- Migration `00009_disable_invited_staff.sql` allowing disabling invited accounts cleanly, plus full remediation of all Critical, High, Medium, and Low audit findings.
- OpenAPI 3.1 contract (`api/openapi.yaml`) synced with all buyer and staff routes.

## Not started

- Redis waiting room
- `/basic/book` (no-JS booking)
- OG tag rewrite
- Shard rebalancing
- Real SMS adapter
- Infrastructure (Ansible, WireGuard, backups, …)
- Mutation-score gates (threshold not yet chosen)
- Contract tests
- Revision 6/7 items
- Launch and load testing
