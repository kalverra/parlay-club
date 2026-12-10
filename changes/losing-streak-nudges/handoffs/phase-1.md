# Phase 1: Phase 1: Build deterministic slump-nudge evaluator in analyzer

## Done

### Task 1: Implement `SlumpSlipInput`, `SlumpNudge`, and `BuildSlumpNudge` in…

- Added `MinSlumpStreak`, `SlumpSlipInput`, `SlumpNudge`, and `BuildSlumpNudge` in `internal/analyzer/slump.go`.
- Implemented active losing-streak counting that resets on `parlay.Won` or `parlay.Push` and tracks winless (`0-N`) season framing.
- Added diagnostic classification over the trailing streak: `Tough Beat` (`A`/`B` majority with zero Red conflicts), fixable construction habits (Red conflicts, `>= 5` average or open-slip legs, bloat / high-hold props, or `C`–`F` fallback), and replay-absent fail-soft.
- Added unit and tone tests in `internal/analyzer/slump_test.go` covering streak resets, winless framing, all habit diagnostics, replay-absent fail-soft, and `assertValueCopy` lecture-word checks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- Phase 2 can call `analyzer.BuildSlumpNudge(inputs, len(legs))` from `slipPageData` in `internal/web/slips.go` for open slips (`slip.Status == db.SlipOpen`) and skip `h.loadRecordGrades` when the raw `LOST` streak from `GradedSlipsForGroupSeason` is below `analyzer.MinSlumpStreak`.
- `SlumpNudge.SuggestSafe` is `true` for `Tough Beat` streaks, heavy-leg streaks (`avgLegs >= 5` or `openSlipLegs >= 5`), `C`–`F` streaks, and replay-absent streaks.

## Files touched

- `internal/analyzer/slump.go`
- `internal/analyzer/slump_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 200ms, generate 800ms, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
