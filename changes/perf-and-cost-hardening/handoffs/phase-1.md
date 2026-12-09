# Phase 1: Phase 1: Slim slip partial handlers and scope slip signals

## Done

### Task 1: Refactor `activity` and `shareCard` in `internal/web/slips.go` to load only the data…

- Refactored `activity` in `internal/web/slips.go` to load only `Store.ActivityForSlip` and map rows with `activityViews`, bypassing `slipPageData` and all odds, game, leg, vote, and review queries.
- Refactored `shareCard` in `internal/web/slips.go` to call `shareCardData` (`buildSlipPage` with `includeExtras: false`), skipping `ActivityForSlip`, `VotesForSlip`, `siblingSlips`, `EnsureSlipShareToken`, `lockedNextKickoff`, and `highlightsURL`.
- Updated `changes/perf-and-cost-hardening/design.md` (`Approach` §1) to reflect that `slip-share-card` renders `slip-review`, leg review pills, and split-line badges.
- Added `TestActivityPartialEquivalenceAndNoOddsQuery` and `TestShareCardPartialEquivalence` in `internal/web/slips_unit_test.go` verifying byte-for-byte HTML equivalence with `slipPageData` and confirming `activity` never queries `odds`.

### Task 2: Update `analyzer.LoadSlipSignals` in `internal/analyzer/signals.go` to load odds only…

- Added `Store.OddsForGames` in `internal/db/odds.go` backed by a shared `oddsForGames` helper (reused by `OddsForGamesMarket`) to load current odds for a deduplicated slice of game IDs without filtering out `NULL` lines.
- Updated `loadSignals` in `internal/analyzer/signals.go` (used by `LoadSlipSignals` and `LoadBoardSignals`) to call `store.OddsForGames` for the passed `games` instead of scanning the full week via `store.OddsForWeek`.
- Added unit tests for `Store.OddsForGames` in `internal/db/odds_test.go` and `TestLoadSlipSignalsScopesOddsToSlipGames` in `internal/analyzer/signals_test.go` verifying identical `ReviewSlip` output on multi-game weeks.

## Deviations

### Task 1

- The design originally proposed skipping `LoadSlipSignals` and `slipSplitLinesForLegs` in `shareCard` (while noting to verify every field read by `slip-share-card` in `web/templates/partials.html`). Inspecting `slip-share-view` showed it renders `slip-review`, `leg-review-pills`/`leg-live-review-pills`, and `split-line-badge`, so `shareCardData` keeps `LoadSlipSignals`, `ReviewSlip`, and `slipSplitLinesForLegs` (which already uses `OddsForGame`) to preserve rendered output equivalence. As a result, `shareCard` still triggers `OddsForWeek` indirectly via `LoadSlipSignals` until Phase 1 Task 2 scopes `LoadSlipSignals` to the slip's `games`.

## Open issues

### Task 1

- `shareCard` still hits `Store.OddsForWeek` through `analyzer.LoadSlipSignals` until Task 2 updates `LoadSlipSignals` to load odds only for the slip's `games`.

## Next-phase notes

### Task 1

- None.

### Task 2

- `loadSignals` (both `LoadSlipSignals` and `LoadBoardSignals`) now calls `Store.OddsForGames` instead of `Store.OddsForWeek`. In Phase 2, `Store.OddsForWeek` will be cached in memory; `pickPageData` / `pickSlateData` / `pickResults` can keep using `OddsForWeek` (or `OddsForGames` can optionally consult the week cache if needed).

## Files touched

- `internal/analyzer/signals.go`
- `internal/analyzer/signals_test.go`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 600ms, lint reused, changed: internal/analyzer/signals_test.go, test 600ms; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
