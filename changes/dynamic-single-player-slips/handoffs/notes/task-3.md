## Done

- Added `MaxDraftLegs = 20`, `ErrDraftNotCommitted`, `ErrDraftEmpty`, and `ErrNotDraft` in `internal/slips/rules.go`.
- Allowed `AddLeg`, `AddLegs`, `UpdateLeg`, and `DeleteLeg` on `db.SlipDraft` slips up to `MaxDraftLegs` via shared `legLimit` and `checkLegEditable` helpers, skipping `activity` entries and `clearPlacedForEdit`, emitting zero push notifications, and still publishing `slip:{id}` on the SSE hub.
- Guarded `Finalize`, `Reopen`, `SetPlaced`, `SetReady`, `Vote`, `SetLegResult`, `AddMember`, `RemoveMember`, `UpdateSlip`, and `UpdateSlipSettings` to return `ErrDraftNotCommitted` for `db.SlipDraft` slips.
- Updated `NextStep` and `Next.Label` in `internal/slips/next.go` with a `Draft bool` field so draft slips return `StepPick` with `Need = 0` and label `"Build your slip"` while upcoming (or empty) games exist, and `StepClosed` when no upcoming games remain.
- Added unit tests in `internal/slips/draft_test.go` covering the 20-leg cap, silent draft mutations, SSE publishes, kickoff/ownership checks, `ErrDraftNotCommitted` guards, and `NextStep` labels.

## Deviations

- Added a `Draft bool` field to `slips.Next` so `Next.Label()` returns `"Build your slip"` for drafts without breaking the existing `"Adjust picks"` label for Versus slips with `StepPick` and `Need == 0`.

## Open issues

None.

## Next-phase notes

- `ErrDraftEmpty` and `ErrNotDraft` are already defined in `internal/slips/rules.go` for Task 4's `CommitDraft` and `DiscardDraft`.
- `db.Store.CommitDraftSlip` is ready to be called inside `Service.CommitDraft`.
