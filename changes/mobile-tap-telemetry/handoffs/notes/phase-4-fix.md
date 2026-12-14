## Done

- `scripts/weekly-stats.py` now fetches `client timing` samples with their own log query
  (`resource.type`, service, `jsonPayload.message="client timing"`, and the same start time) and passes them to
  `build_report_from_data` as a separate `client_logs` argument. Client counts and percentiles get the full page budget
  instead of competing with every other Info line in the shared app-log pool.
- The fixture gained a `client_logs` key, and the fixture test passes it through. It also plants a valid-looking sample
  in `app_logs` and asserts the client summary still reports one sample, so the old shared-pool behavior cannot return
  unnoticed.
- Added `test_client_timing_bases_match_go`, which parses `clientTimingBases` out of `internal/web/client_timing.go`
  with the same block-splitting approach as the route test and compares each kind's basis set to
  `weekly_stats.CLIENT_TIMING_BASES`.

## Deviations

- None.

## Open issues

- Phase 1's benchmark code is still absent from this worktree (`BenchmarkHome`, `BenchmarkGroupWeek`,
  `BenchmarkPickResultsGameTap`, `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and
  its local-dev benchmark lines). This fix does not depend on it, but the design's baseline checks cannot run here.
- The dashboard panels, metric, and digest table are still unverified against live data; nothing was deployed and
  `deploy/monitoring/apply.sh` was not run.

## Next-phase notes

- This is the final phase of the change. Before closing, restore phase 1's benchmark code or drop the baseline claim
  from the closeout.
- Real-phone verification of tap samples and their aggregation remains part of the post-deploy smoke check.
- Route and basis allowlists still live in three places (`web/static/app.js`, `internal/web/client_timing.go`,
  `scripts/weekly-stats.py`); the route and basis drift tests now fail on any mismatch.

## Commit

fix(stats): query client timing logs separately
