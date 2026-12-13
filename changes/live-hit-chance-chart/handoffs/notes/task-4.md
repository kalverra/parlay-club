## Done

- Wired `LiveProbSnapshotsForSlip`, `progress.BuildSlipChart`, and `progress.BuildLegSparkline` into `buildSlipPage` and `legViews` in `internal/web/slips.go`, covering live, settled, panel, and public share views.
- Added `SlipChartView`, `LegOverlayView`, and `LegSparklineView` using semantic theme stroke classes (`text-positive-ink`, `text-danger-ink`, `text-ink-muted`).
- Rendered the inline `320x112` SVG hero chart (`data-slip-chart`, `data-chart-mode="auto"`, `data-chart-mode="overlay"`, `data-overlay-leg`), scrollable leg toggle chips, and `56x18` per-leg sparkline buttons in `web/templates/partials.html` (and regenerated `web/static/app.css`).
- Added `TestSlipLiveChartAndSparklines` in `internal/web/slips_test.go` covering live slips, settled slips, legacy slips without snapshots, and public share pages.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Chart overlay toggle buttons use `data-chart-toggle-leg="<legID>"` (or `""` for `Slip only`) and `data-chart-slip="<slipID>"`, while the chart container uses `data-slip-chart="<slipID>"`, `data-auto-max="<pct>"`, `data-chart-ymax`, `data-chart-mode="auto"`, `data-chart-mode="overlay"`, and `data-overlay-leg="<legID>"`.
- All 4 call sites of `leg-live-progress-block` (including settled share legs) now pass `LegID` and `SlipID` so sparklines toggle their parent slip's chart.

## Commit

feat(web): render live hit chance chart and leg sparklines

Exposes recorded hit-chance progression in the slip hero and leg rows so viewers can track how a parlay and its legs moved over the slate. Keeps the chart omitted when fewer than two snapshots exist so pre-kickoff and legacy slips stay uncluttered.
