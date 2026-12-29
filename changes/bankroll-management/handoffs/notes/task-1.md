## Done

- Added migration `0046_bankroll.sql` creating private `bankroll_settings` and `bankroll_entries` tables, indexing them, and adding `wagers.created_at`/`updated_at` with empty defaults for pre-existing rows.
- Added `internal/db/bankroll.go` with per-user settings and ledger CRUD, ownership-scoped entry edits/deletes, first-entry `tracked_since` initialization, validation, and `UserWagersForBankroll` across all groups with slip mode/status/result, season, and own legs for Versus slips.
- Updated `UpsertWager` to stamp `created_at`/`updated_at` on insert, preserve `created_at` on conflict edits, and return the stored row; extended wager scans to read timestamps.
- Added `internal/db/bankroll_test.go` covering the 0045-to-0046 migration, settings and entry CRUD, cross-user ownership isolation, wager timestamp preservation, and cross-group Versus/Co-Op wager queries; updated migration tests for schema version 46.
- Updated `docs/reference/schema.md` for version 46, the new tables/DDL, wager timestamp columns, and bankroll privacy/cutoff conventions.

## Deviations

None.

## Open issues

- `UserWagersForBankroll` excludes `DRAFT` slips so uncommitted drafts never affect bankroll balance or limits.
- `UpsertWager` keeps its existing signature and stamps timestamps from wall-clock `time.Now()`; tests needing fixed timestamps can update rows directly or compare bounds.

## Next-phase notes

- `internal/bankroll` can read settings with `BankrollSettingsForUser` (returns `found=false` for unconfigured users) and save with `UpsertBankrollSettings`, which applies defaults for zero-value modes/periods and preserves the original `TrackedSince`.
- `CreateBankrollEntry` also creates `bankroll_settings` with `TrackedSince` at the first entry time when missing; `BankrollEntriesForUser` returns newest-first entries for ledger history.
- `BankrollWager` embeds `Wager` and exposes `Mode`, `Status`, `Result`, `Season`, and `OwnLegs` (`nil` for Co-Op, own legs in leg-ID order for Versus). Pre-0046 wagers have zero `CreatedAt`/`UpdatedAt` and empty DB strings, so reconcile only when `CreatedAt` is non-zero and not before `TrackedSince`.
- Store errors for handlers to map: `ErrBankrollEntryNotFound`, `ErrBankrollEntryInvalid`, `ErrBankrollEntryNoteTooLong`, `ErrBankrollSettingsInvalid`.

## Commit

feat(db): add bankroll storage and wager timestamps

Persist each player's private bankroll configuration and manual ledger and record wager creation timestamps so later balance and limit math can reconcile only wagers logged after tracking starts.
