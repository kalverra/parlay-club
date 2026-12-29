# Phase 2: Phase 2: One evaluator for snapshots

## Done

### Task 3: Move the recorder to `progress.Week`, merge its two load paths, and add the snapshot…

- Replaced `evaluateSlipForSnapshots`, `indexGamesAndBoxes`, `buildLiveProbSamples`, and `buildLiveProbSamplesWithFairProbs` in `internal/refresh/live_snapshots.go` with `progress.Week` (`eval.Evaluate`, `eval.EarliestLiveKickoff`, and `week.Game`).
- Merged the two week-loading paths in `recordLiveSnapshots` and `recordLiveSnapshotsForSlips` into `loadSnapshotWeek` / `snapshotWeekData` and unified per-slip recording in `recordSlipSnapshots`.
- Updated `TestBuildLiveProbSamplesEventNotesFromPlaysAndSettlements` in `internal/refresh/live_snapshots_test.go` to construct `progress.Week` directly and call `buildLiveProbSamplesFromEval`.
- Extended `TestLiveChanceParityAcrossPagesAndSnapshots` in `internal/web/live_chance_parity_test.go` to verify recorded snapshot parity with the slip page, This week, and Live (50% with a 50/50 market at -150, moving together on score change, and 60% with no odds).
- Updated "Hit-chance charts and sparklines" and the `internal/progress` API table in `docs/reference/odds-math.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- All tasks in the design are complete. Run the full verification checks and close out the change.

## Files touched

- `docs/reference/odds-math.md`
- `internal/refresh/live_snapshots.go`
- `internal/refresh/live_snapshots_test.go`
- `internal/web/live_chance_parity_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: gv-fix changed: docs/reference/odds-math.md, generate 400ms, mod 0s, lint 6.5s, test 6.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
