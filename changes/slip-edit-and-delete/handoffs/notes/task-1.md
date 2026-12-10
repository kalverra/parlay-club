## Done

- Added migration `internal/db/migrations/0032_schedule_skips.sql` creating `group_slip_schedule_skips` with cascading foreign keys on `group_slip_schedules` and `weeks`, plus `idx_schedule_skips_week_id`.
- Added `Store.SkippedScheduleIDsForWeek` in `internal/db/schedules.go` and `Store.UpdateSlipName`, `Store.UpdateSlipScope`, `Store.DeleteSlip` (with `push_log` cleanup and recurring-week skip recording), plus `ErrSlipNameTaken` mapping in `Store.UpdateSlip` in `internal/db/slips.go`.
- Updated `slips.Store` and `slips.EnsureWeekSlips` in `internal/slips/slips.go` to filter out schedules skipped for the target week.
- Added DB tests in `internal/db/slips_test.go`, updated schema version/table expectations in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`, and added unit and integration tests in `internal/slips/slips_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `Store.UpdateSlipName`, `Store.UpdateSlipScope`, `Store.DeleteSlip`, and `slips.EnsureWeekSlips` skip filtering are ready for `slips.Service` (`EvaluateManageImpact`, `RenameSlip`, `UpdateSlipSettings`, `DeleteSlip`) in Task 2.

## Commit

feat(db): add slip edit, delete, and schedule skip storage

Deleting a recurring slip previously caused EnsureWeekSlips to recreate it on the next week-overview visit, and slips lacked dedicated name, scope, and cascade-safe delete primitives. This adds the group_slip_schedule_skips table, transactional DB update and delete methods, and week-skip filtering in EnsureWeekSlips so deleted recurring slips stay gone for that week while future weeks generate normally.
