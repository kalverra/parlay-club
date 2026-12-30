## Done

- Deleted `ticketCalibrationLegs` and `ticketWeekIndexedLegs` from `internal/eval/tickets.go`; `sampleTicketCalibrationWeek` now calls `indexWeekPrimaryLegs(week)` so tickets share the grade path's leg eligibility and week indexing rules.
- Deleted the unused `buildPairDiscovery` wrapper from `internal/eval/pairs.go` and updated `internal/eval/loader_internal_test.go` to call `buildPairDiscoveryCtx` directly.
- Updated both `GET /docs/market-eval` rows in `docs/reference/routes.md` to mention ticket calibration.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

refactor(eval): reuse shared leg indexing for ticket calibration

Ticket sampling and the Parlay grade sample each had their own copy of leg eligibility and week indexing, so their rules could drift. Deleting the dead pair discovery wrapper and updating the stale route docs finishes the cleanup.
