# Phase 2 Fix Note

## Done

- Skipped `checkKickoff` in `Service.DeleteLeg` (`internal/slips/rules.go`) when `slip.Status == db.SlipDraft` so users can remove a kicked-off leg from a draft after `CommitDraft` rejects it with `ErrKickoffLocked`.
- Guarded `Service.RenameSlip` (`internal/slips/manage.go`) to return `ErrDraftNotCommitted` for `db.SlipDraft` slips so the reserved `__draft__:<userID>` name cannot be overwritten.
- Added `TestDraftDeleteKickedOffLegAndCommitRemaining` and a `RenameSlip` assertion in `TestDraftRejectsNonDraftMutations` (`internal/slips/draft_test.go`).
- Verified `go test ./internal/slips/...` passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 can rely on `DeleteLeg` removing kicked-off legs from a draft without hitting `ErrKickoffLocked`, and `RenameSlip` rejecting drafts with `ErrDraftNotCommitted`.

## Commit

fix(slips): allow deleting kicked-off draft legs and block draft rename

Users need to remove legs that kicked off before committing a draft, otherwise the draft becomes stranded. Blocking RenameSlip on drafts keeps the reserved draft lookup name intact.
