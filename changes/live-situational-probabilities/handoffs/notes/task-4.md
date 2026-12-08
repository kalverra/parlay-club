## Done

- Added `TestEvaluateSlipSituationalScenarios` in `internal/progress/progress_test.go` covering four end-to-end multi-leg live-slip scenarios: trailing Q4 QB, kneel-down blowout, red-zone vs. 4th-and-long, and missing/malformed/unknown-team situation fallback.
- Updated `docs/reference/odds-math.md` to document `effectiveRemainingFraction` Q4 clock bleed, `expectedPoints` game-market offsets/deltas, `scriptMultiplier` game-script scaling, and `scoringPropBoost` red-zone and FG-range adjustments.
- Verified with `go test -race ./internal/progress/...`, `good-vibes docs lint`, `good-vibes verify lint`, and `good-vibes verify test`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

test(progress): add situational slip scenarios and odds math docs

Add end-to-end multi-leg slip tests for trailing Q4, kneel-down blowout,
red-zone vs. 4th-and-long, and missing-situation fallback, and update
the odds-math reference doc to reflect the live situational layer.
