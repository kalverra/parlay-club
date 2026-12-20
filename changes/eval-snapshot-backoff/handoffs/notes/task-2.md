## Done

- Added `EvalSnapshotSource = "eval:snapshot"` and raised `evalSnapshotTimeout` to `90 * time.Second` in `internal/refresh/refresh.go`.
- Checked `s.paused(EvalSnapshotSource, now)` in `triggerEvalSnapshot` before acquiring `stopMu` or spawning a goroutine, passed a shutdown-aware context detached from request cancellation into `evalCache.RefreshIfStale` (keeping `evalSnapshotTimeout` on the `refreshEval` test hook), recorded `s.backOff(EvalSnapshotSource, s.now())` on non-shutdown errors, and cleared backoff on success.
- Added failure backoff, recovery, `ClearBackoff()`, and shutdown no-backoff tests/assertions in `internal/refresh/eval_snapshot_test.go`.
- Updated step 6 under `## One pass` in `docs/concepts/data-refresh.md` for the 90s replay / 10s save timeouts and 5-minute `eval:snapshot` failure backoff.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 can add the `parlay_eval_snapshot_failures` log-based metric matching `jsonPayload.message="eval snapshot refresh failed"` (preserved verbatim in `refreshEvalSnapshot`) and both Cloud Monitoring alert policies in `deploy/monitoring/apply.sh` with manifest tests in `deploy/monitoring/monitoring_test.go`.
