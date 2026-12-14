# Phase 2: Phase 2: Smooth SVG curve geometry, annotations, and swing/settlement markers

## Done

### Task 2: Replace linear polyline formatting in `internal/progress/chart.go` with clamped…

- Replaced polyline formatting in `internal/progress/chart.go` with Fritsch–Carlson monotone cubic `<path>` builders (`formatSmoothPath` and `formatSmoothArea`) clamped to `[minY, maxY]` for `SlipPathAuto`, `SlipAreaAuto`, `SlipPathFull`, `LegOverlay.PathFull`, and `LegSparkline.Path`.
- Extended `ProbPoint` with `EventNote`, `ChartBreak` with compact `Label` spans (e.g. `1p→4p`), and `SlipChart` with `MidAutoY`, `MidAutoLabel`, `PreGameLabel`, `IsLive`, `Markers`, and `ScrubPoints`.
- Added `buildChartMarkers` to emit `settled` markers for leg `CASHED`/`BUSTED` transitions and `swing` markers (`|Δprob| >= 0.05` with non-empty `EventNote`) throttled to `>= 18px` spacing and capped at 6 markers.
- Added `ChartScrubPoint` metadata (`X`, `AutoY`, `FullY`, `ProbPct`, `DeltaPct`, `ClockLabel`, `TimeLabel`, `EventNote`) with JSON tags on both `SlipChart` and `LegOverlay`.
- Updated and expanded `internal/progress/chart_test.go` covering path clamping on 2-point/step/extremum/flatline curves, break labels, midpoint and pre-game labels, marker spacing/capping, and scrub metadata.

## Deviations

None.

## Open issues

### Task 2

- `web/templates/partials.html` still renders `<polyline points="...">` and `<polygon points="...">` for `SlipPathAuto`, `SlipAreaAuto`, `SlipPathFull`, `LegOverlay.PathFull`, and `LegSparkline.Path` until Phase 3 switches them to `<path d="...">`.

## Next-phase notes

### Task 2

- `internal/web/slips.go` (`buildSlipLiveChartData`) should copy `snap.EventNote` onto `progress.ProbPoint.EventNote` and map `MidAutoY`, `MidAutoLabel`, `PreGameLabel`, `IsLive`, `Markers`, `ScrubPoints`, and `LegOverlay.ScrubPoints` into `SlipChartView` / `LegOverlayView`.
- `ChartMarker.Tone` uses `progress` tone constants (`on_track`, `won`, `trailing`, `lost`), which map directly through `progressStrokeClass`.

## Files touched

- `internal/progress/chart.go`
- `internal/progress/chart_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: generate 500ms, format 5.1s, lint reused, changed: internal/progress/chart.go, internal/progress/chart_test.go, test reused; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
