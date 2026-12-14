# Design: Live hit chance chart polish and scrubbing

## Key decisions

- **Approach:** Keep server-rendered inline SVG in `internal/progress/chart.go` and upgrade it from linear `<polyline>`
  segments to Fritsch–Carlson monotone cubic Bézier `<path>` strings with strict `[slipChartTopY, slipChartBottomY]`
  clamping, vertical `<linearGradient>` fills, inline reference annotations, and movement-event markers. Persist a short
  nullable `event_note` on `live_prob_snapshots` derived from existing `progress.NotablePlaysForLegs` matches and leg
  settlement transitions during live snapshot capture. Layer a small vanilla-JS pointer/touch scrubber in
  `web/static/app.js` reading compact point metadata emitted on the chart element so tapping a marker or dragging along
  the curve shows what moved the hit chance. Ruled out third-party JS charting libraries and separate event tables to
  keep storage compact and 25-second HTMX swaps flicker-free.
- **Touches:** `internal/db/migrations` (new nullable `event_note` column on `live_prob_snapshots`),
  `internal/db/live_prob_snapshots.go`, `internal/refresh/live_snapshots.go`, `internal/sandbox/snapshots.go`,
  `internal/progress/chart.go`, `internal/web/slips.go`, `web/templates/partials.html`, `web/tailwind/input.css` (and
  rebuilt `web/static/app.css`), `web/static/app.js`, and `docs/reference/schema.md`. SSE cadence and probability math
  do not change.
- **Done when:** A live, settled, or shared slip chart renders smooth non-overshooting curves with a fading gradient
  fill, midpoint gridline, inline `Pre XX%` baseline label, labeled window breaks, movement-event and settlement markers
  on the curve, a gently pulsing live end dot (static when final), and responsive touch/hover scrubbing that displays
  clock, hit chance, delta, and the movement-causing event note cleanly at 375px phone width.

## Context

`internal/progress/chart.go` builds pure-Go SVG geometry (`SlipChart`, `LegOverlay`, `LegSparkline`) in a `320×112`
viewBox (`56×18` for sparklines) from `db.LiveProbSnapshot` rows loaded in `internal/web/slips.go`
(`buildSlipChartData`, `slipChartView`). `internal/refresh/live_snapshots.go` writes snapshots during free ESPN live
ticks and grading transitions with `boxByGame` already in memory, and `internal/progress/plays.go`
(`NotablePlaysForLegs`) already classifies box-score plays (TDs, turnovers, big yardage gains) by leg impact and
sentiment. `web/templates/partials.html` renders the hero chart inside `[data-slip-chart]` with two `<g>` layers
(`data-chart-mode="auto"` and `data-chart-mode="overlay"`). `web/static/app.js` tracks the active leg overlay per slip
in `activeSlipChartOverlays` and reapplies it on `htmx:afterSwap`.

Key invariants to preserve:

- Every chart color uses semantic CSS tokens (`currentColor` via `progressStrokeClass` and `text-ink-subtle` /
  `text-line-strong`) so all site themes work without hardcoded hex values.
- Multiple slips can render on the same page (e.g., live view or share previews), so `<linearGradient>` IDs must be
  scoped by slip ID (e.g., `slip-chart-grad-{{.SlipID}}`) to avoid SVG `url(#...)` collisions.
- `SlipChart.Show` stays `false` when fewer than 2 slip snapshots exist, and legacy snapshots with empty `event_note`
  must still render cleanly with no missing labels or broken markers.

## Approach

### Geometry and event-note data flow

