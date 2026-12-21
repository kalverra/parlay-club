## Done

- Refactored `loadSlumpNudge` in `internal/web/slips.go` to delegate to `h.recordService().SlumpNudge` and map the result to `*SlumpNudgeView`.
- Refactored `slipProcessOutcome` in `internal/web/slips.go` to delegate to `h.recordService().SlipProcessOutcome` and pass the result to `newProcessOutcomeView`.
- Removed the temporary `loadRecordGrades` helper and the unused `internal/replay` import from `internal/web/slips.go`.
- Verified `rg -n "ReplayCache\.GetOrCompute|toRecordSlipsAndLegs|buildRecordBook|soleKillerLeg|loadRecordGrades" internal/web/` returns no matches.
- Verified `go test -short ./internal/web/... ./internal/sandbox/... && go vet ./internal/web/... ./internal/sandbox/...` passes (`internal/web` ok 1.657s, `internal/sandbox` ok 0.378s).

## Deviations

None.

## Open issues

None.

## Next-phase notes

All tasks in the design are complete. `internal/web` no longer calls `ReplayCache.GetOrCompute`, `toRecordSlipsAndLegs`, `buildRecordBook`, `soleKillerLeg`, or `loadRecordGrades`.
