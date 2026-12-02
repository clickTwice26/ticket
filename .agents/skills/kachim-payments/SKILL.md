---
name: kachim-payments
description: >-
  Use this skill when working on payment gateways (fakegw, bkash, paystation),
  checkout/return/IPN notification flows, worker reconciliation, refunds, or
  financial ledger reporting in backend/internal/payments/ and ticketops/.
---

# Kachim Payments & Refunds Runbook

## 1. Provider Model (`backend/internal/payments/`)

All payment providers implement `payments.Gateway` (`gateway.go`); providers with server-to-server IPN callbacks also implement `payments.Notifier`.

| Provider | Package | `CapturesOnComplete()` | Settlement Model | Refunds |
|---|---|---|---|---|
| `fake` | `payments/fakegw` | `true` | Postgres-backed stand-in (`/payments/fake/pay/{ref}`) mimicking bKash execute semantics | Automatic in Postgres (`fake_gateway_refund`) |
| `bkash` | `payments/bkash` | `true` | Money moves only on `/payment/execute`; expired holds are never charged. Token cached in `gateway_token`. | Automatic via `/refund/payment/transaction` (checks `/refund/payment/status` first) |
| `paystation` | `payments/paystation` | `false` | Money moves inside PayStation's hosted page; late payments are recorded and queued for refund. Verified via `/transaction-status` and `POST /payments/notify/paystation`. | No API; finance refunds in merchant panel, worker polls status until settled |
| `offline` | `orders/offline.go` | N/A | Desk sales (`cash`, `bank`, `bkash`) recorded directly as `payment_attempt` with `provider='offline'`. | Immediate completion in `ticketops.RequestRefund` (tickets voided immediately) |

## 2. Critical Safety Invariants

1. **Persist before calling the gateway**: Always insert `payment_attempt` (`status='starting'`) or `refund` (`status='requested'`) and commit **before** making any outbound HTTP call to bKash/PayStation. Never hold a PostgreSQL transaction open across gateway HTTP calls.
2. **Idempotent & verified settlement**:
   - Never trust browser redirect query params or unverified IPN bodies alone; always confirm via `Complete`/`Query` against the provider.
   - Verify `res.MerchantRef == attempt.MerchantRef`, `res.Currency == attempt.Currency`, `res.AmountMinor == attempt.AmountMinor`, and non-empty `res.TrxID` before marking `succeeded`. Mismatches route to `status='review'` (never auto-issue tickets).
3. **Atomic issuance**: Paid transition settles the sharded hold (`orders.SettleHold`), marks `ticket_order.status = 'paid'`, calls `OnPaid` (`tickets.Issuer.IssueInTx`) to issue tickets + enqueue `render_tickets` outbox job in the **same transaction**.
4. **Late payments & duplicate charges**:
   - If `CapturesOnComplete() == true` and the hold already ended, abandon without calling `Complete`.
   - If money was already captured after hold expiry or on an already-paid order, record the captured attempt and insert a `refund` row (`late_payment` or `duplicate_charge`) so the worker refunds automatically and `GetLedger().Balanced()` stays true.
5. **Backoff & timeouts**:
   - Keep `ProcessRefunds` retry intervals bounded before casting to PostgreSQL `int` (avoid `power(2, tries)::int` overflow at `tries >= 31`).
   - Update `updated_at` / next-check timestamps in `Reconcile` so pending attempts do not get re-queried every 5s or starve newer attempts past batch size 100.
   - Keep HTTP server `WriteTimeout` and NGINX `proxy_read_timeout` aligned with gateway client timeouts (`bkash.HTTPClient()` uses `35s`).

## 3. Testing Payments

```bash
make up
docker run --rm -u $(id -u):$(id -g) --network kachim_default \
  -v $(pwd):/repo -e HOME=/repo/.cache/home -w /repo/backend \
  -e GOPATH=/repo/.cache/go -e GOCACHE=/repo/.cache/go-build \
  -e GOTOOLCHAIN=local -e CGO_ENABLED=1 \
  -e TEST_DATABASE_URL='postgres://app:dev-only-password@db:5432/tickets?sslmode=disable' \
  -e TEST_REDIS_URL='redis://:dev-only-redis@redis:6379/0' \
  golang:1.27.4-bookworm go test -race -v ./internal/payments/... ./internal/ticketops
```
Verify 100% statement coverage with `make go-cover` after any edit.