```mermaid
flowchart LR
  Box["espn.BoxScore plays + leg state"] --> Note["EventNote builder (NEW)<br/>NotablePlaysForLegs + settlements"]
  Note --> DB[("live_prob_snapshots<br/>+ event_note TEXT (NEW)")]
  DB --> Build["progress.BuildSlipChart"]
  Build --> Paths["Monotone cubic SVG paths<br/>SlipPathAuto · SlipAreaAuto · SlipPathFull"]
  Build --> Refs["Annotations<br/>MidAutoY/Label · PreGameLabel · Break labels"]
  Build --> Marks["ChartMarker[]<br/>settlements & major swing dots"]
  Build --> Scrub["ScrubPoint[]<br/>x · y · prob · delta · clock · event"]
  Paths --> View["web.SlipChartView"]
  Refs --> View
  Marks --> View
  Scrub --> View
  View --> Tpl["partials.html<br/>inline SVG + data-chart-points"]
  Tpl --> JS["app.js<br/>pointer scrub + event readout"]
```

### 1. Movement-event capture (`internal/db`, `internal/refresh`, `internal/sandbox`)

- **Schema:** Add a nullable `event_note TEXT` column to `live_prob_snapshots` (next sequential migration), keeping the
  existing 100 bps deduplication rule untouched so row counts do not grow.
- **Per-leg `EventNote` (`internal/refresh/live_snapshots.go`):** When building `db.LiveProbSeriesSample` for a leg:
  1. Terminal transition takes priority (`"Cashed"`, `"Busted"`, `"Pushed"`, `"Void"`).
  2. Otherwise, check `progress.NotablePlaysForLegs(box, []db.Leg{leg})` for the latest play matching that leg and
     format a concise note (capped at ~48 chars, e.g. `"BUF TD"`, `"INT · hurts KC -3.5"`, `"+24 yds"`).
  3. If no notable play matched, fall back to a compact score or stat snapshot (`lp.StatLabel`, e.g. `"BUF 21-17"`) only
     when the leg moved meaningfully, or leave empty.
- **Combined slip `EventNote`:** On the slip-level sample (`LegID == nil`), pick the counting leg with the largest
  movement or newly settled state on that tick and combine its short label with its cause (e.g. `"KC -3.5 cashed"`,
  `"BUF TD · BUF -3.5"`, `"Kelce +24 yds"`).
- **Sandbox seeding (`internal/sandbox/snapshots.go`):** Populate realistic `EventNote` strings on scripted stage curves
  so local sandbox previews exercise event markers and scrub readouts.

### 2. Pure-Go monotone cubic smoothing and markers (`internal/progress/chart.go`)

Replace `formatPoints` polylines with `formatSmoothPath(coords []chartCoord, minY, maxY float64) string` and
`formatSmoothArea(coords []chartCoord, bottomY, minY, maxY float64) string`:

- For 2 points, emit a straight `M x0,y0 L x1,y1` segment.
- For 3+ points, compute Fritsch–Carlson monotone tangents so curves never overshoot local extrema (a 0% bust or 100%
  cash never dips below the X-axis or above the top padding). Clamp every control point Y to `[minY, maxY]` as a second
  guardrail.
- Apply the same helper to `LegOverlay.PathFull` and `LegSparkline.Path` so sparklines match the hero chart visually.

Extend `ProbPoint`, `SlipChart`, and `ChartBreak` in `internal/progress/chart.go`:

- `ProbPoint` adds `EventNote string`.
- `ChartBreak` adds `Label string` formatted from the two timestamps straddling the gap (e.g., `1p→4p`).
- `SlipChart` adds `MidAutoY float64`, `MidAutoLabel string` (e.g., `25%` when `AutoMaxPct == 50`),
  `PreGameLabel string` (e.g., `Pre 14%`), `IsLive bool`, `Markers []ChartMarker`, and `ScrubPoints []ChartScrubPoint`.
- `ChartMarker` (`X`, `AutoY`, `FullY`, `Tone`, `Kind`, `Label`, `DeltaLabel`) includes:
  - Every leg-settlement event (`Kind: "settled"` for first `StateCashed` or `StateBusted` snapshot, rendered as a
    ringed dot).
  - Major probability swings on the slip curve (`Kind: "swing"` when `|Δprob| >= 0.05` and `EventNote != ""`), throttled
    by minimum horizontal spacing (~18px in the 320px viewBox, prioritizing largest `|Δprob|` and capping at 6 markers)
    so dots never overlap at phone width.
