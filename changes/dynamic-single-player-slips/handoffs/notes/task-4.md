## Done

- Added `Service.CommitDraft` in `internal/slips/rules.go` to promote a non-empty `db.SlipDraft` slip owned solely by `actorID` into `db.SlipOpen` or `db.SlipLocked`, enforcing `1..MaxDraftLegs` legs and checking `now.Before(game.Kickoff)` on every leg's distinct game (wrapping `ErrKickoffLocked` with the matchup).
- Inferred `slate_scope` as `db.SlateScopeCustom` with sorted distinct game IDs when any leg has a `game_id`, or `db.SlateScopeFullWeek` when all legs are unlinked.
- Added `nextDefaultSlipName` in `internal/slips/rules.go` to pick the first unused `"Week N"`, `"Week N #2"`, ... name when `name` is blank, wrote one activity entry (`"<Name> created this slip"` or `"<Name> created and locked this slip"`), and published `slip:{id}`.
- Added `Service.DiscardDraft` in `internal/slips/rules.go` to verify `db.SlipDraft` status and sole ownership before deleting the draft and publishing `slip:{id}`.
- Added unit tests in `internal/slips/draft_test.go` covering `OPEN`/`LOCKED` commits, inferred scope, default and explicit names, empty drafts, non-member/non-draft guards, duplicate names, kicked-off legs, and draft discard.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 3 (`internal/web`) can wire `POST /slips/{id}/commit` directly to `Service.CommitDraft` and `POST /slips/{id}/discard` to `Service.DiscardDraft`.
- On `ErrKickoffLocked`, `ErrDraftEmpty`, `db.ErrSlipNameTaken`, or `ErrNotDraft`, handlers can re-render `#pick-tray` with status 422 using the returned error message (for kickoff locks it includes `AwayTeam @ HomeTeam`).

## Commit

feat(slips): add CommitDraft and DiscardDraft

Lets solo users turn an uncommitted draft slip into a named open or locked Single-Player slip with inferred scope and leg count, or discard it cleanly, while blocking empty drafts, duplicate names, and kicked-off legs.
