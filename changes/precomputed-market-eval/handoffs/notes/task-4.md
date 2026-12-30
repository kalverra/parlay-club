## Done

- Wired `eval.ReportCache` in `cmd/server/main.go`: production builds a `GCSReportSource` from the bucket in `LITESTREAM_REPLICA_URL` (falling back to `LITESTREAM_BUCKET`), dev and clone runs use `FileReportSource` when `EVAL_REPORT_FILE` is set, and sandbox shares its runtime cache with `web.Dependencies`.
- Added the dev/clone-only `EVAL_REPORT_FILE` config field (trimmed, rejected in prod) with config and `cmd/server` tests for bucket resolution and local snapshot loading.
- Switched `cmd/server/sandbox.go` to `eval.ReportCache` and `ComputeInMemory` on bootstrap, reset, and saved-state restart; updated the sandbox eval report test.
- Removed all eval-refresh wiring from `internal/refresh` (`EvalSnapshotSource`, `Deps.EvalCache`, `Service.evalCache`, background/sync refresh helpers, `nflverse` deferral tracking, and `RunOnce` eval refresh), deleted `internal/refresh/eval_snapshot_test.go`, and cleaned up the related `run_test.go` tests.
- Updated `docs/concepts/data-refresh.md`, `docs/concepts/docs-hub.md`, and `docs/reference/config.md`, plus the stale `SnapshotCache` mentions in `docs/reference/routes.md`, `docs/reference/sandbox-replay.md`, and `docs/concepts/analyzer.md`.

## Deviations

- Added `ComputeInMemory` on sandbox saved-state restore in addition to bootstrap and reset so Air restarts keep `/docs/market-eval` available instead of starting with an empty in-memory cache.
- Kept the literal retired `"eval snapshot refresh failed"` string in a comment on `runKickPass` in `internal/refresh/refresh.go`. `deploy/monitoring/definitions_test.go` asserts every log-metric filter message still appears in source, and the dead eval-snapshot metric is scheduled for removal in Phase 3.

## Open issues

- The dead `parlay_eval_snapshot_failures` metric, policy, and dashboard tile remain in `deploy/monitoring/` for Phase 3; removing them will also let the temporary comment in `internal/refresh/refresh.go` go.
- `internal/eval/cache.go`, `internal/eval/game_cache.go`, the SQLite eval cache packages, and the `eval_snapshots`/`eval_game_cache` migration cleanup remain for Phase 3.
- `docs/reference/schema.md` still describes the old eval cache tables until Phase 3.

## Next-phase notes

- `newEvalReportCache(cfg, logger)` in `cmd/server/main.go` is the source-wiring helper; `evalReportBucket(env)` resolves the bucket with `LITESTREAM_REPLICA_URL` taking precedence over `LITESTREAM_BUCKET`.
- `refresh.Service` no longer refreshes eval reports; sandbox explicitly calls `evalCache.ComputeInMemory(ctx, store, now)` in bootstrap, saved-state restore, and `rebuildMorning`.
- `cmd/server/sandbox_test.go` now calls `runtime.evalCache.Get(t.Context())` without a store argument.
- Phase 3 can drop the sandbox reset table references and monitoring metric/policy/tile without touching refresh or server wiring.

## Commit

feat(server): wire precomputed eval report cache

Production should read market-wide eval reports published by the nightly backup workflow instead of replaying the archive inside the request path. This wires the GCS, local-file, and sandbox report sources and removes the background eval refresh work from the single Cloud Run instance.
