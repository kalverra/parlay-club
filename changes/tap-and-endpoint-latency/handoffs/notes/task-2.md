## Done

- Added a 1-capacity semaphore channel (`writeSem`) and context-aware `Service.withWriteLock(ctx, fn)` helper in `internal/refresh/refresh.go` that checks `ctx.Err()` before acquiring the gate and waits with `select` on `ctx.Done()`.
- Wrapped the background DB write transactions in `internal/refresh/sources.go` (`sync_scoreboard`, `set_game_weather`, `write_odds_lines_enrich`, `write_odds`), `internal/refresh/nflverse.go` (`sync_nflverse`, `BackfillCanonicalPlayers`), and `internal/refresh/research.go` (`upsert_roster`, `set_game_summary`, `upsert_game_log`, `write_odds_props`) in `s.withWriteLock`.
- Kept upstream HTTP fetches outside `withWriteLock` so concurrent workers still fetch in parallel while SQLite write transactions serialize.
- Added `internal/refresh/write_gate_test.go` covering context cancellation/deadlines, parallel fetch + serialized write behavior, and a `-race` stress test with concurrent refresh writers and foreground readers.

## Deviations

Also wrapped `s.store.BackfillCanonicalPlayers(ctx)` in `syncNFLverse` behind `withWriteLock` since it runs a write transaction (`canonical_backfill`).

## Open issues

None.

## Next-phase notes

- Task 3 can replace `txOddsDirty *atomic.Bool` in `internal/db/store.go` with week-scoped `txOddsInvalidation` and update `oddsCache` to support `invalidateWeeks` and `invalidateAll` while preserving `Store.OddsVersion()`.
- `go test -race ./internal/refresh/...` passed with zero `SQLITE_BUSY` or deadline errors.
