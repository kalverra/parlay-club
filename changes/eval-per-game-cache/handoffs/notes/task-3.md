## Done

- Switched `eval.SnapshotCache.RefreshIfStale` in `internal/eval/cache.go` to default `loader` to `LoadMarketSlateCached` and updated the `loadSlate` doc comment, keeping `LoadMarketSlate` read-only for `cmd/eval`.
- Updated `docs/concepts/data-refresh.md` (step 6 under "One pass") to describe incremental per-game eval caching via `LoadMarketSlateCached` and `eval_game_cache`, staying within the concept doc's line and code-span budgets (`good-vibes docs lint`: 0 errors).
- Verified `go test -race ./internal/eval/...` passes, including `internal/eval/cache_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All tasks in Phase 2 are complete. Ready for final checks and close-out.
