# Task 2

## Done

- Added `ErrScopeDropsLegs` and `ErrDeleteConfirmMismatch` in `internal/slips/rules.go`.
- Added `ImpactTier` (`TierLow`, `TierHigh`), `SlipImpact`, `UpdateSettingsInput`, `DeleteSlipInput`, and `EvaluateManageImpact` in `internal/slips/manage.go`.
- Implemented `Service.RenameSlip`, `Service.UpdateSlipSettings`, and `Service.DeleteSlip` (with transactional `EvaluateManageImpact` re-check, `TierHigh` case-insensitive trimmed name confirmation, `slip:{id}` publish, and `onGradeChange` invalidation on graded deletes) in `internal/slips/manage.go`.
- Added unit and integration tests in `internal/slips/manage_test.go` covering all impact tiers, rename across statuses, atomic settings updates with leg/member/scope safety invariants, stale-tier races, and graded delete invalidation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can call `slips.EvaluateManageImpact`, `Service.RenameSlip`, `Service.UpdateSlipSettings`, and `Service.DeleteSlip`, and map `slips.ErrScopeDropsLegs` and `slips.ErrDeleteConfirmMismatch` in `internal/web` `ruleErrors`.

## Commit

feat(slips): add manage impact evaluation and edit/delete service rules

Centralizes slip rename, structural settings editing, and risk-tiered deletion in internal/slips so HTTP handlers and UI templates enforce one set of safety invariants and friction tiers. Server-side re-evaluation inside DeleteSlip prevents stale-page races from bypassing typed-name confirmation.
