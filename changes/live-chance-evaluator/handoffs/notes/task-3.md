## Done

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

- All tasks in the design are complete. Run the full verification checks and close out the change.
