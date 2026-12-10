# Phase 1: Phase 1: Storage cascades, recurring-week skips, and service rules

## Done

### Task 1: Add migration `0032_schedule_skips.sql` and `internal/db` methods (`UpdateSlipName`…

- Added migration `internal/db/migrations/0032_schedule_skips.sql` creating `group_slip_schedule_skips` with cascading foreign keys on `group_slip_schedules` and `weeks`, plus `idx_schedule_skips_week_id`.
- Added `Store.SkippedScheduleIDsForWeek` in `internal/db/schedules.go` and `Store.UpdateSlipName`, `Store.UpdateSlipScope`, `Store.DeleteSlip` (with `push_log` cleanup and recurring-week skip recording), plus `ErrSlipNameTaken` mapping in `Store.UpdateSlip` in `internal/db/slips.go`.
- Updated `slips.Store` and `slips.EnsureWeekSlips` in `internal/slips/slips.go` to filter out schedules skipped for the target week.
- Added DB tests in `internal/db/slips_test.go`, updated schema version/table expectations in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`, and added unit and integration tests in `internal/slips/slips_test.go`.

### Task 2: Add `EvaluateManageImpact` and `slips.Service` methods (`RenameSlip`…

- Added `ErrScopeDropsLegs` and `ErrDeleteConfirmMismatch` in `internal/slips/rules.go`.
- Added `ImpactTier` (`TierLow`, `TierHigh`), `SlipImpact`, `UpdateSettingsInput`, `DeleteSlipInput`, and `EvaluateManageImpact` in `internal/slips/manage.go`.
- Implemented `Service.RenameSlip`, `Service.UpdateSlipSettings`, and `Service.DeleteSlip` (with transactional `EvaluateManageImpact` re-check, `TierHigh` case-insensitive trimmed name confirmation, `slip:{id}` publish, and `onGradeChange` invalidation on graded deletes) in `internal/slips/manage.go`.
- Added unit and integration tests in `internal/slips/manage_test.go` covering all impact tiers, rename across statuses, atomic settings updates with leg/member/scope safety invariants, stale-tier races, and graded delete invalidation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `Store.UpdateSlipName`, `Store.UpdateSlipScope`, `Store.DeleteSlip`, and `slips.EnsureWeekSlips` skip filtering are ready for `slips.Service` (`EvaluateManageImpact`, `RenameSlip`, `UpdateSlipSettings`, `DeleteSlip`) in Task 2.

### Task 2

- Phase 2 can call `slips.EvaluateManageImpact`, `Service.RenameSlip`, `Service.UpdateSlipSettings`, and `Service.DeleteSlip`, and map `slips.ErrScopeDropsLegs` and `slips.ErrDeleteConfirmMismatch` in `internal/web` `ruleErrors`.

## Files touched

- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0032_schedule_skips.sql`
- `internal/db/schedules.go`
- `internal/db/slips.go`
- `internal/db/slips_test.go`
- `internal/slips/manage.go`
- `internal/slips/manage_test.go`
- `internal/slips/rules.go`
- `internal/slips/slips.go`
- `internal/slips/slips_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 1.2s, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