- `ChartScrubPoint` stores `X`, `AutoY`, `FullY`, `ProbPct`, `DeltaPct` (e.g., `+9%` / `-6%` vs previous point),
  `ClockLabel`, `TimeLabel`, and `EventNote`, plus matching per-leg scrub points on `LegOverlay` so scrubbing shows
  movement causes in both slip-only and overlay modes.

### 3. Template styling and pulsing live dot (`web/templates/partials.html`, `web/tailwind/input.css`)

- Add `<defs><linearGradient id="slip-chart-grad-{{.SlipID}}" x1="0" y1="0" x2="0" y2="1">` fading `currentColor` from
  `0.22` stop-opacity at `0%` to `0` at `100%`.
- Render a faint midpoint `<line>` (`opacity-35`) with a tiny right-aligned `<text>` label, and an inline `Pre XX%`
  `<text>` tag anchored at the left end of the dashed pre-game baseline (nudged above or below the line when near the
  top edge).
- Render `<circle>` markers on the slip curve (larger ringed dots for settlements, compact solid dots for swings,
  colored green for upward moves and red for downward moves) and a second pulsing outer halo `<circle>` on the live
  endpoint (`@keyframes` in `web/tailwind/input.css`, respecting `prefers-reduced-motion: reduce`) when `IsLive` is
  true.
- In overlay mode (`data-chart-mode="overlay"`), omit the slip area fill and show a compact inline legend row in the
  chart header (`Slip 18%` solid swatch vs `<Leg> 74%` dashed swatch) updated by `applySlipChartOverlay`.

### 4. Touch and hover scrubbing with event readout (`web/static/app.js`)

```mermaid
sequenceDiagram
  participant User as Pointer / Touch
  participant SVG as [data-slip-chart] SVG
  participant JS as app.js scrubber
  User->>SVG: pointerdown / pointermove (or tap marker)
  JS->>SVG: map clientX to 0..320 viewBox X
  JS->>JS: binary search nearest ScrubPoint
  JS->>SVG: move crosshair line + highlight circle
  JS->>SVG: update [data-chart-readout] (clock · chance · delta · event)
  User->>SVG: pointerup / pointerleave / htmx:afterSwap
  JS->>SVG: hide crosshair & restore default header
```

- Serialize `ScrubPoints` as a compact JSON attribute `data-chart-points` on `[data-slip-chart]` (and per-leg scrub
  points on each `[data-overlay-leg]` element).
- Use `pointerdown`, `pointermove`, `pointerup`, and `pointercancel` on the SVG with `touch-action: pan-y` so vertical
  page scrolling still works naturally on phones while horizontal dragging scrubs the chart.
- Display the readout in a reserved compact line above or below the SVG (e.g., `Q3 8:42 · 28% (+9%) · BUF TD`) so
  scrubbing never causes layout shift, and fall back cleanly to `Q3 8:42 · 28%` when `EventNote` is empty.

## Verification

- Standard suite:
  `go test ./internal/db/... ./internal/refresh/... ./internal/progress/... ./internal/sandbox/... ./internal/web/...`,
  `npm run build:css`, and `golangci-lint run`.
- **Event note capture:** Unit tests in `internal/refresh/live_snapshots_test.go` and `internal/db` verify `event_note`
  migrates cleanly, captures notable-play and leg-settlement notes on meaningful swings, and stays empty/graceful when
  box-score plays are absent.
- **Curve clamping & markers:** Unit tests in `internal/progress/chart_test.go` verify 2-point, 3-point, sharp step, and
  flatline series stay within `[slipChartTopY, slipChartBottomY]`, `ChartBreak.Label` formats time spans, and
  `ChartMarker` prioritizes settlements + largest swings while enforcing horizontal spacing.
- **Unique gradient IDs:** Handler tests verify two live slips on the same page emit distinct `slip-chart-grad-<id>` IDs
  and valid `url(#...)` references.
