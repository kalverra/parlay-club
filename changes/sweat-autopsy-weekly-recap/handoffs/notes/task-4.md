## Done

- Added pure `record.BuildWeeklyRecap` in `internal/record/recap.go` with Co-Op, Versus, and Pick-Em rollups plus the five deterministic Weekly Superlatives (`Weekly MVP`, `Cardiologist's Nightmare`, `Brutal Beat`, `Terrorist of the Week`, and `House Slayer`).
- Added `Service.LoadWeeklyRecap` in `internal/record/service.go` using `SettledWeeksForGroup`, `SlipsWithLegsForWeek`, `LiveProbSnapshotsForSlips`, `PickEmPicksForGroupWeek`, season user loaders, and cached replay grades with zero metered syncs.
- Kept Co-Op/Versus award boundaries explicit: `Terrorist of the Week`, `Cardiologist's Nightmare`, and `Brutal Beat` inspect Co-Op slips only; `House Slayer` inspects winning Versus tickets only; `Weekly MVP` spans decided Co-Op + Versus legs with exact integer Hit% cross-multiplication and the `+120` fallback.
- Added unit tests in `internal/record/recap_test.go` and service integration tests in `internal/record/service_test.go` covering all modes, award thresholds, ties, missing snapshots, empty modes, departed member names, and cross-group week isolation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 5 can call `record.Service.LoadWeeklyRecap(ctx, groupID, requestedWeekID)` from `internal/web/recap.go`. When `requestedWeekID > 0` does not belong to the group's `SettledWeeks`, the method returns a zero `Week.ID` with `SettledWeeks` populated so the handler can return 404 or an empty state cleanly.

## Commit

feat(record): add Weekly Club Recap and superlatives

Groups need a single post-week view that combines settled Co-Op slips, Versus matches, and Pick-Em picks without adding a scheduled job or extra tables. Computing the recap on demand from existing SQLite reads and cached replay grades keeps results fresh across manual overrides and stays free of metered API spend.
