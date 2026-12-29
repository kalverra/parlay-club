# Phase 2: Phase 2: Draft rules and commit/discard lifecycle in `internal/slips`

## Done

### Task 3: Allow `AddLeg`, `AddLegs`, `UpdateLeg`, and `DeleteLeg` on `SlipDraft` slips up to…

- Added `MaxDraftLegs = 20`, `ErrDraftNotCommitted`, `ErrDraftEmpty`, and `ErrNotDraft` in `internal/slips/rules.go`.
- Allowed `AddLeg`, `AddLegs`, `UpdateLeg`, and `DeleteLeg` on `db.SlipDraft` slips up to `MaxDraftLegs` via shared `legLimit` and `checkLegEditable` helpers, skipping `activity` entries and `clearPlacedForEdit`, emitting zero push notifications, and still publishing `slip:{id}` on the SSE hub.
- Guarded `Finalize`, `Reopen`, `SetPlaced`, `SetReady`, `Vote`, `SetLegResult`, `AddMember`, `RemoveMember`, `UpdateSlip`, and `UpdateSlipSettings` to return `ErrDraftNotCommitted` for `db.SlipDraft` slips.
- Updated `NextStep` and `Next.Label` in `internal/slips/next.go` with a `Draft bool` field so draft slips return `StepPick` with `Need = 0` and label `"Build your slip"` while upcoming (or empty) games exist, and `StepClosed` when no upcoming games remain.
- Added unit tests in `internal/slips/draft_test.go` covering the 20-leg cap, silent draft mutations, SSE publishes, kickoff/ownership checks, `ErrDraftNotCommitted` guards, and `NextStep` labels.

### Task 4: Implement `Service.CommitDraft` (inferring `legs_per_member`, custom `slip_games`, and…

- Added `Service.CommitDraft` in `internal/slips/rules.go` to promote a non-empty `db.SlipDraft` slip owned solely by `actorID` into `db.SlipOpen` or `db.SlipLocked`, enforcing `1..MaxDraftLegs` legs and checking `now.Before(game.Kickoff)` on every leg's distinct game (wrapping `ErrKickoffLocked` with the matchup).
- Inferred `slate_scope` as `db.SlateScopeCustom` with sorted distinct game IDs when any leg has a `game_id`, or `db.SlateScopeFullWeek` when all legs are unlinked.
- Added `nextDefaultSlipName` in `internal/slips/rules.go` to pick the first unused `"Week N"`, `"Week N #2"`, ... name when `name` is blank, wrote one activity entry (`"<Name> created this slip"` or `"<Name> created and locked this slip"`), and published `slip:{id}`.
- Added `Service.DiscardDraft` in `internal/slips/rules.go` to verify `db.SlipDraft` status and sole ownership before deleting the draft and publishing `slip:{id}`.
- Added unit tests in `internal/slips/draft_test.go` covering `OPEN`/`LOCKED` commits, inferred scope, default and explicit names, empty drafts, non-member/non-draft guards, duplicate names, kicked-off legs, and draft discard.

### Phase review fix

- Skipped `checkKickoff` in `Service.DeleteLeg` (`internal/slips/rules.go`) when `slip.Status == db.SlipDraft` so users can remove a kicked-off leg from a draft after `CommitDraft` rejects it with `ErrKickoffLocked`.
- Guarded `Service.RenameSlip` (`internal/slips/manage.go`) to return `ErrDraftNotCommitted` for `db.SlipDraft` slips so the reserved `__draft__:<userID>` name cannot be overwritten.
- Added `TestDraftDeleteKickedOffLegAndCommitRemaining` and a `RenameSlip` assertion in `TestDraftRejectsNonDraftMutations` (`internal/slips/draft_test.go`).
- Verified `go test ./internal/slips/...` passes.

## Deviations

### Task 3

- Added a `Draft bool` field to `slips.Next` so `Next.Label()` returns `"Build your slip"` for drafts without breaking the existing `"Adjust picks"` label for Versus slips with `StepPick` and `Need == 0`.

## Open issues

None.

## Next-phase notes

### Task 3

- `ErrDraftEmpty` and `ErrNotDraft` are already defined in `internal/slips/rules.go` for Task 4's `CommitDraft` and `DiscardDraft`.
- `db.Store.CommitDraftSlip` is ready to be called inside `Service.CommitDraft`.

### Task 4

- Phase 3 (`internal/web`) can wire `POST /slips/{id}/commit` directly to `Service.CommitDraft` and `POST /slips/{id}/discard` to `Service.DiscardDraft`.
- On `ErrKickoffLocked`, `ErrDraftEmpty`, `db.ErrSlipNameTaken`, or `ErrNotDraft`, handlers can re-render `#pick-tray` with status 422 using the returned error message (for kickoff locks it includes `AwayTeam @ HomeTeam`).

### Phase review fix

- Phase 3 can rely on `DeleteLeg` removing kicked-off legs from a draft without hitting `ErrKickoffLocked`, and `RenameSlip` rejecting drafts with `ErrDraftNotCommitted`.

## Files touched

- `internal/slips/draft_test.go`
- `internal/slips/manage.go`
- `internal/slips/next.go`
- `internal/slips/rules.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 11.6s, test 6.9s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
