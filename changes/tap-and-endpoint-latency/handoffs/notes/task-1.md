## Done

- Added `Store.TxNamed(ctx, op, fn)` in `internal/db/store.go` and routed `Store.Tx` through `TxNamed(ctx, "tx", fn)`. Slow transactions now log `op`, `duration_ms`, `wait_ms` (`BeginTx`), and `exec_ms` (`fn` + `Commit`).
- Labeled all production `Tx` callers in `internal/db` (`odds.go`, `slips.go`, `players.go`, `nflverse.go`, `games.go`, `groups.go`, `users.go`, `push.go`, `archive.go`, `live_prob_snapshots.go`, `canonical_backfill.go`) and `internal/refresh` (`sources.go`, `research.go`, `nflverse.go`) with snake_case `op` names.
- Chunked standalone `Store.UpsertOdds` calls into 250-row `TxNamed(ctx, "upsert_odds", ...)` batches while keeping in-tx calls atomic inside the caller's transaction, returning `changed=true` when any batch modifies rows.
- Added `TestTxNamedLogsSlowWaitAndExec` in `internal/db/db_test.go` and `TestUpsertOddsChunkingAndOuterTxAtomicity` in `internal/db/odds_test.go`; both passed under `go test -race`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 2 can gate background DB write transactions in `internal/refresh` (`syncScoreboard`, `syncWeather`, `writeOddsLinesEnrich`, `writeOdds`, `syncNFLverse`, `syncRoster`, `syncSummary`, `syncGameLog`, `writeOddsProps`) behind a 1-capacity semaphore channel while keeping upstream HTTP fetches concurrent.
- Task 3 replaces `txOddsDirty *atomic.Bool` in `Store.TxNamed` and `upsertOddsBatch` with week-scoped `txOddsInvalidation`.
