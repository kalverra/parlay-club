## Done

- Added `internal/db/migrations/0026_slip_placed.sql` adding `slip_members.placed_at TEXT` and bumped schema version checks in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` to `26`.
- Added `PlacedAt *time.Time` to `db.SlipMember` and updated `Store.SlipMembers` to scan `m.placed_at`.
- Added `Store.SetSlipMemberPlaced` and `Store.ClearSlipPlaced` in `internal/db/slips.go`, sharing a `setSlipMemberTimestamp` helper with `SetSlipMemberLock`.
- Added `Store.LatestWagerForUser` in `internal/db/wagers.go`.
- Added `TestMigration0026SlipPlaced`, `TestSlipMembersReadsPlacedTimes`, `TestClearSlipPlaced`, and `TestLatestWagerForUser`.

## Deviations

- Retained `db.SlipMember.LockedAt` and `Store.SetSlipMemberLock` temporarily instead of removing them in Task 1, and documented the staged removal in `## Approach` of `changes/slip-finalize-and-placed/design.md` (keeping `## TODO` task text intact for `good-vibes --run` resume) so `internal/slips`, `internal/reminders`, `internal/web`, and `cmd/server` continue to compile and pass `go test -short ./...` and `golangci-lint` until Phase 3 migrates and removes the old symbols.

## Open issues

- `db.SlipMember.LockedAt` and `Store.SetSlipMemberLock` remain in `internal/db/slips.go` until Phase 3 removes the last callers in `internal/web`.

## Next-phase notes

- Task 2 can now build `Finalize`, `Reopen`, `SetPlaced`, `ClearSlipPlaced` on leg changes, and `SetWager` auto-place directly on `PlacedAt`, `SetSlipMemberPlaced`, and `ClearSlipPlaced` while keeping `StepLockIn`/`LockIn`/`Unlock`/`EventMemberLocked` until Phase 2 and Phase 3 migrate remaining callers.

## Commit

Add placed tracking and latest wager query in db

Track per-member bet placement separately from slip locking so slips can be finalized in one tap and reopened without losing who already placed. Also expose a user's most recent wager to prefill new wager forms.
