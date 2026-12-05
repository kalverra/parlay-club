## Done

- Added `buildNFLversePlayerAliases` in `internal/refresh/nflverse.go` to normalize and deduplicate `DisplayName`,
  `FirstName + LastName`, `CommonFirstName + LastName`, and `FootballName + LastName` per ESPN ID.
- Updated `syncNFLverse` to upsert `nflverse_player_aliases` inside the nflverse transaction, count alias changes in
  `changed`, and run `Store.BackfillCanonicalPlayers` after commit when `aliasChanged` is true.
- Added `(*db.Store).BackfillCanonicalPlayers` in `internal/db/canonical_backfill.go` so `refresh.Service` can run
  canonical backfill against the store's writer handle.
- Added `TestSyncNFLverseUpsertsAliasesAndReconcilesProps` in `internal/refresh/nflverse_test.go` verifying an unlinked
  `Chigoziem Okonkwo` prop reconciles to `Chig Okonkwo` (`4360635`, `WSH`) on sync and reruns are idempotent.

## Deviations

Added `(*db.Store).BackfillCanonicalPlayers` wrapping `backfillCanonicalPlayersTx` because `refresh.Service` holds
`*db.Store` without direct access to the unexported writer `*sql.DB`.

## Open issues

None.

## Next-phase notes

Task 6 can now wire `WithAliases` into `internal/refresh/research.go`, `internal/web/research.go`, and
`internal/replay/replay.go`, and update `docs/concepts/persistence.md`.

## Commit

feat(refresh): sync nflverse player name aliases

Upserting derived nflverse player name aliases during syncNFLverse and running canonical backfill when new aliases land
reconciles unlinked sportsbook props immediately without waiting for another odds fetch.
