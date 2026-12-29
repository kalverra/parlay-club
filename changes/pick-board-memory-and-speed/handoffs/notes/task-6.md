## Done

- Added `trackNFLverseRun` and `maybeRefreshEval` in `internal/refresh/refresh.go` so `RunKick` records whether `nflverse:season:{year}` ran in the current pass (via an `atomic.Bool` wrapper on the source's `run` closure) and skips `refreshEvalSnapshotSync` on that pass, leaving async `Kick()` unchanged.
- Extracted unexported `runPrefill` returning `(PrefillReport, bool, error)` and updated `maybeRunGameDayPrefill` to return `(ran, nflverseRan)` so a `RunKick` pass that executes game-day pre-fill also defers `eval:snapshot` when pre-fill ran `nflverse`.
- Added `TestRunKickDefersEvalWhenNFLverseRuns` and `TestRunKickDefersEvalWhenPrefillRunsNFLverse` in `internal/refresh/run_test.go`.
- Updated `docs/concepts/data-refresh.md` to document that `RunKick` defers the eval snapshot refresh after an nflverse season sync pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All tasks in Phase 3 are complete.

## Commit

perf(refresh): defer eval snapshot after nflverse sync

Avoid stacking nflverse season parsing and market eval snapshot memory peaks inside a single synchronous RunKick request on cold starts. The next refresh pass sees fresh nflverse data and updates any stale eval snapshot cleanly.
