# Phase 1: Phase 1: Parse and store ESPN player jersey numbers

## Done

### Task 1: Decode `jersey` in `internal/ingest/espn/roster.go`, add migration…

- Added `Jersey string` to `espn.RosterPlayer` and decoded `jersey` in `internal/ingest/espn/roster.go` via `normalizeJersey` (trimmed, digits only, max 4 characters).
- Added migration `internal/db/migrations/0047_roster_jersey.sql` adding `jersey TEXT NOT NULL DEFAULT ''` to `roster_players`, and bumped expected schema version to `47` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Updated `db.RosterPlayer`, `rosterColumns`, `UpsertRosterPlayers`, and `scanRosterPlayer` in `internal/db/players.go`, and mapped `Jersey: p.Jersey` in `internal/refresh/research.go`.
- Added tests in `internal/ingest/espn/roster_test.go` (fixture values plus normalization edge cases), `internal/db/players_test.go` (insert, read, batch, team lookup, and update round-trips), and `internal/refresh/research_test.go` (roster sync persistence).
- Updated `docs/reference/schema.md` and `docs/reference/data-sources.md` for migration `0047_roster_jersey.sql` and `RosterPlayer.Jersey`.

### Task 2: Expose `PlayerJersey` in `internal/web` leg media and render `#NN` beneath player…

- Added `Jersey string` to `research.PlayerReport` (`internal/research/player.go`) and `web.PlayerResearchView` (`internal/web/research.go`).
- Added `PlayerJersey string` to `web.LegView` and populated it in `applyLegMedia` (`internal/web/slips.go`) from `db.RosterPlayer.Jersey` even when a headshot URL is absent.
- Updated `player-portrait` in `web/templates/media.html` to render a compact `#NN` badge (`data-player-jersey`) beneath portraits when `Jersey` is non-empty while keeping `data-media` on the image/fallback wrapper so `app.js` fallback logic continues to work unchanged.
- Passed `Jersey` across `/live`, slip hubs, versus board, share views, and player research in `web/templates/partials.html`, including a `#NN` tag beneath the team-logo fallback when a player leg has no headshot URL.
- Added jersey display and empty-omission assertions in `internal/web/research_test.go`, `internal/web/slips_test.go`, and `TestLivePageRendersPlayerJersey` in `internal/web/live_test.go`.

## Deviations

None.

## Open issues

### Task 1

None. Existing `roster_players` rows default to `''` until the next roster sync populates `jersey`.

### Task 2

Existing `roster_players` rows have empty `jersey` until the next roster refresh; those players omit the `#NN` badge cleanly.

## Next-phase notes

### Task 1

Thread `db.RosterPlayer.Jersey` into `internal/web` leg media as `PlayerJersey` and render `#NN` beneath player portraits/names on `/live`, slip hubs, and player research, omitting the tag when empty.

### Task 2

Phase 2 updates `/live` sorting, collapsible `<details>` slip cards, the alive/busted summary strip and `Alive only` toggle, `WON`-leg dimming, and `app.js` swap persistence. Keep `"Jersey" .PlayerJersey` and the team-logo jersey fallback when editing the live leg rows in `web/templates/partials.html`.

## Files touched

- `docs/reference/data-sources.md`
- `docs/reference/schema.md`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0047_roster_jersey.sql`
- `internal/db/players.go`
- `internal/db/players_test.go`
- `internal/ingest/espn/roster.go`
- `internal/ingest/espn/roster_test.go`
- `internal/refresh/research.go`
- `internal/refresh/research_test.go`
- `internal/research/player.go`
- `internal/web/live_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/media.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 600ms, mod 0s, lint 8.7s, test 6.5s, betterleaks 100ms; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
