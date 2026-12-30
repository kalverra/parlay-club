## Done

- Switched `internal/web/market_eval.go` and `web.Dependencies.EvalCache` to `eval.ReportCache`, calling `Get(r.Context())` without a store parameter.
- Replaced the `data-market-eval-warming` card with the `data-market-eval-unavailable` state ("Market-wide report is not published yet" / "Reports are computed nightly from archived final games.") and changed the freshness label to `Computed {{.ComputedAt}} · refreshed nightly`.
- Updated `internal/web/market_eval_test.go` to seed reports through `FileReportSource`-backed `ReportCache` instances, assert the unavailable state, check the private/warm read call count, and confirm the nightly freshness copy and theme SVG behavior.
- Added minimal compile shims in `cmd/server/main.go` and `cmd/server/clone.go` so the server packages continue building against the new `*eval.ReportCache` dependency type while leaving refresh wiring untouched for the next task.

## Deviations

- Changing `web.Dependencies.EvalCache` to `*eval.ReportCache` required a compile-only update in `cmd/server`: `main.go` now passes a separate `reportCache` (empty `NewReportCache(nil)` in prod/sandbox; `cloneServices.evalCache` in clone), and `cloneServices.evalCache` changed to `*eval.ReportCache`. Source wiring (`LITESTREAM` GCS source, `EVAL_REPORT_FILE`, `ComputeInMemory`) and refresh cleanup remain for the next task.

## Open issues

- Until the next task wires sources, production, sandbox, and clone `/docs/market-eval` will render the unavailable state even though the old `SnapshotCache` is still populated by refresh.
- `internal/refresh` still carries `EvalCache *eval.SnapshotCache` and the old snapshot refresh path; `cmd/server/sandbox_test.go` still exercises `runtime.evalCache.Get(ctx, store)` on `SnapshotCache`.
- `docs/reference/routes.md` still mentions `eval.SnapshotCache.Get`; docs updates remain in the next task.

## Next-phase notes

- `web.Dependencies.EvalCache` is now `*eval.ReportCache`, and `web.NewWithDeps` defaults it to `eval.NewReportCache(nil)`.
- `marketEval` calls `h.deps.EvalCache.Get(r.Context())` and logs `market eval report cache get failed` on error.
- `cmd/server/main.go` has a separate `reportCache *eval.ReportCache` variable passed to `web.Dependencies`; replace the temporary `eval.NewReportCache(nil)` assignments with GCS/file/sandbox wiring and remove the old `evalCache` variable once refresh no longer needs it.
- `cloneServices.evalCache` is `*eval.ReportCache`; wire `EVAL_REPORT_FILE` there when moving config wiring.

## Commit

feat(web): serve market eval from ReportCache

The page should read the published report cache instead of scanning the archive or showing a background-building card. Switching the handler, template, and tests to the report cache also makes the page honest about nightly updates.
