# Phase 1: Phase 1: Public share token, read-only route, and Live/Settled public views

## Done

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

## Deviations

### Task 1

- The design mentioned returning `ErrNotFound`, which does not exist in `internal/db`; `EnsureSlipShareToken` and `SlipByShareToken` wrap `ErrSlipNotFound` to match `SlipByID` and all other slip queries in `internal/db/slips.go`.

### Task 2

- `slips.NextStep` returns `StepJoin` when `viewerID == 0`, which prevented `slipPageData` from entering `liveMode` for unauthenticated public viewers; `slipPageData` now checks `slips.NextStep` against the first slip member when `!hasUser && slip.Status == db.SlipLocked && len(members) > 0`.

## Open issues

None.

## Next-phase notes

### Task 1

- `EnsureSlipShareToken(ctx, slipID)` returns the 32-char hex token and wraps `ErrSlipNotFound` if the slip ID does not exist.
- `SlipByShareToken(ctx, token)` returns the hydrated `Slip` (including `GameIDs` for `SlateScopeCustom`) and wraps `ErrSlipNotFound` for empty or unknown tokens.

### Task 2

- `slip-share-view` in `web/templates/partials.html` is already factored as a standalone read-only partial and can be reused inside `#slip-share-card` for the client-side screenshot capture in Phase 2.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `cmd/server/push_test.go`
- `cmd/server/reminders_test.go`
- `cmd/server/sandbox_test.go`
- `internal/db/bugs.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0027_slip_share_token.sql`
- `internal/db/slips.go`
- `internal/db/slips_test.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/share.go`
- `internal/web/share_test.go`
- `internal/web/slips.go`
- `web/templates/partials.html`
- `web/templates/share.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 1.3s, lint reused, test 10.7s; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
