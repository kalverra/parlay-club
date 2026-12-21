## Done

- Added `Record *record.Service` to `web.Dependencies` and defaulted it from `Store`, `ReplayCache`, `Logger`, and `Now` in `NewWithDeps` (`internal/web/routes.go`) and `NewShareHandler` (`internal/web/share.go`).
- Added `slipHandlers.recordService()` and `parseRequestedSeason` in `internal/web/record.go`, and rewired `recordBook` and `recordMember` to call `record.Service.LoadSeason` and `record.Service.LoadPickEmSeason`.
- Deleted `recordSeasonData`, `pickEmRecordSeasonData`, `loadRecordSeasonData`, `loadPickEmRecordSeasonData`, `resolveRecordSeason`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, and `findUserByID` from `internal/web/record.go`, and simplified `buildRecordPage`, `buildRecordSlips`, `buildRecordMemberPage`, `buildMemberBets`, `buildPickEmRecordPage`, and `buildPickEmRecordMemberPage` to consume `record` report types.
- Updated `buildGroupRecordSnapshot` in `internal/web/home.go` to construct `[]record.Slip` and call `record.Build` directly instead of calling the deleted helpers.
- Updated `TestBuildRecordSlipsAndMemberBetsProcessOutcome` in `internal/web/record_unit_test.go` to pass `record.SlipEntry` and `record.MemberBet`.

## Deviations

- Kept a temporary `loadRecordGrades` helper in `internal/web/slips.go` (instead of deleting it completely) because `loadSlumpNudge` and `slipProcessOutcome` still call it until Task 4 refactors them.
- Updated `buildGroupRecordSnapshot` in `internal/web/home.go` to call `record.Build` directly because it depended on `toRecordSlipsAndLegs` and `buildRecordBook`.

## Open issues

- `loadRecordGrades` in `internal/web/slips.go` still calls `ReplayCache.GetOrCompute`; Task 4 should remove it when delegating `loadSlumpNudge` and `slipProcessOutcome` to `record.Service`.

## Next-phase notes

Refactor `loadSlumpNudge` and `slipProcessOutcome` in `internal/web/slips.go` to use `h.recordService()`, delete the temporary `loadRecordGrades` helper, and verify `rg "ReplayCache\.GetOrCompute" internal/web/` returns no matches.
