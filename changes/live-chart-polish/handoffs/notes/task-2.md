# Task 2

## Done

- Replaced polyline formatting in `internal/progress/chart.go` with Fritsch–Carlson monotone cubic `<path>` builders (`formatSmoothPath` and `formatSmoothArea`) clamped to `[minY, maxY]` for `SlipPathAuto`, `SlipAreaAuto`, `SlipPathFull`, `LegOverlay.PathFull`, and `LegSparkline.Path`.
- Extended `ProbPoint` with `EventNote`, `ChartBreak` with compact `Label` spans (e.g. `1p→4p`), and `SlipChart` with `MidAutoY`, `MidAutoLabel`, `PreGameLabel`, `IsLive`, `Markers`, and `ScrubPoints`.
- Added `buildChartMarkers` to emit `settled` markers for leg `CASHED`/`BUSTED` transitions and `swing` markers (`|Δprob| >= 0.05` with non-empty `EventNote`) throttled to `>= 18px` spacing and capped at 6 markers.
- Added `ChartScrubPoint` metadata (`X`, `AutoY`, `FullY`, `ProbPct`, `DeltaPct`, `ClockLabel`, `TimeLabel`, `EventNote`) with JSON tags on both `SlipChart` and `LegOverlay`.
- Updated and expanded `internal/progress/chart_test.go` covering path clamping on 2-point/step/extremum/flatline curves, break labels, midpoint and pre-game labels, marker spacing/capping, and scrub metadata.

## Deviations

None.

## Open issues

- `web/templates/partials.html` still renders `<polyline points="...">` and `<polygon points="...">` for `SlipPathAuto`, `SlipAreaAuto`, `SlipPathFull`, `LegOverlay.PathFull`, and `LegSparkline.Path` until Phase 3 switches them to `<path d="...">`.

## Next-phase notes

- `internal/web/slips.go` (`buildSlipLiveChartData`) should copy `snap.EventNote` onto `progress.ProbPoint.EventNote` and map `MidAutoY`, `MidAutoLabel`, `PreGameLabel`, `IsLive`, `Markers`, `ScrubPoints`, and `LegOverlay.ScrubPoints` into `SlipChartView` / `LegOverlayView`.
- `ChartMarker.Tone` uses `progress` tone constants (`on_track`, `won`, `trailing`, `lost`), which map directly through `progressStrokeClass`.

## Commit

feat(progress): add smooth chart paths, markers, and scrub data

Upgrade live slip and leg chart geometry from linear polylines to non-overshooting monotone cubic curves with inline reference metadata. Capturing swing/settlement markers and scrub points in Go keeps SVG rendering and 25-second HTMX swaps deterministic and lightweight.
