# Phase 2: Phase 2: Inline implied odds and payout previews on slip headers and highlights

## Done

### Task 3: Surface inline implied chance and `$10 profits $X` (using viewer preview stake on…

- Extended `SlipView` with `CombinedProfitPreview`, updated `slipCombinedOdds` in `internal/web/slips.go` to return the raw decimal multiplier, and added `slipProfitPreview` to compute payout previews via `viewerPreviewStake` (falling back to `$10` when unauthenticated or without a prior wager).
- Omitted `CombinedProfitPreview` on live and settled (`GRADED`) slip views, and cleared `CombinedProfitPreview` for versus-lobby shared slips in `internal/web/share.go`.
- Updated open, pre-kickoff locked, and public share open/locked slip headers in `web/templates/partials.html` to render inline `data-slip-combined-implied` (`X% implied`) and `data-slip-profit-preview` (`$10 profits $X`) instead of hover-only `title` tooltips.
- Updated `internal/web/slips_test.go` and `internal/web/share_test.go` to cover default `$10`, viewer wager stake (`$25`), pre-kickoff locked slips, live/settled omission, and fixed `$10` on public share pages.

### Task 4: Add `$10 profits $X` to `HighlightParlayView` combo cards (`internal/web/slips.go`…

The worker wrote no notes.

## Deviations

### Task 3

- Kept the existing `CombinedOdds combined` wording in authenticated slip headers so existing tests and layout expectations remain intact, with inline implied chance and profit preview rendered alongside it.

## Open issues

None.

## Next-phase notes

### Task 3

- Task 4 can add `ProfitPreview` (`parlay.FormatProfitPreview(parlay.DefaultPreviewStake, ...)`) to `HighlightParlayView` combo cards and update `docs/concepts/slips.md`.

## Files touched

- `docs/concepts/slips.md`
- `internal/web/pick_test.go`
- `internal/web/share.go`
- `internal/web/share_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/concepts/slips.md, generate 400ms, mod 0s, lint 7.6s, test 6.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
