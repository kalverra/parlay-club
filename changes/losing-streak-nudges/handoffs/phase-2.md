# Phase 2: Phase 2: Render slump heads-up on open slips with Safe-mode shortcut

## Done

### Task 2: Wire `BuildSlumpNudge` into `slipPageData` in `internal/web/slips.go` (open slips only…

- Wired `analyzer.BuildSlumpNudge` into `slipPageData` (`internal/web/slips.go`) via `loadSlumpNudge` for open slips only, skipping `LegsForSlips` and `loadRecordGrades` when the active `LOST` streak is below `analyzer.MinSlumpStreak`.
- Added `SlumpNudgeView` to `SlipPage` and rendered a compact phone-first `data-slump-nudge` card in `web/templates/partials.html` above `#slip-highlights` with a one-tap **Try Safe highlights** HTMX button (`hx-get="/slips/{{.Slip.ID}}/highlights?risk=safe"`).
- Added handler tests (`TestSlipSlumpNudge`) in `internal/web/slips_test.go` covering 3+ straight losses, locked/graded suppression, and `WON`/`PUSH` streak resets.
- Documented the slump heads-up in `docs/concepts/analyzer.md`.

## Deviations

### Task 2

- The web page struct is `SlipPage` (not `SlipPageData`) in `internal/web/slips.go`.
- `replay.SlipReviewSummary` exposes `ParlayLetter` and `RedCodes` but not per-slip bloat or high-hold leg counts, so `loadSlumpNudge` populates `ParlayLetter`, `RedConflicts`, and `LegCount` (from `LegsForSlips`) and leaves `HasBloat` / `HighHoldLegs` at zero.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/analyzer.md`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix reused, generate 500ms, lint reused, test 3.9s; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 1
