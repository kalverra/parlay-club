# Phase 1: Phase 1: SQLite transaction attribution, write contention relief, and week-scoped odds cache

## Done

### Task 1: Add `Store.TxNamed` in `internal/db/store.go` splitting `wait_ms` (`BeginTx`) and…

- Added `Store.TxNamed(ctx, op, fn)` in `internal/db/store.go` and routed `Store.Tx` through `TxNamed(ctx, "tx", fn)`. Slow transactions now log `op`, `duration_ms`, `wait_ms` (`BeginTx`), and `exec_ms` (`fn` + `Commit`).
- Labeled all production `Tx` callers in `internal/db` (`odds.go`, `slips.go`, `players.go`, `nflverse.go`, `games.go`, `groups.go`, `users.go`, `push.go`, `archive.go`, `live_prob_snapshots.go`, `canonical_backfill.go`) and `internal/refresh` (`sources.go`, `research.go`, `nflverse.go`) with snake_case `op` names.
- Chunked standalone `Store.UpsertOdds` calls into 250-row `TxNamed(ctx, "upsert_odds", ...)` batches while keeping in-tx calls atomic inside the caller's transaction, returning `changed=true` when any batch modifies rows.
- Added `TestTxNamedLogsSlowWaitAndExec` in `internal/db/db_test.go` and `TestUpsertOddsChunkingAndOuterTxAtomicity` in `internal/db/odds_test.go`; both passed under `go test -race`.

### Task 2: Add a context-aware write gate (`writeSem` of capacity 1) in `internal/refresh` around…

- Added a 1-capacity semaphore channel (`writeSem`) and context-aware `Service.withWriteLock(ctx, fn)` helper in `internal/refresh/refresh.go` that checks `ctx.Err()` before acquiring the gate and waits with `select` on `ctx.Done()`.
- Wrapped the background DB write transactions in `internal/refresh/sources.go` (`sync_scoreboard`, `set_game_weather`, `write_odds_lines_enrich`, `write_odds`), `internal/refresh/nflverse.go` (`sync_nflverse`, `BackfillCanonicalPlayers`), and `internal/refresh/research.go` (`upsert_roster`, `set_game_summary`, `upsert_game_log`, `write_odds_props`) in `s.withWriteLock`.
- Kept upstream HTTP fetches outside `withWriteLock` so concurrent workers still fetch in parallel while SQLite write transactions serialize.
- Added `internal/refresh/write_gate_test.go` covering context cancellation/deadlines, parallel fetch + serialized write behavior, and a `-race` stress test with concurrent refresh writers and foreground readers.

### Task 3: Replace global `txOddsDirty` invalidation with week-scoped `oddsCache` invalidation…

- Replaced `txOddsDirty *atomic.Bool` on `Store` with per-transaction `txOddsInvalidation` (`markOddsWeeksDirty`, `markOddsAllDirty`, and `apply`) in `internal/db/store.go`.
- Updated `oddsCache` in `internal/db/store.go` to track `globalEpoch` and per-week `weekVer` tokens (`oddsCacheToken`), adding `invalidateWeeks` and `invalidateAll` while preserving `Store.OddsVersion()`.
- Updated `upsertOddsBatch` in `internal/db/odds.go` to resolve distinct `game_id`s to `week_id`s via `weekIDsForGames` inside the transaction and call `markOddsWeeksDirty`, falling back to `markOddsAllDirty` when no game rows match.
- Updated `SaveManualPlayerMatch` (`internal/db/players.go`) and `PruneSettledWeeks` (`internal/db/games.go`) to call `markOddsAllDirty`.
- Added `TestOddsCacheWeekScopedInvalidation` in `internal/db/odds_test.go` proving week A `UpsertOdds` leaves week B cached while `SaveManualPlayerMatch` and `PruneSettledWeeks` invalidate all weeks.

## Deviations

### Task 2

Also wrapped `s.store.BackfillCanonicalPlayers(ctx)` in `syncNFLverse` behind `withWriteLock` since it runs a write transaction (`canonical_backfill`).

## Open issues

None.

## Next-phase notes

### Task 1

- Task 2 can gate background DB write transactions in `internal/refresh` (`syncScoreboard`, `syncWeather`, `writeOddsLinesEnrich`, `writeOdds`, `syncNFLverse`, `syncRoster`, `syncSummary`, `syncGameLog`, `writeOddsProps`) behind a 1-capacity semaphore channel while keeping upstream HTTP fetches concurrent.
- Task 3 replaces `txOddsDirty *atomic.Bool` in `Store.TxNamed` and `upsertOddsBatch` with week-scoped `txOddsInvalidation`.

### Task 2

- Task 3 can replace `txOddsDirty *atomic.Bool` in `internal/db/store.go` with week-scoped `txOddsInvalidation` and update `oddsCache` to support `invalidateWeeks` and `invalidateAll` while preserving `Store.OddsVersion()`.
- `go test -race ./internal/refresh/...` passed with zero `SQLITE_BUSY` or deadline errors.

### Task 3

- Phase 2 can add `KickGameProps(ctx, gameID)` on `refresh.Service` and update `GET /games/{id}/props` for non-blocking prop syncs.
- `go test -race ./internal/db/...` passed (`10.252s`).

## Files touched

- `internal/db/archive.go`
- `internal/db/canonical_backfill.go`
- `internal/db/db_test.go`
- `internal/db/games.go`
- `internal/db/groups.go`
- `internal/db/live_prob_snapshots.go`
- `internal/db/nflverse.go`
- `internal/db/odds.go`
- `internal/db/odds_test.go`
- `internal/db/players.go`
- `internal/db/push.go`
- `internal/db/slips.go`
- `internal/db/store.go`
- `internal/db/users.go`
- `internal/progress/plays.go`
- `internal/refresh/nflverse.go`
- `internal/refresh/refresh.go`
- `internal/refresh/research.go`
- `internal/refresh/sources.go`
- `internal/refresh/write_gate_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: generate 400ms, mod 0s, lint reused, test 600ms, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
