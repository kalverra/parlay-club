# Phase 2: Phase 2: Share button, sheet, and client-side card screenshot

## Done

### Task 3: Add the **Share** button to normal and Live slip headers, the share `<dialog>` sheet, and `#slip-share-card` in `web/templates`, wired with `SlipView.ShareURL` from `EnsureSlipShareToken`, with `internal/web` tests for Live, Settled, and Open states.

- Added `ShareURL` to `SlipView` in `internal/web/slips.go`, populated in `slipPageData` via `Store.EnsureSlipShareToken` as `/s/<token>`.
- Added the **Share** button (`data-share-open`, `data-share-url`, `aria-controls="slip-share-dialog"`) to both the Live and normal slip headers in `web/templates/partials.html`.
- Added `slip-share-dialog` (`<dialog id="slip-share-dialog">`) with link-copy and screenshot actions plus `#slip-share-card` wrapping `slip-share-view`, and rendered it in `web/templates/slip.html`.
- Adjusted `slip-share-view` and `web/templates/share.html` so embedding `slip-share-view` inside `#slip-share-card` does not duplicate `slip-leg-*` DOM IDs or live-panel test attributes.
- Added `TestAuthenticatedSlipShareUI` in `internal/web/share_test.go` covering Open, Live, and Settled states on `GET /slips/{id}`.

### Task 4: Wire `web/static/app.js` to capture `#slip-share-card` as a PNG via `loadHtml2Canvas()` and share the image or perma-link via `navigator.share` with PNG download and clipboard fallbacks, plus static asset reference tests.

- Wired `[data-share-open]`, `[data-close-share-sheet]`, backdrop clicks, `[data-share-copy-link]`, and `[data-share-card-image]` in `web/static/app.js` to open/close `#slip-share-dialog` and update `[data-share-feedback]`.
- Added `shareSlipLink` to share the absolute `/s/<token>` perma-link via `navigator.share` with `copyText` clipboard fallback.
- Added `shareSlipCardImage` to capture `#slip-share-card` at 2x scale as a PNG via `loadHtml2Canvas()` and share it via `navigator.share({ files })` (when `navigator.canShare` accepts it) or download it via `downloadBlob`.
- Added `TestAppJSSharesSlipCardAndLink` in `internal/web/static_test.go` to verify the share-sheet, `loadHtml2Canvas()`, PNG export, `navigator.share`, download, and clipboard references in `web/static/app.js`.

### Task 5: Docs: update `docs/concepts/slips.md`, `docs/concepts/access.md`, `docs/reference/routes.md`, and `docs/reference/schema.md` for the Share button, `GET /s/{token}` Live/Settled view, and `slips.share_token`, then run `good-vibes docs lint`.

- Updated `docs/concepts/slips.md` with a **Sharing** section documenting the header **Share** button, `#slip-share-dialog`, `#slip-share-card` (`loadHtml2Canvas()` PNG capture and `navigator.share` / clipboard / download fallbacks), and `GET /s/{token}` Pre-live, Live, and Settled views (bumping `budget.max_lines` from 640 to 665).
- Updated `docs/concepts/access.md` to list `GET /s/{token}` among the public routes outside `RequireUser`, `Scope`, and `kickOnPage`, gated by a 128-bit `share_token` capability secret.
- Updated `docs/reference/routes.md` with `GET /s/{token}` in Middleware and Public routes, plus `EnsureSlipShareToken` and share-sheet behavior under Slips.
- Updated `docs/reference/schema.md` for migration `0027_slip_share_token.sql` (version 27), `slips.share_token`, `idx_slips_share_token`, and bearer-secret conventions.
- Ran `good-vibes docs lint`, passing with 0 errors and no warnings on the updated docs.

## Deviations

### Task 3

- Moved `data-live-mode` from `slip-share-view` to `web/templates/share.html` and omitted `id="slip-leg-{{.ID}}"`, `data-game-progress`, `data-leg-live-progress`, `data-owner-badge`, and `data-leg-chances` from `slip-share-view` so reusing `slip-share-view` inside `#slip-share-card` on `GET /slips/{id}` avoids duplicate DOM IDs and keeps existing `slips_test.go` element-count assertions accurate.

## Open issues

None.

## Next-phase notes

### Task 3

- `#slip-share-dialog` exposes `data-share-open` on the header **Share** buttons, `data-close-share-sheet` on the close button, `data-share-copy-link` (with `data-share-url`) for copying/sharing the link, `data-share-card-image` (with `data-share-filename="slip-<id>.png"`) for `loadHtml2Canvas()` capture of `#slip-share-card`, and `[data-share-feedback]` for status messages.

### Task 4

- `openShareSheet` pre-warms `loadHtml2Canvas()` when `#slip-share-dialog` opens so tapping `[data-share-card-image]` has the library ready sooner.
- Both `shareSlipLink` and `shareSlipCardImage` treat `AbortError` from `navigator.share` as a user dismissal rather than an error, and fall back to clipboard copy or PNG download on unsupported browsers or non-abort errors.

## Files touched

- `docs/concepts/access.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `docs/reference/schema.md`
- `internal/web/share_test.go`
- `internal/web/slips.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/share.html`
- `web/templates/slip.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: test 1s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
