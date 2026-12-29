## Done

- Added `Jersey string` to `espn.RosterPlayer` and decoded `jersey` in `internal/ingest/espn/roster.go` via `normalizeJersey` (trimmed, digits only, max 4 characters).
- Added migration `internal/db/migrations/0047_roster_jersey.sql` adding `jersey TEXT NOT NULL DEFAULT ''` to `roster_players`, and bumped expected schema version to `47` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Updated `db.RosterPlayer`, `rosterColumns`, `UpsertRosterPlayers`, and `scanRosterPlayer` in `internal/db/players.go`, and mapped `Jersey: p.Jersey` in `internal/refresh/research.go`.
- Added tests in `internal/ingest/espn/roster_test.go` (fixture values plus normalization edge cases), `internal/db/players_test.go` (insert, read, batch, team lookup, and update round-trips), and `internal/refresh/research_test.go` (roster sync persistence).
- Updated `docs/reference/schema.md` and `docs/reference/data-sources.md` for migration `0047_roster_jersey.sql` and `RosterPlayer.Jersey`.

## Deviations

None.

## Open issues

None. Existing `roster_players` rows default to `''` until the next roster sync populates `jersey`.

## Next-phase notes

Thread `db.RosterPlayer.Jersey` into `internal/web` leg media as `PlayerJersey` and render `#NN` beneath player portraits/names on `/live`, slip hubs, and player research, omitting the tag when empty.
