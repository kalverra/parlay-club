# Phase 3: Phase 3: End-to-end scenarios and living docs

## Done

### Task 4: Add multi-leg live-slip scenario tests in `internal/progress/progress_test.go`…

- Added `TestEvaluateSlipSituationalScenarios` in `internal/progress/progress_test.go` covering four end-to-end multi-leg live-slip scenarios: trailing Q4 QB, kneel-down blowout, red-zone vs. 4th-and-long, and missing/malformed/unknown-team situation fallback.
- Updated `docs/reference/odds-math.md` to document `effectiveRemainingFraction` Q4 clock bleed, `expectedPoints` game-market offsets/deltas, `scriptMultiplier` game-script scaling, and `scoringPropBoost` red-zone and FG-range adjustments.
- Verified with `go test -race ./internal/progress/...`, `good-vibes docs lint`, `good-vibes verify lint`, and `good-vibes verify test`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/reference/odds-math.md`
- `internal/progress/progress_test.go`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: gv-fix changed: docs/reference/odds-math.md, generate 500ms, lint reused, test 600ms; skipped: actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
