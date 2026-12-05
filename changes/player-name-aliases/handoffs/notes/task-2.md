# Task 2

## Done

- Added `internal/db/migrations/0028_player_name_aliases.sql` creating `nflverse_player_aliases` keyed by
  `(espn_id, norm_name)` and `idx_nflverse_player_aliases_norm` on `norm_name`.
- Added `NFLversePlayerAlias`, `Store.UpsertNFLversePlayerAliases`, and `Store.NFLversePlayerAliasesForESPNIDs` to
  `internal/db/nflverse.go`.
- Updated `internal/db/migrate_test.go`, `internal/db/migrate_internal_test.go` (`TestMigration0002PreservesData`),
  `internal/sandbox/reset.go`, and `docs/reference/schema.md` for schema version 28 and `nflverse_player_aliases`.
- Added `TestMigration0028PlayerNameAliases` in `internal/db/migrate_test.go` and
  `TestUpsertNFLversePlayerAliasesIdempotentAndQuery` in `internal/db/nflverse_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`db.NFLversePlayerAlias`, `Store.UpsertNFLversePlayerAliases`, and `Store.NFLversePlayerAliasesForESPNIDs` are ready for
`BatchPlayerResolver.WithAliases` in Phase 2 and `syncNFLverse` in Phase 3.

## Commit

feat(db): add nflverse player name aliases table

Store normalized nflverse player name variants keyed by ESPN athlete ID so canonical player resolution can match
sportsbook nicknames and legal names without touching live ESPN roster data.
