# Phase 1: Phase 1: Quadrant breakdown math and pick-tray replacement

## Done

### Task 1: Extend `internal/analyzer/breakdown.go` with per-leg `PriceScore`, `PriceTag`…

- Extended `ChanceStep` in `internal/analyzer/breakdown.go` with `Odds`, `PriceScore`, `PriceTag`, `PayoutShare`, `HasRedLint`, and per-leg `Band: hitBand(prob)`.
- Extended `ChanceBreakdown` with geometric-mean `AvgLegProb`, compact 4–5 step `Compounding` (`CompoundingStep`), and percentage-only `Takeaway` copy across all six priority branches.
- Added unit tests in `internal/analyzer/breakdown_test.go` covering zero/single/multi-leg fields, `HasRedLint` propagation, geometric-mean compounding windows (1, 2, 3, 4, and 6 legs), and all takeaway branches with `1 in` and lecture-word checks.

### Task 2: Replace `ChanceWaterfallView` with `SlipQuadrantView` (320×148 inline-SVG quadrant…

- Replaced `ChanceWaterfallView`, `ChanceWaterfallNode`, and `newChanceWaterfallView` in `internal/web/review.go` with `SlipQuadrantView`, `SlipQuadrantDot`, and `newSlipQuadrantView` (320x148 inline-SVG geometry, payout-scaled radii, Red lint rings, and 12-pass deterministic collision nudging).
- Extracted reusable `slip-quadrant-card` and `leg-chance-bars` partials in `web/templates/partials.html`, replaced the `pick-tray` waterfall with `slip-quadrant-card`, added numbered `data-quadrant-index` badges on priced tray legs, and switched `pick-dock` to read `.Quadrant`.
- Updated `PickDockView`, `TrayLegView`, `pickSwap`, and `buildDockView` in `internal/web/pick.go` to populate `Quadrant` and `QuadrantIndex`, and removed the deprecated waterfall fields (`CumulativeProb`, `DropRatio`, `IsSteepest`, `SteepestNote`, `formatSteepestNote`) from `internal/analyzer/breakdown.go`.
- Replaced waterfall unit and handler tests with quadrant geometry, collision-nudging, compounding-strip, takeaway, and numbered-badge assertions in `internal/web/review_test.go`, `internal/web/pick_test.go`, and `internal/analyzer/breakdown_test.go`.

## Deviations

### Task 1

Kept `CumulativeProb`, `DropRatio`, `IsSteepest`, and `SteepestNote` on `ChanceStep` and `ChanceBreakdown` temporarily because `internal/web/review.go` and `internal/web/review_test.go` still read them until Task 2 replaces `ChanceWaterfallView`.

### Task 2

Removed the deprecated waterfall fields (`CumulativeProb`, `DropRatio`, `IsSteepest`, `SteepestNote`, `formatSteepestNote`) from `internal/analyzer/breakdown.go` and `internal/analyzer/breakdown_test.go` as noted in Task 1's handoff notes.

## Open issues

None.

## Next-phase notes

### Task 1

Task 2 can remove `CumulativeProb`, `DropRatio`, `IsSteepest`, and `SteepestNote` (and `formatSteepestNote`) from `internal/analyzer/breakdown.go` once `ChanceWaterfallView` is replaced with `SlipQuadrantView`.

### Task 2

Phase 2 can reuse `newSlipQuadrantView`, `slip-quadrant-card`, and `leg-chance-bars` directly in `internal/web/slips.go` and `slip-panel` by building `ChanceBreakdown` from each surface's display-ordered legs (`Members` for `OPEN`, `LockedGames` for pre-kickoff `LOCKED`).

## Files touched

- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/review.go`
- `internal/web/review_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate changed: web/static/app.css, format reused, changed: internal/web/pick.go, lint reused, test 3.8s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
