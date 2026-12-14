---
slug: slip-pick-page-latency
run: 20261214-172542-slip-pick-page-latency
outcome: done
generated: 2026-12-14T17:35:20Z
---

# Run summary: slip-pick-page-latency

## Outcome

- Status: done
- Branch: slip-pick-page-latency
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 3
- Duration: 8m48s
- Cost: $—
- Fresh input tokens: 629727
- Cache read tokens: 3856596
- Cache write tokens: 0
- Output tokens: 57697

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 3651960 | $— |
| gemini-4-neon-medium | 892060 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 7m3s | 80% |
| Gate checks | 8s | 2% |
| Review | 1m36s | 18% |
| Other | 1s | 0% |

## Phases

### Phase 1: Target player-week lookup and reuse weekly odds cache in analyzer signals

Tasks:

- [x] Update `loadSignals` in `internal/analyzer/signals.go` to call `store.NFLversePlayerWeeksForPlayersTypes` instead of `NFLversePlayerWeeksForSeasonTypes`, and to read `store.OddsForWeek(ctx, weekID)` (filtered to `games` in memory, falling back to `OddsForGames` only when `weekID <= 0` or a game's `WeekID != weekID`). Add tests in `internal/analyzer/signals_test.go` proving cache reuse and identical player usage/sharp benchmark output.

Phase totals: 1 checkpoints, 1m57s, $—, 722120 input / 12654 output / 605677 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Update `loadSignals` in `internal/analyzer/signals.go` to call…

- Updated `loadSignals` in `internal/analyzer/signals.go` to call `store.NFLversePlayerWeeksForPlayersTypes` for active `athleteIDs` instead of scanning the full season via `NFLversePlayerWeeksForSeasonTypes`.
- Added `loadGamesOdds` and `filterOddsByGameID` in `internal/analyzer/signals.go` so `loadSignals` reads `store.OddsForWeek(ctx, weekID)` and filters to requested games in memory, falling back to `OddsForGames` only when `weekID <= 0` or any game has `WeekID != weekID`.
- Added `TestLoadSignalsReusesOddsForWeekCache` and `TestLoadSignalsTargetsActivePlayerWeeksAndCrossWeekFallback` in `internal/analyzer/signals_test.go` proving warm-cache reuse (with `odds` table dropped), targeted player-week usage/position parity, and cross-week / non-positive `weekID` fallback.

### Phase 2: Reuse cached weekly odds in slip/export handlers and record `db_ms`

Tasks:

- [x] Replace per-game `OddsForGame` loops in `slipSplitLinesForLegs` and `prefillWagerOdds` (`internal/web/slips.go`) and `exportView` (`internal/web/export.go`) with cached `store.OddsForWeek(ctx, slip.WeekID)` filtered by leg game IDs, and verify identical output with warm-cache tests.
- [x] Instrument database load blocks with `AddDBTiming` in `slipPageData`/`renderSlip`, `renderPanel`, `shareCardData`, and `export` (`internal/web/slips.go`, `internal/web/export.go`) without double-counting `board_ms` or `render_ms`, and add tests verifying `db_ms > 0` on `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/share-card`, and `/slips/{id}/export`.

Phase totals: 2 checkpoints, 6m15s, $—, 3626840 input / 41497 output / 3167135 cache read / 0 cache write tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Replace per-game `OddsForGame` loops in `slipSplitLinesForLegs` and `prefillWagerOdds`…

- Added `weekOddsByGame` in `internal/web/slips.go` to load odds from `store.OddsForWeek(ctx, weekID)` and filter by requested game IDs in memory (falling back to `OddsForGame` only when `weekID <= 0`).
- Updated `slipSplitLinesForLegs` and `prefillWagerOdds` (`internal/web/slips.go`) and `exportView` (`internal/web/export.go`) to use `weekOddsByGame` instead of per-game `OddsForGame` loops.
- Added `TestSlipAndExportWarmOddsCache` in `internal/web/slips_unit_test.go` proving all three paths produce identical results after `DROP TABLE odds` once `OddsForWeek` is warm.

### Task 3: Instrument database load blocks with `AddDBTiming` in `slipPageData`/`renderSlip`…

- Instrumented database and cache load blocks with `AddDBTiming` in `loadSlip`, `renderSlip`, `buildSlipPage`, `slipLiveGames`, and `slipSplitLinesForLegs` (`internal/web/slips.go`) and `exportView` (`internal/web/export.go`), excluding `board.BuildDualBook`, `export.Plan`, and template rendering.
- Switched `renderSlip`, `renderPanel`, `shareCard`, and `export` from `renderPage`/`renderPartial` to `renderPageCtx`/`renderPartialCtx` so `render_ms` is recorded on `r.Context()` alongside `db_ms`.
- Added `TestSlipRoutesRecordDBTiming` in `internal/web/slips_unit_test.go` verifying `timings.DB() > 0`, `timings.Render() > 0`, and `timings.DB() <= elapsed` across `/slips/{id}`, `/slips/{id}/panel`, `/slips/{id}/share-card`, and `/slips/{id}/export`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
