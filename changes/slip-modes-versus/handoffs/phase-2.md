# Phase 2: Phase 2: Versus mutation service, pre-reveal privacy, and refresh/push safety

## Done

### Task 4: Extend `internal/slips/rules.go` (`AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`…

- Added Versus mutation sentinel errors (`ErrVersusLocked`, `ErrVersusNoManualLock`, `ErrVersusNoVotes`, `ErrVersusNotReady`, `ErrVersusOnly`) and `checkVersusOpen` / `loadVersusFairProbResolver` helpers in `internal/slips/rules.go`.
- Extended `AddLeg`, `AddLegs`, `UpdateLeg`, `DeleteLeg`, `AddMember`, `RemoveMember`, and `UpdateSlip` to reject Versus mutations once `IsVersusRevealed` is true, validate and persist `pick_hit_pct` via `ValidateVersusLegs` (using `analyzer.FairProbResolver` over `OddsForGames`), clear the actor's `ready_at` on `DeleteLeg`, and suppress `EventLegsAdded` on Versus slips.
- Scoped `clearPlacedForEdit` to `ClearSlipMemberPlaced` on Versus slips (no cross-member clearing or `EventSlipChangedAfterPlaced`), enabled pre-kickoff per-member `SetPlaced` once a player's Versus entry is valid, rejected `Vote`/`Finalize`/`Reopen` on Versus slips, and implemented `SetReady` and idempotent `AutoLockVersusIfDue`.
- Switched `slips.Store` and `EnsureWeekSlips` in `internal/slips/slips.go` to `CreateSlipWithOptions` so recurring schedules copy `Mode` and `Rules` into newly created slips.
- Added `internal/slips/versus_service_test.go` and updated `internal/slips/slips_test.go` (`fakeStore` and `TestEnsureWeekSlipsCopiesVersusModeAndRules`).

### Task 5: Update `internal/push/notify.go` (suppress `EventLegsAdded` and cross-member…

- Updated `internal/push/notify.go` to suppress `EventLegsAdded` and cross-member `EventSlipChangedAfterPlaced` notifications on Versus slips and emit `"Results are in for " + slip.Name` for graded Versus slips.
- Added `AutoLockVersusIfDue(ctx context.Context, slipID int64) error` to `refresh.SlipGrader` in `internal/refresh/refresh.go` and called it per affected slip before `AutoGradeLegs` in `internal/refresh/grade.go` (logging a warning on error so other slips in the batch still grade).
- Updated `syncSlipLegLines` in `internal/refresh/leg_lines.go` to check `placed_at` per member on Versus slips, freezing only legs belonging to members who already marked placed while syncing unplaced members' legs and preserving `pick_hit_pct` via `SyncLegLine`.
- Updated `internal/refresh/live_snapshots.go` to skip unrevealed Versus slips in both `recordLiveSnapshots` and `recordLiveSnapshotsForSlips` and omit the shared `LegID == nil` slip series on Versus slips post-reveal so only per-leg snapshots are recorded.
- Added unit tests in `internal/push/notify_test.go`, `internal/push/notify_internal_test.go`, `internal/refresh/grade_test.go`, `internal/refresh/leg_lines_test.go`, and `internal/refresh/live_snapshots_test.go`.

### Phase review fix

The worker wrote no notes.

## Deviations

### Task 4

- `SetReady` also checks `ErrVersusOnly` when called on a non-Versus slip so callers cannot toggle `ready_at` on Co-Op slips.
- `clearPlacedForEdit` now takes `slip db.Slip` instead of `slipID int64` so it can branch on `slip.Mode.IsVersus()`.
- `slips.Store` replaced `CreateSlip` with `CreateSlipWithOptions` since `fakeStore` in `internal/slips/slips_test.go` was the only non-`*db.Store` implementation.

## Open issues

### Task 4

- `internal/push/notify.go` and `internal/refresh/*` still need the Task 5 Versus guards for push copy, auto-lock on grade, per-member `placed_at` line sync, and post-reveal live snapshots.

### Task 5

- `internal/push/notify_internal_test.go` asserts `slipGradedMessage` directly because push request payloads are encrypted in `send_test.go`.

## Next-phase notes

### Task 4

- Call `Service.AutoLockVersusIfDue(ctx, slipID)` from `internal/refresh/grade.go` (Task 5) and `internal/web/slips.go` (Phase 4).
- `AddLeg`, `AddLegs`, and `UpdateLeg` now populate `leg.PickHitPct` on Versus slips automatically using cached game odds (falling back to implied probability).

### Task 5

- Phase 3 can wire Versus creation/schedules, mode badges, and viewer-scoped pick board rules on top of the push/refresh guards.
- Phase 4 should call `slips.Service.AutoLockVersusIfDue` on slip load alongside `internal/refresh/grade.go`.

## Files touched

- `internal/push/notify.go`
- `internal/push/notify_internal_test.go`
- `internal/push/notify_test.go`
- `internal/refresh/grade.go`
- `internal/refresh/grade_test.go`
- `internal/refresh/leg_lines.go`
- `internal/refresh/leg_lines_test.go`
- `internal/refresh/live_snapshots.go`
- `internal/refresh/live_snapshots_test.go`
- `internal/refresh/refresh.go`
- `internal/slips/rules.go`
- `internal/slips/slips.go`
- `internal/slips/slips_test.go`
- `internal/slips/versus_service_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, phase-2-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 8.2s, test 3.1s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 2
