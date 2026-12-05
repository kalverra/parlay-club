# Task 6

## Done

- Added `db.RosterAthleteIDs` in `internal/db/canonical_players.go` to extract ESPN athlete IDs from preloaded roster
  slices without duplicating loops across callers.
- Loaded `nflverse_player_aliases` via `NFLversePlayerAliasesForESPNIDs` and passed them to
  `BatchPlayerResolver.WithAliases` in `internal/refresh/research.go`, `internal/web/research.go`, and
  `internal/replay/replay.go`.
- Checked `docs/concepts/persistence.md`; it covers SQLite configuration, Litestream replication, and sandbox
  persistence without describing player identity resolution, so no doc update was needed.
- Added `TestResearchBetAliasMatchedPropRendersFullPlayerResearch` in `internal/web/research_test.go` verifying an
  alias-matched prop (`Chigoziem Okonkwo` -> `Chig Okonkwo`, `4360635`) canonicalizes on backfill, surfaces on
  `/research`, and renders portrait, `TE` position, and `Last 5 Games` context on `/research/bet`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(research): wire nflverse aliases into resolver callers

Prop ingestion, game research, and archive replay now preload nflverse name aliases so sportsbook legal or nickname
variants match canonical ESPN roster players everywhere. An end-to-end test confirms /research/bet renders full player
research for an alias-matched prop.
