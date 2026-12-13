# Phase 3: Phase 3: Hero chart, leg sparklines, and overlay UI

## Done

### Task 4: Wire `LiveProbSnapshotsForSlip` and `progress.BuildSlipChart` into…

- Wired `LiveProbSnapshotsForSlip`, `progress.BuildSlipChart`, and `progress.BuildLegSparkline` into `buildSlipPage` and `legViews` in `internal/web/slips.go`, covering live, settled, panel, and public share views.
- Added `SlipChartView`, `LegOverlayView`, and `LegSparklineView` using semantic theme stroke classes (`text-positive-ink`, `text-danger-ink`, `text-ink-muted`).
- Rendered the inline `320x112` SVG hero chart (`data-slip-chart`, `data-chart-mode="auto"`, `data-chart-mode="overlay"`, `data-overlay-leg`), scrollable leg toggle chips, and `56x18` per-leg sparkline buttons in `web/templates/partials.html` (and regenerated `web/static/app.css`).
- Added `TestSlipLiveChartAndSparklines` in `internal/web/slips_test.go` covering live slips, settled slips, legacy slips without snapshots, and public share pages.

### Task 5: Add tap-to-overlay toggle handling and `htmx:afterSwap` selection persistence in…

- Added tap-to-overlay leg toggle handling (`[data-chart-toggle-leg][data-chart-slip]`) and `htmx:afterSwap` selection persistence (`activeSlipChartOverlays`) in `web/static/app.js`, updating SVG `auto`/`overlay` groups, `data-chart-ymax`, and chip/sparkline `aria-pressed` styles.
- Added `SeedStageSnapshots` in `internal/sandbox/snapshots.go`, `DeleteLiveProbSnapshotsForSlip` in `internal/db/live_prob_snapshots.go`, `live_prob_snapshots` cleanup in `internal/sandbox/reset.go`, and stage wiring in `cmd/server/sandbox.go` so `EarlyLoss`, `AllClear`, and `SundayComplete` stages render multi-point curves and sparklines.
- Added `TestSeedStageSnapshots` in `internal/sandbox/snapshots_test.go` covering `Morning`, `EarlyLoss`, `AllClear`, window breaks, and `sandbox.Clear`.
- Documented the live hit chance chart and leg sparklines in `docs/concepts/slips.md` (`good-vibes docs lint` passed with 0 errors).

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 5

- Also added `DeleteLiveProbSnapshotsForSlip` in `internal/db/live_prob_snapshots.go` and called `sandbox.SeedStageSnapshots` after `applyPlan` in `cmd/server/sandbox.go` so stage resets replace the single `RunOnce` point with a chronological multi-stage curve that matches scripted manual grades.

## Open issues

None.

## Next-phase notes

### Task 4

- Chart overlay toggle buttons use `data-chart-toggle-leg="<legID>"` (or `""` for `Slip only`) and `data-chart-slip="<slipID>"`, while the chart container uses `data-slip-chart="<slipID>"`, `data-auto-max="<pct>"`, `data-chart-ymax`, `data-chart-mode="auto"`, `data-chart-mode="overlay"`, and `data-overlay-leg="<legID>"`.
- All 4 call sites of `leg-live-progress-block` (including settled share legs) now pass `LegID` and `SlipID` so sparklines toggle their parent slip's chart.

## Files touched

- `cmd/server/sandbox.go`
- `docs/concepts/slips.md`
- `internal/db/live_prob_snapshots.go`
- `internal/sandbox/reset.go`
- `internal/sandbox/snapshots.go`
- `internal/sandbox/snapshots_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, phase-3-review-2
- Verify: verify passed: gv-fix 100ms, generate reused, format reused, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
