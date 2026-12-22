---
slug: record-book-charts
run: 20261222-181219-record-book-charts
outcome: done
generated: 2026-12-22T18:40:20Z
---

# Run summary: record-book-charts

## Outcome

- Status: done
- Branch: record-book-charts
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 15m59s
- Cost: $—
- Fresh input tokens: 1124629
- Cache read tokens: 8756445
- Cache write tokens: 0
- Output tokens: 126522

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 6299255 | $— |
| gemini-4-neon-medium | 3708341 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 10m49s | 68% |
| Gate checks | 55s | 6% |
| Review | 3m8s | 20% |
| Other | 1m8s | 7% |

## Phases

### Phase 1: Pure-Go Record Book SVG builders and Co-Op charts

Tasks:

- [x] Expose `ParlayScore` and `UnitsPL` on `record.SlipEntry` in `internal/record/service.go` and implement `BuildUnitsCurve`, `BuildProcessMatrix`, and `BuildSkillChalkScatter` in `internal/record/charts.go` with unit tests covering scaling, zero/break-even baselines, overlap offsets, and `< 2` point suppression.
- [x] Map the three Co-Op charts into `RecordPage` in `internal/web/record.go` and render them as responsive inline SVGs in `web/templates/record.html` using semantic theme tokens, with handler tests verifying populated and low-sample seasons.

Phase totals: 2 checkpoints, 4m1s, $—, 2427999 input / 37465 output / 2217315 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Expose `ParlayScore` and `UnitsPL` on `record.SlipEntry` in…

- Added `ParlayScore int` and `UnitsPL float64` to `record.SlipEntry` in `internal/record/service.go`, populated from `grades.SlipSummaries[slipID].ParlayScore` and the existing `slipUnitsPL` helper.
- Added `ChartPoint`, `CurveChart`, `MatrixChart`, and `ScatterChart` types plus pure builders `BuildUnitsCurve`, `BuildProcessMatrix`, and `BuildSkillChalkScatter` in `internal/record/charts.go`.
- Reused Fritsch-Carlson monotone cubic Bezier smoothing (`formatSmoothPath`/`formatSmoothArea`) matching `internal/progress/chart.go`, with deterministic quadrant overlap offsets for the 2×2 matrix and label collision offsets for the Skill vs. Chalk scatter.
- Added unit tests in `internal/record/charts_test.go` covering `< 2` point suppression, chronological accumulation, zero/break-even baselines, letter-midpoint fallback, overlap offsets, label spacing, and `Service.LoadSeason` exposing `UnitsPL` and `ParlayScore`.

### Task 2: Map the three Co-Op charts into `RecordPage` in `internal/web/record.go` and render…

- Added `RecordChartPointView`, `RecordCurveChartView`, `RecordMatrixChartView`, and `RecordScatterChartView` in `internal/web/record.go` and wired `UnitsCurveChart`, `ProcessMatrixChart`, and `SkillChalkChart` into `RecordPage` via `record.BuildUnitsCurve`, `record.BuildProcessMatrix`, and `record.BuildSkillChalkScatter`.
- Mapped point tone strings to semantic Tailwind SVG classes (`fill-positive`, `fill-danger`, `fill-warning`, `fill-accent`, `fill-ink-muted` with `stroke-surface`) and precomputed `LabelX`/`LabelY` coordinates for template rendering.
- Rendered the three responsive inline `<svg>` cards in `web/templates/record.html` with `data-record-chart`, `data-chart-point`, `data-title`, `data-subtitle`, `data-href`, invisible `r="12"` touch hit circles, keyboard-focusable `<g role="button" tabindex="0">` targets, and `<div data-chart-popover hidden>` slots.
- Added `TestRecordBookCoOpChartsPopulatedAndLowSample` in `internal/web/record_test.go` covering a populated 2025 season (all three charts rendered with drill-down `data-href` values) and a low-sample 2024 season (all three charts hidden cleanly).
- Regenerated `web/static/app.css` via `good-vibes verify generate`.

### Phase 2: Versus, Pick-Em, and Member Detail SVG trend charts

Tasks:

- [x] Add `BuildVersusTrend`, `BuildPickEmTrend`, and `BuildMemberTrend` (Co-Op, Versus, and Pick-Em) in `internal/record/charts.go` with unit tests verifying totals parity, 50%/zero reference lines, and `< 2` point suppression.
- [x] Wire the Versus, Pick-Em, and Member trend charts into `internal/web/record.go`, `web/templates/record.html`, and `web/templates/record_member.html`, verifying mode isolation and drill-down links in `internal/web/record_test.go`.

