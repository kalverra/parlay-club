# Task 2 notes

## Done

- `rowsForLines` in `internal/refresh/sources.go` now skips any matched game whose status is not `db.GameScheduled` or whose kickoff is not after `now`, so a slate fetch only writes lines for games still ahead.
- Free event matching still records `OddsEventID` for started games; only the paid line rows stop updating.
- Added `TestRowsForLinesSkipsGamesThatHaveStarted` (scheduled included; live, final, and at-kickoff excluded) and `TestSyncOddsDoesNotRewriteStartedGames` (stored pre-kickoff line keeps its price and `FetchedAt` while the upcoming game gets a new row).
- Updated odds fixtures in `internal/refresh` to use a new `scheduledGame` helper instead of the live `storedGame`, and adjusted `TestRunOnceWaitsForEverySource` to expect no rows for its started game.

## Deviations

None.

## Open issues

- `rowsForLines` is also used by `enrichWeekLinesForMarkets`, so lock-time enrichment no longer refreshes lines for a game once it starts. That matches the design's "no live-line churn" intent but is worth knowing when debugging missing links on a started game.
- The `fallback` decision in `syncOdds` still treats zero primary rows as a reason to buy The Odds API lines. A primary board that quotes only started games could still trigger a fallback purchase while later games remain open.

## Next-phase notes

- Migration `0033` deletes `odds` rows for prior-week `FINAL` games; current-week started games keep their last pre-kickoff rows until the week settles, which is expected under this guard.
- Do not add status-based filtering elsewhere in `writeOdds`: matches and sync bookkeeping must keep running for every game in the slate so stale fetches and credit floors stay accurate.

## Commit

perf(refresh): stop line churn on started games

Flat-rate slate fetches kept rewriting prices for games already underway, adding `odds` rows and SSE publishes that no picker reads anymore. Writing lines only for games still before kickoff keeps the stored pre-kickoff prices stable while free event matching and credit accounting continue for the whole slate.
