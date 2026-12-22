## Done

- Added Versus mutation sentinel errors (`ErrVersusLocked`, `ErrVersusNoManualLock`, `ErrVersusNoVotes`, `ErrVersusNotReady`, `ErrVersusOnly`) and `checkVersusOpen` / `loadVersusFairProbResolver` helpers in `internal/slips/rules.go`.
- Extended `AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`, `AddMember`, `RemoveMember`, and `UpdateSlip` to reject Versus mutations once `IsVersusRevealed` is true, validate and persist `pick_hit_pct` via `ValidateVersusLegs` (using `analyzer.FairProbResolver` over `OddsForGames`), clear the actor's `ready_at` on `DeleteLeg`, and suppress `EventLegsAdded` on Versus slips.
- Scoped `clearPlacedForEdit` to `ClearSlipMemberPlaced` on Versus slips (no cross-member clearing or `EventSlipChangedAfterPlaced`), enabled pre-kickoff per-member `SetPlaced` once a player's Versus entry is valid, rejected `Vote`/`Finalize`/`Reopen` on Versus slips, and implemented `SetReady` and idempotent `AutoLockVersusIfDue`.
- Switched `slips.Store` and `EnsureWeekSlips` in `internal/slips/slips.go` to `CreateSlipWithOptions` so recurring schedules copy `Mode` and `Rules` into newly created slips.
- Added `internal/slips/versus_service_test.go` and updated `internal/slips/slips_test.go` (`fakeStore` and `TestEnsureWeekSlipsCopiesVersusModeAndRules`).

## Deviations

- `SetReady` also checks `ErrVersusOnly` when called on a non-Versus slip so callers cannot toggle `ready_at` on Co-Op slips.
- `clearPlacedForEdit` now takes `slip db.Slip` instead of `slipID int64` so it can branch on `slip.Mode.IsVersus()`.
- `slips.Store` replaced `CreateSlip` with `CreateSlipWithOptions` since `fakeStore` in `internal/slips/slips_test.go` was the only non-`*db.Store` implementation.

## Open issues

- `internal/push/notify.go` and `internal/refresh/*` still need the Task 5 Versus guards for push copy, auto-lock on grade, per-member `placed_at` line sync, and post-reveal live snapshots.

## Next-phase notes

- Call `Service.AutoLockVersusIfDue(ctx, slipID)` from `internal/refresh/grade.go` (Task 5) and `internal/web/slips.go` (Phase 4).
- `AddLeg`, `AddLegs`, and `UpdateLeg` now populate `leg.PickHitPct` on Versus slips automatically using cached game odds (falling back to implied probability).

## Commit

feat(slips): enforce Versus rules, ready, and auto-lock

Add pick-time Hit chance validation, pre-kickoff Ready toggles, idempotent kickoff auto-locking, and reveal-time edit guards to slips.Service while isolating per-member placed_at and suppressing opponent pick events. Copy schedule Mode and Rules in EnsureWeekSlips so recurring Versus slips inherit their configured rules.
