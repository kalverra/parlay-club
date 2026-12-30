## Done

- Added `Sparkline []float64` to `UsageTile` in `internal/research/player.go`, populated from the last five chronological cached `nflverse_player_weeks` rows for each position-tailored usage metric, with opponent and unknown tiles left nil.
- Added normalized SVG polyline helpers in `internal/web/research.go`: `sparklinePoints` produces compact 48x16 coordinates for non-flat series with at least two points, and `CorrelatedOverlayView` / `CorrelatedOverlayDotView` map each `CorrelatedStat` to 0-100 coordinates at the game-log bar centers with dots and raw display values.
- Added unit tests for chronological L5 slicing, short/missing/flat series, missing weekly values, and the player view mapping (`internal/research/player_test.go`, `internal/web/player_visual_mapping_test.go`), and updated the existing usage tile expectation for the new field.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `UsageTileView.SparklinePoints` is empty when the series is missing, shorter than two points, or flat; templates should guard with `{{if .SparklinePoints}}` before rendering the 48x16 SVG.
- `CorrelatedStatView.Overlay` is nil when fewer than two aligned values exist or the values are flat. Present values in `Overlay.Dots` carry `X`, `Y`, and `Display`, while `Overlay.Points` uses the same 0-100 space centered over each game-log bar.
- Sparkline values keep nflverse raw units (percentage fields are fractions like `0.80`); normalization is scale-independent.

## Commit

feat(research): add usage sparkline points

Usage tiles need a compact trend line and correlated stats need aligned overlay coordinates before the chart redesign can draw them server-side. Both are derived from already-cached nflverse weeks with no extra sync.
