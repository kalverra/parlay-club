## Done

- Added tap-to-overlay leg toggle handling (`[data-chart-toggle-leg][data-chart-slip]`) and `htmx:afterSwap` selection persistence (`activeSlipChartOverlays`) in `web/static/app.js`, updating SVG `auto`/`overlay` groups, `data-chart-ymax`, and chip/sparkline `aria-pressed` styles.
- Added `SeedStageSnapshots` in `internal/sandbox/snapshots.go`, `DeleteLiveProbSnapshotsForSlip` in `internal/db/live_prob_snapshots.go`, `live_prob_snapshots` cleanup in `internal/sandbox/reset.go`, and stage wiring in `cmd/server/sandbox.go` so `EarlyLoss`, `AllClear`, and `SundayComplete` stages render multi-point curves and sparklines.
- Added `TestSeedStageSnapshots` in `internal/sandbox/snapshots_test.go` covering `Morning`, `EarlyLoss`, `AllClear`, window breaks, and `sandbox.Clear`.
- Documented the live hit chance chart and leg sparklines in `docs/concepts/slips.md` (`good-vibes docs lint` passed with 0 errors).

## Deviations

- Also added `DeleteLiveProbSnapshotsForSlip` in `internal/db/live_prob_snapshots.go` and called `sandbox.SeedStageSnapshots` after `applyPlan` in `cmd/server/sandbox.go` so stage resets replace the single `RunOnce` point with a chronological multi-stage curve that matches scripted manual grades.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(live): wire chart overlay toggles and sandbox curves

Leg overlay comparisons must survive 25-second HTMX live swaps without snapping back to slip-only mode, and local Sunday sandbox stages need multi-point snapshot histories to exercise the chart and sparklines. Documenting the behavior in the slips concept doc keeps the living reference aligned with the UI.
