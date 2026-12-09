# Task 2: Scope `analyzer.LoadSlipSignals` to slip games

## Done

- Added `Store.OddsForGames` in `internal/db/odds.go` backed by a shared `oddsForGames` helper (reused by `OddsForGamesMarket`) to load current odds for a deduplicated slice of game IDs without filtering out `NULL` lines.
- Updated `loadSignals` in `internal/analyzer/signals.go` (used by `LoadSlipSignals` and `LoadBoardSignals`) to call `store.OddsForGames` for the passed `games` instead of scanning the full week via `store.OddsForWeek`.
- Added unit tests for `Store.OddsForGames` in `internal/db/odds_test.go` and `TestLoadSlipSignalsScopesOddsToSlipGames` in `internal/analyzer/signals_test.go` verifying identical `ReviewSlip` output on multi-game weeks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `loadSignals` (both `LoadSlipSignals` and `LoadBoardSignals`) now calls `Store.OddsForGames` instead of `Store.OddsForWeek`. In Phase 2, `Store.OddsForWeek` will be cached in memory; `pickPageData` / `pickSlateData` / `pickResults` can keep using `OddsForWeek` (or `OddsForGames` can optionally consult the week cache if needed).

## Commit

perf(analyzer): scope LoadSlipSignals odds to slip games

Avoids scanning all ~17.9k weekly odds rows when reviewing a slip or loading
single-game signals. Querying only the slip's game IDs via the primary key
index keeps slip panel and share-card latency low while preserving identical
analyzer findings.
