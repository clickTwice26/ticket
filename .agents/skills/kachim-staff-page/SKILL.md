---
name: kachim-staff-page
description: >-
  Use this skill when adding or modifying any page, table, dialog, or shared
  component in web/staff/ so it complies with docs/DESIGN_GUIDELINES.md, RBAC,
  responsive rules, and the 100% Vitest coverage gate.
---

# Adding or Modifying a Staff App Page (`web/staff/`)

Always read `docs/DESIGN_GUIDELINES.md` first. This checklist summarizes the exact steps required for every screen in `web/staff/`.

## 1. Route & RBAC Wiring

1. Create `web/staff/app/<route>/page.jsx` exporting a default component that renders:
   ```jsx
   'use client';
   import { StaffShell } from '../../components/StaffShell';
   import { MyScreen } from '../../components/MyScreen';

   export default function Page() {
     return <StaffShell roles={['organizer']}>{(me) => <MyScreen me={me} />}</StaffShell>;
   }
   ```
2. Add the route entry (`href`, `label`, `roles`, `icon`) to `PAGES` in `web/staff/components/StaffShell.jsx`.
3. Add a route smoke test in `web/staff/app/pages.test.jsx`.
4. Ensure any new icon is exported from `web/staff/components/icons.jsx` (wrapping `@hugeicons/core-free-icons`). Never install `@mui/icons-material`.

## 2. Layout, Chrome & Styling Checklist

- Outermost element is `<PageContainer>` (`components/PageContainer.jsx`). Never wrap pages in a centered `maxWidth` container unless it is a chrome-free auth card (`AuthCard`).
- Render `<PageHeader title="..." subtitle="..." actions={...} />` as the first child. Remember `actions` mounts twice (desktop AppBar portal + mobile inline) — keep it to stateless buttons only.
- Use pure MUI components + `sx` prop with theme palette keys (`primary.main`, `error.main`, `text.secondary`) and theme spacing units (`p: 2`, `gap: 3`).
  - No `style={{}}` props.
  - No custom CSS classes in `app/globals.css`.
  - No hard-coded hex/rgb colors inside components.
  - No `useMediaQuery` for layout decisions (use `sx` breakpoint objects or `DesktopOnly`/`MobileOnly`).
- Use standard state & action components:
  - Loading → `<LoadingState />`
  - Error → `<Alert severity="error">`
  - Empty → `<EmptyState />` (or spanning `TableRow`/`TableCell` inside a table)
  - Status badges → `<StatusChip status={...} />`
  - Audited/destructive mutations → `<ReasonAction />` or `<ConfirmDialog />` (never `window.confirm`).
- **Wide tables (>4 columns)**: Render a desktop `<Table>` with `minWidth` inside `<DesktopOnly>` and `<RecordCard>` list inside `<MobileOnly>` (`components/RecordList.jsx`).

## 3. Testing & Verification

1. Render screens using `web/staff/test/render.jsx` and mock `lib/api` using `web/staff/test/apiMock.js`.
2. Cover 100% of `lines`, `statements`, `functions`, and `branches` with **no** ignore pragmas or ESLint disables.
3. Verify lint, tests, and static export:
   ```bash
   make no-pragmas web-lint web-test web-build
   ```
4. Check responsive overflow at `375px` width (`document.documentElement.scrollWidth - document.documentElement.clientWidth === 0`).
