---
slug: live-hit-chance-chart
run: 20261213-170901-live-hit-chance-chart
outcome: done
generated: 2026-12-13T17:38:57Z
---

# Run summary: live-hit-chance-chart

## Outcome

- Status: done
- Branch: live-hit-chance-chart
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 8
- Duration: 29m5s
- Cost: $—
- Fresh input tokens: 1634374
- Cache read tokens: 17496540
- Cache write tokens: 0
- Output tokens: 193263

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 10950303 | $— |
| gemini-4-neon-medium | 8373874 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 17m1s | 59% |
| Gate checks | 10s | 1% |
| Review | 10m9s | 35% |
| Other | 1m44s | 6% |

## Phases

### Phase 1: Snapshot storage and live capture

Tasks:

- [x] Add migration `internal/db/migrations/0034_live_prob_snapshots.sql` and store methods in `internal/db/live_prob_snapshots.go` (`RecordLiveProbSnapshots` with pre-game anchor seeding and 100 bps / state-change deduplication, plus `LiveProbSnapshotsForSlip`), with unit tests in `internal/db/live_prob_snapshots_test.go` and schema documentation in `docs/reference/schema.md`.
- [x] Hook deduplicated snapshot capture into `internal/refresh/live.go` (`syncLive`) and `internal/refresh/grade.go` (`syncGrade`) via `internal/refresh/live_snapshots.go` using `progress.EvaluateLeg` and `progress.EvaluateSlip`, with tests in `internal/refresh/live_snapshots_test.go` proving deduplication, settlement capture, and zero paid API calls.

Phase totals: 3 checkpoints, 9m1s, $—, 5027665 input / 67614 output / 4633820 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Add migration `internal/db/migrations/0034_live_prob_snapshots.sql` and store methods…

- Added `internal/db/migrations/0034_live_prob_snapshots.sql` with `live_prob_snapshots` (cascading FKs to `slips` and `legs`, `prob_bps` 0..10000) and index `idx_live_prob_snapshots_slip_time`.
- Implemented `RecordLiveProbSnapshots` and `LiveProbSnapshotsForSlip` in `internal/db/live_prob_snapshots.go` with `SCHEDULED` pre-game anchor seeding, 100 bps (1%) deadband / state-change deduplication, and terminal-state once-only writes.
- Added unit tests in `internal/db/live_prob_snapshots_test.go` and updated `latestSchemaVersion` and expected table lists in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Documented migration `0034_live_prob_snapshots.sql`, table DDL, and deduplication rules in `docs/reference/schema.md`.

### Task 2: Hook deduplicated snapshot capture into `internal/refresh/live.go` (`syncLive`) and…

- Added `internal/refresh/live_snapshots.go` to evaluate active/live slips and counting/pushed/voided legs with `progress.EvaluateLeg` and `progress.EvaluateSlip` and persist deduplicated snapshots via `RecordLiveProbSnapshots`, logging warnings without failing refresh passes.
- Hooked `recordLiveSnapshots` into `internal/refresh/live.go` (`syncLive`) for both single-slip and week-wide live ticks, and `recordLiveSnapshotsForSlips` into `internal/refresh/grade.go` (`syncGrade`) after `AutoGradeLegs`.
- Added `internal/refresh/live_snapshots_test.go` covering pre-game anchor seeding, sub-1% deadband deduplication, `>= 1%` swing capture, week-wide scoping, settlement capture (`CASHED`/`BUSTED`), and zero paid API calls.

### Phase review fix

- Gated `recordLiveSnapshots` (both slip-scoped and week-scoped `SyncLive` paths) on slips with `sp.LiveCount > 0` by adding a `requireLive` flag to `recordLiveSnapshotsForSlips` and `recordSlipSnapshots` in `internal/refresh/live_snapshots.go`.
- Kept `syncGrade`'s call to `recordLiveSnapshotsForSlips` passing `requireLive = false` in `internal/refresh/grade.go`, so newly settled slips still record terminal snapshots even when no leg is currently live.
- Added `TestSyncLiveSkipsSettledSlipWithoutSnapshots` in `internal/refresh/live_snapshots_test.go` verifying that both slip-scoped and week-scoped `SyncLive` leave legacy settled slips without snapshots untouched.

### Phase 2: Pure SVG chart and sparkline layout

Tasks:

- [x] Implement `BuildSlipChart` and `BuildLegSparkline` in `internal/progress/chart.go` supporting compressed multi-window X-axes with break markers, auto-scaled slip-only paths, 0–100% leg-overlay paths, and compact per-leg sparklines, with comprehensive unit tests in `internal/progress/chart_test.go` and formula/behavior notes in `docs/reference/odds-math.md`.

Phase totals: 1 checkpoints, 2m5s, $—, 778031 input / 21375 output / 695658 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Implement `BuildSlipChart` and `BuildLegSparkline` in `internal/progress/chart.go`…

- Implemented `BuildSlipChart` and `BuildLegSparkline` (plus `ProbPoint`, `LegChartInput`, `ChartBreak`, `LegOverlay`, `SlipChart`, and `LegSparkline`) in `internal/progress/chart.go`.
- Added compressed multi-window X-axis layout (`> 20m` gaps compressed with `ChartBreak` midpoints), auto-scaled slip-only paths (`25`/`50`/`75`/`100` ceilings with `1.15x` headroom), `0–100%` aligned leg-overlay paths, and `56×18` per-leg sparklines.
- Added unit tests in `internal/progress/chart_test.go` covering minimum point thresholds, auto-scale buckets, compressed multi-window gaps, all-gap timelines, leg overlay filtering/alignment, and sparklines.
- Documented `BuildSlipChart` and `BuildLegSparkline` behavior and API entries in `docs/reference/odds-math.md`.

### Phase 3: Hero chart, leg sparklines, and overlay UI

Tasks:

- [x] Wire `LiveProbSnapshotsForSlip` and `progress.BuildSlipChart` into `internal/web/slips.go` for live, settled, and share views, render the inline SVG hero chart, leg toggle chips, and inline leg sparklines in `web/templates/partials.html` using semantic theme tokens, and add handler tests in `internal/web/slips_test.go`.
- [x] Add tap-to-overlay toggle handling and `htmx:afterSwap` selection persistence in `web/static/app.js`, seed multi-stage snapshots in `internal/sandbox/` so local Sunday sandbox stages render live curves, and update `docs/concepts/slips.md` to document the live hit chance chart and leg sparklines.

Phase totals: 4 checkpoints, 17m12s, $—, 13162019 input / 100559 output / 12040107 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, phase-3-review-2, final Review fixes: 1 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
