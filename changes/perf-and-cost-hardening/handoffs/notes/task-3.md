# Task 3

## Done

- Added a pointer-backed thread-safe `oddsCache` and `OddsVersion()` to `Store` in `internal/db/store.go`, shared across `WithLogger` and `Tx` copies.
- Updated `Store.OddsForWeek` in `internal/db/odds.go` to serve cloned slices from the in-memory cache outside open transactions and bypass the cache when `s.tx != nil`.
- Wired `Store.UpsertOdds` and `Store.Tx` to track odds writes via `txOddsDirty` and invalidate `oddsCache` (bumping `OddsVersion`) only after `tx.Commit()` succeeds.
- Added `-race` unit tests in `internal/db/odds_test.go` (`TestOddsForWeekCacheHitInvalidationAndRollback` and `TestOddsForWeekCacheConcurrent`) covering cache hits, slice-mutation isolation, commit invalidation, transaction bypass, rollback safety, and concurrent reads/writes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `Store.OddsVersion()` is available and lock-free for the pick-board cache in Task 4 (`(weekID, homeBook, oddsVersion)`).

## Commit

perf(db): cache OddsForWeek in memory with versioned invalidation

Pick-board and analyzer paths read the full week's odds repeatedly between infrequent odds syncs, scanning thousands of SQLite rows per request. Caching OddsForWeek in Store and invalidating on committed UpsertOdds writes eliminates redundant SQLite scans while keeping open transactions and rollbacks isolated.
