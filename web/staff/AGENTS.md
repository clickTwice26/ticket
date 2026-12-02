# Staff Web App Guide (`web/staff/`)

Static Next.js 16 + React 19 + **Material UI v9 (Emotion)** app (`@kachim/staff`) for organizers, finance, support, and gate scanners. Served only over the staff listener (`:8089` locally, WireGuard VPN in production).

**Read `docs/DESIGN_GUIDELINES.md` before adding or changing any page or component.** It is the binding UI contract for this workspace.

---

## Architecture & Routes

`next.config.mjs` uses `output: 'export'`, `trailingSlash: true`, `images: { unoptimized: true }`, `reactStrictMode: true`.

Every authenticated route wraps its screen in `<StaffShell roles={[...]}>{(me) => <Screen me={me} />}</StaffShell>` and is registered in `PAGES` inside `components/StaffShell.jsx`:

| Route | Allowed Roles | Screen Component | Purpose |
|---|---|---|---|
| `/` | `organizer`, `finance`, `support`, `gate` | `Overview` | Sales KPIs + per-gate admission counts (gate role sees shortcut to `/scan/`) |
| `/scan/` | `organizer`, `gate` | `Scanner` + `Camera` | Gate QR (`BarcodeDetector` / `@zxing/browser`) & fallback code scanner |
| `/orders/` | `organizer`, `finance`, `support` | `Orders` | Search orders, inspect detail/audit, resend/reissue/void/refund by role |
| `/sell/` | `organizer`, `finance`, `support` | `OfflineSale` | Record fee-free cash/bank/bKash desk sales with `Idempotency-Key` |
| `/finance/` | `organizer`, `finance` | `Finance` | Ledger balance summary + "Needs attention" reviews/refunds queue |
| `/event/` | `organizer` | `EventEditor` | Edit event details, safely change capacity, publish `event.json` |
| `/people/` | `organizer` | `People` | Manage gates, assign gate staff, invite staff, revoke access |
| `/audit/` | `organizer` | `AuditLog` | Recent 200 append-only audit events |
| `/invite/` | *(no shell)* | `InviteAccept` | Accept 72h invitation link (`#<token>`) and set Argon2id password |

Key shared modules:
- `theme/theme.js` + `components/Providers.jsx`: Self-hosted `@fontsource-variable/onest`, MUI CSS variables (`colorSchemeSelector: 'class'`), `InitColorSchemeScript` in `app/layout.jsx`, Kachim (default) & Classic palettes.
- `lib/api.js`: Same-origin `fetch` client (`credentials: 'same-origin'`), `X-CSRF-Token` from `GET /api/v1/session`, `ApiError`.
- `lib/device.js`: Persistent `localStorage` UUID `device_id` for gate admission idempotency.
- `lib/sound.js`: Web Audio verdict cues for gate scanner.
- `components/icons.jsx`: **All icons come from here** (Hugeicons mapped to Material-style names). `@mui/icons-material` is intentionally not installed.

---

## Mandatory Design & Implementation Rules (`docs/DESIGN_GUIDELINES.md`)

1. **Full-width gutter layout**: Wrap every shell page in `<PageContainer>` (16px `xs` / 32px `sm+` padding). Never center full pages inside a narrow max-width column (only `AuthCard` opts into `maxWidth`).
2. **PageHeader portals into the AppBar**: Every shell page must render `<PageHeader title subtitle actions />`. On `md+` it portals into `StaffShell`'s `PageHeaderSlot`. Note `actions` is mounted twice (desktop portal + mobile inline), so keep `actions` stateless buttons only.
3. **Pure MUI & `sx` only**:
   - No `style={{}}` props.
   - No CSS classes (`app/globals.css` holds only the reduced-motion rule).
   - No raw HTML `<button>`, `<input>`, `<select>`, `<table>`, or `window.confirm`. Use MUI controls (`TextField select` with `slotProps={{ select: { native: true } }}` for mobile-friendly pickers).
   - Never hard-code colours in components; use theme palette keys (`primary.main`, `error.main`, `text.secondary`, etc.).
   - Use theme spacing units (`p: 2`, `gap: 3`), not pixel strings.
4. **Responsive without JS layout hooks**: Never use `useMediaQuery` for layout switches (causes first-paint flash on static export). Use CSS breakpoint `sx` objects and `<DesktopOnly>` / `<MobileOnly>` + `<RecordCard>` (`components/RecordList.jsx`) for any table with >4 columns. Verify zero horizontal overflow at `375px`.
5. **Standard states & audited actions**:
   - Loading → `<LoadingState />`; errors → `<Alert severity="error">`; empty → `<EmptyState />`.
   - Status pills → `<StatusChip status={...} />`.
   - Audited/consequential actions → `<ReasonAction />` / `<ConfirmDialog />` (pass `destructive` for void/refund/revoke).
6. **Gate scanner invariants (`Scanner.jsx` & `Camera.jsx`)**:
   - Never show green (`admitted`) without a confirmed server response; unanswered scans enter `unconfirmed` and retry with the **exact same** `(device_id, request_id)`.
   - Guard against duplicate frame submissions with a synchronous ref, always stop `MediaStream` tracks and decoders on unmount/abort (even if `getUserMedia` resolves late), and keep callback/factory props stable so `Camera` does not restart on parent re-renders.
   - Verdicts always combine colour, icon, text, and sound (never colour alone), and display `Check photo ID: <holder_name>, age <holder_age>` when returned by `POST /api/v1/admissions`.

---

## Testing & 100% Coverage Rules

- Render components through `test/render.jsx` (provides the MUI theme) and mock `lib/api` via `test/apiMock.js`.
- Vitest enforces **100%** `lines`, `statements`, `functions`, and `branches` across `app/`, `components/`, `lib/`, `theme/`, and `next.config.mjs` with zero ignore pragmas.
- ESLint enforces `noInlineConfig: true` and `--max-warnings=0`.
- **Timeout awareness**: Heavy MUI form tests using `userEvent.type` (notably `OfflineSale.test.jsx` and `dashboard.test.jsx`) run close to Vitest's default 5000ms timeout under parallel workers; keep typing concise or pass an explicit test timeout when simulating multi-submission flows.

Run staff tests alone in the pinned Node container:
```bash
docker run --rm -u $(id -u):$(id -g) --network kachim_default \
  -v $(pwd):/repo -e HOME=/repo/.cache/home -w /repo/web \
  -e npm_config_cache=/repo/.cache/npm -e NEXT_TELEMETRY_DISABLED=1 \
  node:24.22.3-bookworm-slim npm run test:coverage --workspace=@kachim/staff
```