Phase totals: 2 checkpoints, 4m8s, $—, 1993189 input / 39076 output / 1694233 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `BuildVersusTrend`, `BuildPickEmTrend`, and `BuildMemberTrend` (Co-Op, Versus, and…

- Added `BuildVersusTrend` in `internal/record/charts.go` to plot cumulative Club-vs-House score (`+1` when at least one member cashes, `-1` when The House wins, `0` on push) with a dashed zero baseline, chronological ordering, semantic tones, winner/casher tooltips, and `/slips/{id}` drill-down links.
- Added `BuildPickEmTrend` in `internal/record/charts.go` to plot weekly group Win % across a fixed `0%`–`100%` domain with a dashed `50%` reference line, chronological ordering, top picker tooltips, and `< 2` graded-week suppression.
- Added `MemberTrendInput` and `BuildMemberTrend` in `internal/record/charts.go` supporting Co-Op (`"parlays"`, cumulative flat-unit P/L across decided legs), Versus (`"versus"`, cumulative flat-unit P/L via `parlay.Units(versusRowResult(m.Status), m.CombinedDecimal)`), and Pick-Em (`"pickem"`, weekly Win % with a `50%` reference line), enforcing strict mode isolation.
- Extracted shared `paddedZeroDomain` and `buildCurveChart` helpers in `internal/record/charts.go` and reused them in `BuildUnitsCurve` alongside the new trend builders.
- Added unit tests in `internal/record/charts_test.go` covering `< 2` point suppression, chronological ordering, zero/50% reference lines, totals parity, mode isolation, tones, tooltips, and drill-down links.

### Task 4: Wire the Versus, Pick-Em, and Member trend charts into `internal/web/record.go`…

- Added `VersusTrendChart` and `PickEmTrendChart` to `RecordPage`, `TrendChart` to `RecordMemberPage`, and `ZeroLabel` to `RecordCurveChartView` in `internal/web/record.go`, wiring `record.BuildVersusTrend`, `record.BuildPickEmTrend`, and `record.BuildMemberTrend` (Co-Op, Versus, and Pick-Em).
- Rendered responsive inline SVG trend charts in `web/templates/record.html` (`versus-trend`, `pickem-trend`) and `web/templates/record_member.html` (`member-coop-trend`, `member-versus-trend`, `member-pickem-trend`) using semantic theme tokens, `data-chart-point` metadata, and `[data-chart-popover]` slots.
- Expanded `internal/web/record_test.go` to verify populated rendering, mode isolation, `/slips/{id}` drill-down links, and `50%` reference labels for Versus, Pick-Em, and all three Member Detail modes, and added `TestRecordBookModeAndMemberTrendChartsLowSample` for 1-point suppression.
- Scoped two existing newest-first ordering assertions in `internal/web/record_test.go` to their list containers so the chronological chart SVG rendered above the lists does not shadow them.

### Phase 3: Touch-and-hover SVG inspection and documentation

Tasks:

- [x] Add delegated `[data-record-chart]` tap/focus/hover popover handling in `web/static/app.js` and responsive SVG focus/halo styles in `web/static/app.css` (running `go generate ./...` as needed) so every chart point inspects cleanly at 375 px and desktop widths.
- [x] Update `docs/concepts/record-book.md` to document the Co-Op, Versus, Pick-Em, and member detail SVG charts, their minimum-point thresholds, and point inspection behavior.

Phase totals: 3 checkpoints, 7m21s, $—, 5324609 input / 45914 output / 4744125 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add delegated `[data-record-chart]` tap/focus/hover popover handling in…

- Added one delegated `[data-record-chart]` point inspector in `web/static/app.js` (before the client-timing block) supporting tap/click pinning, `Enter`/`Space` keyboard toggle, `focusin`/`focusout`, fine-pointer `pointerenter`/`pointerleave` preview, outside click and `Escape` dismissal, `htmx:beforeSwap` cleanup, and `resize` repositioning.
- Popover renders `data-title`, `data-subtitle`, and a safe same-origin (`/...`) `View →` link using DOM nodes (`textContent`), clamped inside the chart card bounds for 375 px phone and desktop widths.
- Added responsive SVG sizing, `.is-active` / `:focus-visible` halo ring styles using semantic `--accent` tokens, popover wrapping, and `prefers-reduced-motion` handling in `web/tailwind/input.css`, then regenerated `web/static/app.css` via `good-vibes verify generate`.
- Added `TestAppJSAndCSSSupportRecordChartInspection` in `internal/web/static_test.go`.

### Task 6: Update `docs/concepts/record-book.md` to document the Co-Op, Versus, Pick-Em, and…

- Added the `internal/record/charts.go` node to the Record Book overview diagram in `docs/concepts/record-book.md`.
- Added a `Season charts and point inspection` section covering all eight Co-Op, Versus, Pick-Em, and member detail SVG charts.
- Documented each chart's independent `2+` qualifying-point threshold, replay-grade fallback behavior, and delegated touch/hover/keyboard popover inspection.
- Trimmed wording and inline code spans so `good-vibes docs lint` passes with 0 errors under the concept doc line and span budgets.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
