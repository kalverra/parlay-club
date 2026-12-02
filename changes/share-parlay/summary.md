---
slug: share-parlay
run: 20261202-163225-share-parlay
outcome: done
generated: 2026-12-02T17:07:48Z
---

# Run summary: share-parlay

## Outcome

- Status: done
- Branch: share-parlay
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 31m8s
- Cost: $—
- Fresh input tokens: 1868056
- Cache read tokens: 32575092
- Cache write tokens: 0
- Output tokens: 227510

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 27361661 | $— |
| gemini-4-neon-medium | 7308997 | $— |

## Phases

### Phase 1: Public share token, read-only route, and Live/Settled public views

Tasks:

- [x] Add `share_token` column and unique partial index to `slips` in `internal/db/migrations/0027_slip_share_token.sql`, implement `EnsureSlipShareToken` and `SlipByShareToken` in `internal/db`, and add unit tests for idempotency and lookup.
- [x] Add `web.NewShareHandler(deps)` for `GET /s/{token}` on `newMux` outside `RequireUser`, `Scope`, and `kickOnPage`, rendering the **Live**, **Settled**, or open slip card with `internal/web` and `cmd/server` tests.

Phase totals: 2 checkpoints, 10m58s, $—, 4494757 input / 32866 output / 4304739 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `share_token` column and unique partial index to `slips` in `internal/db/migrations/0027_slip_share_token.sql`, implement `EnsureSlipShareToken` and `SlipByShareToken` in `internal/db`, and add unit tests for idempotency and lookup.

- Added migration `internal/db/migrations/0027_slip_share_token.sql` adding nullable `share_token TEXT` to `slips` and unique partial index `idx_slips_share_token` on `slips(share_token) WHERE share_token IS NOT NULL`.
- Extracted `randomHexToken` in `internal/db/bugs.go` for 16-byte `crypto/rand` hex tokens and implemented `Store.EnsureSlipShareToken` and `Store.SlipByShareToken` in `internal/db/slips.go`.
- Added migration test `TestMigration0027SlipShareToken` (and updated schema version assertions to `27`) plus unit tests `TestEnsureSlipShareTokenIdempotentAndConcurrent` and `TestSlipByShareToken` in `internal/db/slips_test.go`.

### Task 2: Add `web.NewShareHandler(deps)` for `GET /s/{token}` on `newMux` outside `RequireUser`, `Scope`, and `kickOnPage`, rendering the **Live**, **Settled**, or open slip card with `internal/web` and `cmd/server` tests.

- Added `web.NewShareHandler(deps)` in `internal/web/share.go` to serve `GET /s/{token}` with `Cache-Control: no-store`, 404 on missing/unknown tokens, and no user, group, refresher, push, or live-stream dependencies.
- Added `web/templates/share.html`, the `slip-share-view` partial in `web/templates/partials.html`, and registered `"share"` in `internal/web/render.go` (and `internal/web/render_test.go`) to render Live, Settled (`WON`/`LOST`/`PUSH`/`VOID` + Process vs. Outcome), and Open/pre-live read-only slip cards without forms, HTMX actions, wager inputs, exports, or navigation chrome.
- Updated `slipPageData` in `internal/web/slips.go` so unauthenticated locked slips with started leg games enter `liveMode`.
- Mounted `GET /s/{token}` directly on `newMux` in `cmd/server/main.go` outside `RequireUser`, `Scope`, and `kickOnPage`, and updated all `newMux` callers in `cmd/server/*_test.go`.
- Added `internal/web/share_test.go` and `TestMuxServesShareWithoutAuthOrKick` in `cmd/server/main_test.go`.

### Phase 2: Share button, sheet, and client-side card screenshot

Tasks:

- [x] Add the **Share** button to normal and Live slip headers, the share `<dialog>` sheet, and `#slip-share-card` in `web/templates`, wired with `SlipView.ShareURL` from `EnsureSlipShareToken`, with `internal/web` tests for Live, Settled, and Open states.
- [x] Wire `web/static/app.js` to capture `#slip-share-card` as a PNG via `loadHtml2Canvas()` and share the image or perma-link via `navigator.share` with PNG download and clipboard fallbacks, plus static asset reference tests.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/access.md`, `docs/reference/routes.md`, and `docs/reference/schema.md` for the Share button, `GET /s/{token}` Live/Settled view, and `slips.share_token`, then run `good-vibes docs lint`.

Phase totals: 4 checkpoints, 19m20s, $—, 26319339 input / 180505 output / 24935051 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
