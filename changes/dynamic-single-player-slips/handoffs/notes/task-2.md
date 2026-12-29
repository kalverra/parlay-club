## Done

- Added `SlipDraft`, `SlipStatus.IsEditable`, `MaxCoOpLegsPerMember` (5), `MaxSlipLegsPerMember` (20), and `DraftSlipName` in `internal/db/slips.go`.
- Added `Store.DraftSlipForWeek`, `Store.FindOrCreateDraftSlip`, and `Store.CommitDraftSlip` in `internal/db/slips.go` for idempotent draft creation and atomic promotion to `OPEN`/`LOCKED` with `legs_per_member` up to 20 and custom `slip_games`.
- Excluded `DRAFT` slips from `SlipsForWeek`, `SlipsWithLegsForWeek` (when `status == ""`), `SlipIDsForWeek`, `NewestSlipForWeek`, `RecentSlipsForGroup`, `PreviousSlip`, `EnsureSlipShareToken` (returns `ErrSlipStatusInvalid`), `SlipByShareToken`, `record.go`'s `seasons`, and `LiveGameIDsWithSlipLegs`.
- Updated `Store.PruneSettledWeeks` (`internal/db/games.go`) to delete `DRAFT` slips from prior all-`FINAL` weeks, and updated `docs/reference/schema.md` for migration `0045`, `legs_per_member` range `1..20`, and `DRAFT` semantics.
- Added `internal/db/draft_slips_test.go` covering draft lifecycle helpers, `CommitDraftSlip` validation/commits, query exclusions across listing/reminders/live/Record Book/share tokens, and `PruneSettledWeeks`.

## Deviations

- Also excluded `DRAFT` slips from `Store.seasons` (`internal/db/record.go` when `gradedOnly` is false), `Store.SlipByShareToken` (`internal/db/slips.go`), and `Store.LiveGameIDsWithSlipLegs` (`internal/db/games.go`) so draft legs cannot pollute Record Book season pickers, share lookups, or live-game polling.
- `Store.CommitDraftSlip` wraps `ErrLegsPerMemberRange` when `legsPerMember` is outside `1..MaxSlipLegsPerMember` instead of introducing a new sentinel error.

## Open issues

None.

## Next-phase notes

- `internal/slips` can now build on `db.SlipDraft`, `db.SlipStatus.IsEditable()`, `db.MaxSlipLegsPerMember`, and `Store.CommitDraftSlip`.
- `db.Store.CreateSlipWithOptions` and `db.Store.UpdateSlip` remain capped at `db.MaxCoOpLegsPerMember` (5); `CommitDraftSlip` enforces `1..db.MaxSlipLegsPerMember` (20).
