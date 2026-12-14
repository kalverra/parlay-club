---
slug: live-chart-polish
run: 20261214-180613-live-chart-polish
outcome: done
generated: 2026-12-14T18:28:31Z
---

# Run summary: live-chart-polish

## Outcome

- Status: done
- Branch: live-chart-polish
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 21m26s
- Cost: $—
- Fresh input tokens: 1579844
- Cache read tokens: 8496419
- Cache write tokens: 0
- Output tokens: 125672

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 5970844 | $— |
| gemini-4-neon-medium | 4231091 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 14m29s | 68% |
| Gate checks | 30s | 2% |
| Review | 3m0s | 14% |
| Other | 3m28s | 16% |

## Phases

### Phase 1: Capture movement-event notes on live probability snapshots

Tasks:

- [x] Add a nullable `event_note TEXT` migration on `live_prob_snapshots`, extend `db.LiveProbSnapshot` and `db.LiveProbSeriesSample` in `internal/db/live_prob_snapshots.go`, populate concise play/settlement `EventNote` strings in `internal/refresh/live_snapshots.go` and `internal/sandbox/snapshots.go`, update `docs/reference/schema.md`, and add persistence and capture tests.

Phase totals: 1 checkpoints, 3m57s, $—, 2500520 input / 30790 output / 2282368 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add a nullable `event_note TEXT` migration on `live_prob_snapshots`, extend…

- Added nullable `event_note TEXT` column to `live_prob_snapshots` in `internal/db/migrations/0036_live_prob_event_note.sql` and updated `docs/reference/schema.md` (and schema version checks in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`).
- Extended `db.LiveProbSnapshot` and `db.LiveProbSeriesSample` in `internal/db/live_prob_snapshots.go` to persist and scan `EventNote` (storing blank values as SQL `NULL` and keeping existing 100 bps deduplication intact), with persistence tests in `internal/db/live_prob_snapshots_test.go`.
- Populated concise play and settlement `EventNote` strings (capped at 48 chars, with stale-repeat suppression) in `internal/refresh/live_snapshots.go`, with capture tests in `internal/refresh/live_snapshots_test.go`.
- Seeded realistic `EventNote` values on scripted stage curves in `internal/sandbox/snapshots.go` and verified them in `internal/sandbox/snapshots_test.go`.

### Phase 2: Smooth SVG curve geometry, annotations, and swing/settlement markers

Tasks:

- [x] Replace linear polyline formatting in `internal/progress/chart.go` with clamped monotone cubic `<path>` builders for the hero slip chart, leg overlays, and leg sparklines; add midpoint gridline geometry, `PreGameLabel`, labeled `ChartBreak` spans, spaced `ChartMarker` swing/settlement points, and `ChartScrubPoint` metadata (including `DeltaPct` and `EventNote`), with unit tests in `internal/progress/chart_test.go`.

Phase totals: 1 checkpoints, 2m23s, $—, 680884 input / 27003 output / 533697 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Replace linear polyline formatting in `internal/progress/chart.go` with clamped…

- Replaced polyline formatting in `internal/progress/chart.go` with Fritsch–Carlson monotone cubic `<path>` builders (`formatSmoothPath` and `formatSmoothArea`) clamped to `[minY, maxY]` for `SlipPathAuto`, `SlipAreaAuto`, `SlipPathFull`, `LegOverlay.PathFull`, and `LegSparkline.Path`.
- Extended `ProbPoint` with `EventNote`, `ChartBreak` with compact `Label` spans (e.g. `1p→4p`), and `SlipChart` with `MidAutoY`, `MidAutoLabel`, `PreGameLabel`, `IsLive`, `Markers`, and `ScrubPoints`.
- Added `buildChartMarkers` to emit `settled` markers for leg `CASHED`/`BUSTED` transitions and `swing` markers (`|Δprob| >= 0.05` with non-empty `EventNote`) throttled to `>= 18px` spacing and capped at 6 markers.
- Added `ChartScrubPoint` metadata (`X`, `AutoY`, `FullY`, `ProbPct`, `DeltaPct`, `ClockLabel`, `TimeLabel`, `EventNote`) with JSON tags on both `SlipChart` and `LegOverlay`.
- Updated and expanded `internal/progress/chart_test.go` covering path clamping on 2-point/step/extremum/flatline curves, break labels, midpoint and pre-game labels, marker spacing/capping, and scrub metadata.

### Phase 3: Polished hero SVG rendering, live pulse, and touch scrubbing with event readouts

Tasks:

- [x] Wire `SlipChart` geometry, slip-scoped `<linearGradient>` fills, inline reference labels, swing/settlement marker dots, reduced-motion-safe pulsing live end halo, and overlay legend in `internal/web/slips.go`, `web/templates/partials.html`, and `web/tailwind/input.css` (rebuilding `web/static/app.css`), and implement pointer/hover scrubbing in `web/static/app.js` displaying clock, hit chance, delta, and `EventNote` with coverage in `internal/web/slips_test.go` and `internal/web/static_test.go`.

Phase totals: 2 checkpoints, 14m37s, $—, 6753971 input / 64959 output / 5594906 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Wire `SlipChart` geometry, slip-scoped `<linearGradient>` fills, inline reference…

- Extended `SlipChartView`, `ChartMarkerView`, and `LegOverlayView` in `internal/web/slips.go` to pass `EventNote`, midpoint gridline geometry, `PreGameLabel` (with edge-aware Y placement), `IsLive`, markers, and serialized `ScrubPointsJSON` into templates.
- Updated `web/templates/partials.html` to render smooth `<path>` curves on the hero chart and leg sparklines, slip-scoped `<linearGradient id="slip-chart-grad-{{.SlipID}}">` fills, midpoint and `Pre XX%` reference labels, labeled window breaks, settlement/swing marker dots, reduced-motion-safe pulsing live end halo, overlay legend, and a reserved `[data-chart-readout]` line.
- Added `@keyframes slip-chart-pulse` and `.slip-chart-pulse` (with `prefers-reduced-motion: reduce`) to `web/tailwind/input.css` and regenerated `web/static/app.css`.
- Implemented pointer/touch and mouse-hover chart scrubbing plus overlay legend updates in `web/static/app.js`, and added coverage in `internal/web/slips_test.go` and `internal/web/static_test.go`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