- **Sandbox visual and touch check:** Run the local sandbox across live and settled stages at 375px phone width and
  desktop width; confirm smooth curves, gradient fade, pulsing live dot (static on settled), swing and settlement dots,
  touch scrubbing displaying clock + chance + event note without blocking vertical scroll, and clean survival across a
  25-second HTMX swap.

## Risks

- **Noisy or repetitive event notes:** If the same latest play repeats across consecutive ticks while a game clock ticks
  down, the same `event_note` could attach to multiple points. Mitigate by preferring a play whose clock/ID changed
  since the previous snapshot and leaving `event_note` empty on pure clock-decay ticks.
- **Marker clutter on volatile games:** Many swings in one game could crowd a 320px SVG. Mitigate by requiring
  `|Δprob| >= 0.05` for non-settlement markers, enforcing minimum 18px horizontal spacing, and capping at 6 markers.
- **SVG text clipping or touch scroll interference on mobile:** Mitigate by flipping `Pre XX%` placement above/below the
  baseline near chart edges, reserving a fixed-height readout line, and setting `touch-action: pan-y` on the SVG.

## TODO

### Phase 1: Capture movement-event notes on live probability snapshots

Complexity: medium (adds nullable `event_note` migration and coordinates `progress.NotablePlaysForLegs` plus
leg-settlement detection across `internal/db/live_prob_snapshots.go`, `internal/refresh/live_snapshots.go`, and
`internal/sandbox/snapshots.go`)

Risk: medium (adds a column to `live_prob_snapshots` on the live refresh path; mitigated by nullable storage, unchanged
100 bps deduplication, and unit/migration tests)

- [x] Add a nullable `event_note TEXT` migration on `live_prob_snapshots`, extend `db.LiveProbSnapshot` and
      `db.LiveProbSeriesSample` in `internal/db/live_prob_snapshots.go`, populate concise play/settlement `EventNote`
      strings in `internal/refresh/live_snapshots.go` and `internal/sandbox/snapshots.go`, update
      `docs/reference/schema.md`, and add persistence and capture tests.

### Phase 2: Smooth SVG curve geometry, annotations, and swing/settlement markers

Complexity: medium (Fritsch–Carlson monotone cubic spline math with Y-clamping, break labels, spaced swing/settlement
marker selection, and scrub point metadata across dual scales in `internal/progress/chart.go`)

Risk: low (pure-Go geometry in `internal/progress` with deterministic unit tests covering clamping, endpoints, marker
throttling, and multi-window breaks)

- [x] Replace linear polyline formatting in `internal/progress/chart.go` with clamped monotone cubic `<path>` builders
      for the hero slip chart, leg overlays, and leg sparklines; add midpoint gridline geometry, `PreGameLabel`, labeled
      `ChartBreak` spans, spaced `ChartMarker` swing/settlement points, and `ChartScrubPoint` metadata (including
      `DeltaPct` and `EventNote`), with unit tests in `internal/progress/chart_test.go`.

### Phase 3: Polished hero SVG rendering, live pulse, and touch scrubbing with event readouts

Complexity: medium (wires new `SlipChart` fields into `internal/web/slips.go`, `web/templates/partials.html`,
`web/tailwind/input.css`, and pointer/touch scrubbing with event readouts across periodic HTMX swaps in
`web/static/app.js`)

Risk: medium (modifies shared live, settled, and public share templates plus client-side pointer DOM handling; Go
handler and static tests cover markup/hooks while touch ergonomics need manual sandbox verification)

- [x] Wire `SlipChart` geometry, slip-scoped `<linearGradient>` fills, inline reference labels, swing/settlement marker
      dots, reduced-motion-safe pulsing live end halo, and overlay legend in `internal/web/slips.go`,
      `web/templates/partials.html`, and `web/tailwind/input.css` (rebuilding `web/static/app.css`), and implement
      pointer/hover scrubbing in `web/static/app.js` displaying clock, hit chance, delta, and `EventNote` with coverage
      in `internal/web/slips_test.go` and `internal/web/static_test.go`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
