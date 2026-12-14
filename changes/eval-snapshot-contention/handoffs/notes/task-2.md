# Task 2 Notes

## Done

- Added `GamePace time.Duration` to `eval.Filter` in `internal/eval/types.go`.
- Updated `eval.LoadMarketSlate` in `internal/eval/loader.go` to check `ctx.Err()` at week and game boundaries and pause for `filter.GamePace` with a context-aware timer (`sleepGamePace`) after each final game.
- Added `GamePace`, `SnapshotCacheOption`, `WithGamePace`, and `NewSnapshotCache` to `internal/eval/cache.go`, forwarding `c.GamePace` into `Filter` on `RefreshIfStale`.
- Wired `eval.NewSnapshotCache(eval.WithGamePace(15 * time.Millisecond))` in `cmd/server/main.go`.
- Added `TestLoadMarketSlatePacingAndCancellation` in `internal/eval/eval_test.go` and `TestNewSnapshotCacheWithGamePace` in `internal/eval/cache_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `SnapshotCache.RefreshIfStale` now respects context cancellation and yields between final games when configured with `WithGamePace`, so the async eval goroutine in `refresh.Service` can cancel cleanly on `Shutdown`.

## Commit

feat(eval): add context cancellation and game pacing to archive replay

Background eval snapshot rebuilds previously ran an unyielding loop over all
final games, holding CPU and SQLite read-pool slots. Adding week/game context
checks and a configurable per-game pace lets concurrent HTTP reads proceed and
prepares SnapshotCache for async refresh cancellation.
