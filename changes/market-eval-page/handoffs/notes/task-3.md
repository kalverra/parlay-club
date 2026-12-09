## Done

- Hooked `eval.SnapshotCache.RefreshIfStale` into `refresh.Service.kick` (after waiting for the pass's free sources or game-day prefill) and `refresh.Service.RunOnce` via `refreshEvalSnapshot` with a 45-second timeout (`evalSnapshotTimeout`) and `stopCtx` cancellation.
- Wired `eval.SnapshotCache` into `web.Dependencies` (`internal/web/routes.go`, defaulting to `&eval.SnapshotCache{}` when nil), production services in `cmd/server/main.go`, and `sandboxRuntime` in `cmd/server/sandbox.go` (invalidating the in-memory pointer on `sandbox.Clear`).
- Added integration test `TestKickRefreshesEvalSnapshotOnFinalGameAndNFLverseUpdate` in `internal/refresh/eval_snapshot_test.go` verifying `Kick()` returns immediately, rebuilds once when a game transitions to `FINAL` or `nflverse` syncs, and skips unchanged watermarks.
- Updated `docs/concepts/data-refresh.md` with the eval snapshot refresh step in `One pass` (`good-vibes docs lint` passes with 0 errors).

## Deviations

`refresh.Service.kick` previously launched `freeSourcesFor` goroutines via `s.runSources` without waiting for them before returning; changed `kick` to wait on a local `sync.WaitGroup` for its sources so `refreshEvalSnapshot` runs after `nflverse` and `espn:summary` writes commit, while `Kick()`/`KickContext()` still returns immediately. Also wired `refreshEvalSnapshot` into `RunOnce` so sandbox bootstrap and stage transitions populate `eval_snapshots`.

## Open issues

None.

## Next-phase notes

`web.Dependencies.EvalCache` is wired in both production and sandbox and defaults to `&eval.SnapshotCache{}` in `web.NewWithDeps`, so Phase 3's `GET /docs/market-eval` handler can call `h.deps.EvalCache.Get(ctx, h.deps.Store)` directly.
