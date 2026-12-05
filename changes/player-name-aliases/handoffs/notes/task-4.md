## Done

- Updated `Store.ResolvePlayerMatch` in `internal/db/players.go` to load `nflverse_player_aliases` for the matchup's
  roster athlete IDs via `Store.NFLversePlayerAliasesForESPNIDs` and attach them to `db.BatchPlayerResolver` with
  `WithAliases`.
- Updated `loadBackfillState` in `internal/db/canonical_backfill.go` to load aliases via `loadNFLversePlayerAliasesTx`
  (returning `nil, nil` when `nflverse_player_aliases` does not yet exist, such as during migration
  `0013_canonical_players.sql`) and pass them to `WithAliases`.
- Added `TestResolvePlayerMatchWithAliases` and `TestBackfillCanonicalPlayersWithAliases` in
  `internal/db/players_test.go` verifying alias resolution, collision refusal, team-hinted resolution without unsafe
  caching, and idempotent canonicalization/deduplication of unlinked odds and slip legs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`Store.ResolvePlayerMatch` and `db.BackfillCanonicalPlayers` now resolve via `nflverse_player_aliases`, so Phase 3 can
wire `syncNFLverse` (`internal/refresh/nflverse.go`) to upsert aliases and trigger `db.BackfillCanonicalPlayers` when
`aliasChanged` is true.

## Commit

feat(db): load nflverse aliases in match and backfill

Store.ResolvePlayerMatch and BackfillCanonicalPlayers now include nflverse_player_aliases when constructing
BatchPlayerResolver. This allows unlinked sportsbook odds and slip legs using legal names or nicknames to canonicalize
to ESPN roster identities on lookup and during backfill.
