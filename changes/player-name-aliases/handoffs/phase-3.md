# Phase 3: Phase 3: Sync aliases in nflverse refresh and wire resolver callers

## Done

### Task 5: Derive and upsert `[]db.NFLversePlayerAlias` in `internal/refresh/nflverse.go` (`syncNFLverse`), trigger `db.BackfillCanonicalPlayers` when `aliasChanged` is true, and add tests in `internal/refresh/nflverse_test.go` verifying an unlinked `Chigoziem Okonkwo` prop reconciles to `Chig Okonkwo` (`4360635`) on sync.

- Added `buildNFLversePlayerAliases` in `internal/refresh/nflverse.go` to normalize and deduplicate `DisplayName`, `FirstName + LastName`, `CommonFirstName + LastName`, and `FootballName + LastName` per ESPN ID.
- Updated `syncNFLverse` to upsert `nflverse_player_aliases` inside the nflverse transaction, count alias changes in `changed`, and run `Store.BackfillCanonicalPlayers` after commit when `aliasChanged` is true.
- Added `(*db.Store).BackfillCanonicalPlayers` in `internal/db/canonical_backfill.go` so `refresh.Service` can run canonical backfill against the store's writer handle.
- Added `TestSyncNFLverseUpsertsAliasesAndReconcilesProps` in `internal/refresh/nflverse_test.go` verifying an unlinked `Chigoziem Okonkwo` prop reconciles to `Chig Okonkwo` (`4360635`, `WSH`) on sync and reruns are idempotent.

### Task 6: Load aliases for roster athlete IDs in `internal/refresh/research.go`, `internal/web/research.go`, and `internal/replay/replay.go`, update `docs/concepts/persistence.md` (if it describes player identity resolution), and add an end-to-end test verifying `/research/bet` renders full player research for an alias-matched prop.

- Added `db.RosterAthleteIDs` in `internal/db/canonical_players.go` to extract ESPN athlete IDs from preloaded roster slices without duplicating loops across callers.
- Loaded `nflverse_player_aliases` via `NFLversePlayerAliasesForESPNIDs` and passed them to `BatchPlayerResolver.WithAliases` in `internal/refresh/research.go`, `internal/web/research.go`, and `internal/replay/replay.go`.
- Checked `docs/concepts/persistence.md`; it covers SQLite configuration, Litestream replication, and sandbox persistence without describing player identity resolution, so no doc update was needed.
- Added `TestResearchBetAliasMatchedPropRendersFullPlayerResearch` in `internal/web/research_test.go` verifying an alias-matched prop (`Chigoziem Okonkwo` -> `Chig Okonkwo`, `4360635`) canonicalizes on backfill, surfaces on `/research`, and renders portrait, `TE` position, and `Last 5 Games` context on `/research/bet`.

## Deviations

### Task 5

Added `(*db.Store).BackfillCanonicalPlayers` wrapping `backfillCanonicalPlayersTx` because `refresh.Service` holds `*db.Store` without direct access to the unexported writer `*sql.DB`.

## Open issues

None.

## Next-phase notes

### Task 5

Task 6 can now wire `WithAliases` into `internal/refresh/research.go`, `internal/web/research.go`, and `internal/replay/replay.go`, and update `docs/concepts/persistence.md`.

## Files touched

- `internal/db/canonical_backfill.go`
- `internal/db/canonical_players.go`
- `internal/refresh/nflverse.go`
- `internal/refresh/nflverse_test.go`
- `internal/refresh/research.go`
- `internal/replay/replay.go`
- `internal/web/research.go`
- `internal/web/research_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: generate 600ms, lint reused, changed: internal/web/research.go, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
