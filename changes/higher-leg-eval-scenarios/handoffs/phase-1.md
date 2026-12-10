# Phase 1 handoff: Add 4–6 leg policies and bump snapshot version

## Done

- Added 8 higher-leg cross-game policies to `buildPolicyBacktests` in `internal/eval/policies.go`: `4leg_safe`,
  `5leg_safe`, `6leg_safe`, `5leg_balanced`, `5leg_longshot`, `5leg_low_hold_game_lines`, `5leg_high_hold_props`, and
  `5leg_green_hybrid`. The report now carries 17 policies in deterministic size order.
- Added `assembleGreenHybridSlips(week, totalLegs)`: pairs the week's best Green same-game 2-leg stack with
  disjoint-game `PriceTagGood` legs sorted by `compareByScoreThenHold`, rejects Red lint while filling, drops incomplete
  slips, and spends each used game once per week.
- Bumped `SnapshotVersion` from `"v1"` to `"v2"` in `internal/eval/cache.go`, so persisted 9-policy snapshots miss and
  rebuild.
- Tests:
  - `TestPolicyBacktesting` now expects all 17 policies and asserts the 4-leg Safe and 5-leg Green-stack Hybrid behavior
    on the existing narrow fixture, with the remaining higher-leg policies dropping to zero slips.
  - `TestHigherLegPolicyBacktesting` uses two 6-game weeks plus a 3-game sparse week and checks leg counts, one slip per
    full week, and sparse-week drops for every new policy.
  - `TestHigherLegPoliciesRequireDisjointGames` puts six qualifying legs in two games and proves no 4/5/6-leg slip is
    built from repeated games.
  - `TestGreenHybridPolicyRequiresGreenPair` shows zero hybrid slips without a Green pair and one 5-leg hybrid when a
    pair is present.
  - `TestSnapshotCacheV1SnapshotInvalidatedByV2` persists a `v1` row and verifies it misses, rebuilds, and returns 17
    policy rows under `v2`.

## Deviations

- The design named `internal/eval/eval_test.go` and `cache_test.go` only. Both new policy tests and the cache test live
  there; no new test files were added.
- The hybrid filler checks both the slip's own games and the week-wide `usedGames` set. The first draft only checked the
  slip, which let later pairs reuse games from an earlier hybrid slip; the one-hybrid-slip-per-full-week test caught it.
- Added `fourLegCount`, `fiveLegCount`, `sixLegCount`, `greenPairLegCount`, `greenHybridLegCnt` constants in
  `policies.go` to avoid magic numbers in the new specs.

## Open issues

- None for phase 1. Phase 2 still owns grouping the CLI and `/docs/market-eval` presentation, including the `Avg payout`
  column at phone width and the `docs/concepts/analyzer.md` policy summary.
- `chalk_bloat` (4 legs) remains in the report's existing slot before the new higher-leg rows; phase 2's render-time
  grouping by `LegCount` will place it with the 4–6 leg builds.

## Files touched

- `internal/eval/policies.go`
- `internal/eval/cache.go`
- `internal/eval/eval_test.go`
- `internal/eval/cache_test.go`
- `changes/higher-leg-eval-scenarios/design.md` (phase 1 task ticked)

## Next-phase notes

- `Report.PolicyBacktests` is still one flat 17-row slice in JSON; no schema change.
- New policy keys and labels are stable for CLI/web grouping tests:
  - `4leg_safe` — `4-leg Safe (Good Price)`
  - `5leg_safe` — `5-leg Safe (Good Price)`
  - `6leg_safe` — `6-leg Safe (Good Price)`
  - `5leg_balanced` — `5-leg Balanced (Good Price)`
  - `5leg_longshot` — `5-leg Longshot (Good Price)`
  - `5leg_low_hold_game_lines` — `5-leg Low-hold Game Lines`
  - `5leg_high_hold_props` — `5-leg High-hold Props`
  - `5leg_green_hybrid` — `5-leg Green-stack Hybrid`
- Verified with `go build ./...`, `go test -race -count=1 ./internal/eval/... ./cmd/eval/... ./internal/web/...`,
  `golangci-lint run ./...` (0 issues), and `good-vibes check higher-leg-eval-scenarios` (0 errors; only pre-existing
  docs warnings outside this change).
