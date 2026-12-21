# Phase 2: Phase 2: Rewire `internal/web` handlers to `record.Service`

## Done

### Task 3: Wire `Dependencies.Record` in `internal/web/routes.go` and `internal/web/share.go`…

- Added `Record *record.Service` to `web.Dependencies` and defaulted it from `Store`, `ReplayCache`, `Logger`, and `Now` in `NewWithDeps` (`internal/web/routes.go`) and `NewShareHandler` (`internal/web/share.go`).
- Added `slipHandlers.recordService()` and `parseRequestedSeason` in `internal/web/record.go`, and rewired `recordBook` and `recordMember` to call `record.Service.LoadSeason` and `record.Service.LoadPickEmSeason`.
- Deleted `recordSeasonData`, `pickEmRecordSeasonData`, `loadRecordSeasonData`, `loadPickEmRecordSeasonData`, `resolveRecordSeason`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, and `findUserByID` from `internal/web/record.go`, and simplified `buildRecordPage`, `buildRecordSlips`, `buildRecordMemberPage`, `buildMemberBets`, `buildPickEmRecordPage`, and `buildPickEmRecordMemberPage` to consume `record` report types.
- Updated `buildGroupRecordSnapshot` in `internal/web/home.go` to construct `[]record.Slip` and call `record.Build` directly instead of calling the deleted helpers.
- Updated `TestBuildRecordSlipsAndMemberBetsProcessOutcome` in `internal/web/record_unit_test.go` to pass `record.SlipEntry` and `record.MemberBet`.

### Task 4: Refactor `loadSlumpNudge` and `slipProcessOutcome` in `internal/web/slips.go` to…

- Refactored `loadSlumpNudge` in `internal/web/slips.go` to delegate to `h.recordService().SlumpNudge` and map the result to `*SlumpNudgeView`.
- Refactored `slipProcessOutcome` in `internal/web/slips.go` to delegate to `h.recordService().SlipProcessOutcome` and pass the result to `newProcessOutcomeView`.
- Removed the temporary `loadRecordGrades` helper and the unused `internal/replay` import from `internal/web/slips.go`.
- Verified `rg -n "ReplayCache\.GetOrCompute|toRecordSlipsAndLegs|buildRecordBook|soleKillerLeg|loadRecordGrades" internal/web/` returns no matches.
- Verified `go test -short ./internal/web/... ./internal/sandbox/... && go vet ./internal/web/... ./internal/sandbox/...` passes (`internal/web` ok 1.657s, `internal/sandbox` ok 0.378s).

## Deviations

### Task 3

- Kept a temporary `loadRecordGrades` helper in `internal/web/slips.go` (instead of deleting it completely) because `loadSlumpNudge` and `slipProcessOutcome` still call it until Task 4 refactors them.
- Updated `buildGroupRecordSnapshot` in `internal/web/home.go` to call `record.Build` directly because it depended on `toRecordSlipsAndLegs` and `buildRecordBook`.

## Open issues

### Task 3

- `loadRecordGrades` in `internal/web/slips.go` still calls `ReplayCache.GetOrCompute`; Task 4 should remove it when delegating `loadSlumpNudge` and `slipProcessOutcome` to `record.Service`.

## Next-phase notes

### Task 3

Refactor `loadSlumpNudge` and `slipProcessOutcome` in `internal/web/slips.go` to use `h.recordService()`, delete the temporary `loadRecordGrades` helper, and verify `rg "ReplayCache\.GetOrCompute" internal/web/` returns no matches.

### Task 4

All tasks in the design are complete. `internal/web` no longer calls `ReplayCache.GetOrCompute`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, or `loadRecordGrades`.

## Files touched

- `internal/web/home.go`
- `internal/web/record.go`
- `internal/web/record_unit_test.go`
- `internal/web/routes.go`
- `internal/web/share.go`
- `internal/web/slips.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate 400ms, mod 0s, lint 5.7s, test 2.8s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
