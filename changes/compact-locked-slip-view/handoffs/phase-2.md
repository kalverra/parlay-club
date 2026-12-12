# Phase 2: Phase 2: Move "My wager" to an optional modal triggered by "I placed it"

## Done

### Task 2: Add `GET /slips/{id}/wagers/me` (`h.getWager`), add `<dialog id="wager-dialog">`…

The worker wrote no notes.

### Task 3: Add `ViewerHasWager` and `ViewerWagerSummary` to `ExportView` and `SlipView` to render…

- Added `ViewerHasWager` and `ViewerWagerSummary` (via `formatWagerSummary` and `viewerWagerSummary`) to `ExportView` (`internal/web/export.go`) and `SlipView` (`internal/web/slips.go`), and extracted `slipProcessOutcome` to keep `buildSlipPage` within cyclomatic complexity limits.
- Rendered compact `Log wager` / `$10 @ +118 ✎` modal triggers (`hx-get="/slips/{id}/wagers/me"` targeting `#wager-dialog-body`) in `slip-export` (used on pre-kickoff locked slips and inside Live's `<details data-live-secondary>`) and in the `GRADED` header of `slip-panel` (`web/templates/partials.html`).
- Wired `#wager-dialog` open (`htmx:afterSwap` on `#wager-dialog-body` and `wager-prompt` Hx-Trigger), close (`wager-saved` and `[data-close-wager-dialog]`), backdrop click, body cleanup on `close`, and `[data-book-preset]` / `[data-boost-preset]` click handlers in `web/static/app.js`.
- Added coverage in `internal/web/export_test.go` and `internal/web/wagers_test.go` (`TestWagerTriggerOnLockedLiveAndGradedSlips`), and updated `docs/concepts/slips.md` and `docs/reference/routes.md` (`good-vibes docs lint` passes with 0 errors).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- Phase 3 will move `#slip-export` inside `#slip-panel` for `Status == LOCKED && !LiveMode`; `[data-placed-bar]` inside `slip-export` already carries the `Log wager` / `$10 @ +118 ✎` modal trigger and will continue to work in the shaded footer.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/export.go`
- `internal/web/export_test.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/wagers_test.go`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/slip.html`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, docs/reference/routes.md, generate 500ms, lint reused, test 600ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
