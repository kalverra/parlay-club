# Phase 1: Phase 1: Ingest ESPN remaining timeouts and add timeout-aware Q4 bleed

## Done

### Task 1: Add `internal/db/migrations/0036_game_timeouts.sql` (`home_timeouts`, `away_timeouts`…

- Added `internal/db/migrations/0037_game_timeouts.sql` with nullable `home_timeouts` and `away_timeouts` columns on `games`, and updated `internal/db/games.go` and `internal/refresh/sources.go` to persist and scan both fields.
- Updated `internal/ingest/espn/scoreboard.go` to parse `homeTimeouts` and `awayTimeouts` from live `situation` payloads, clamping values to `0..3` and leaving them `nil` for scheduled/final games.
- Updated `effectiveRemainingFraction` in `internal/progress/situation.go` to start one-score Q4 victory-formation bleed earlier when the trailing defense has 0 (`120s -> 95s`) or 1 (`95s -> 65s`) timeouts remaining, falling back to `75s -> 40s` when 2+ or `nil`.
- Updated `docs/reference/schema.md` and added fixture/unit tests in `internal/ingest/espn/scoreboard_test.go`, `internal/db/games_test.go`, and `internal/progress/situation_test.go`.
- Dropped an unused `progress.SlipProgress` return value from `buildLiveProbSamples` in `internal/refresh/live_snapshots.go` (and updated `internal/refresh/live_snapshots_test.go`) to clear a pre-existing `unparam` lint issue.

## Deviations

### Task 1

- Created `internal/db/migrations/0037_game_timeouts.sql` instead of `0036_game_timeouts.sql` because `0036_live_prob_event_note.sql` already exists at version 36, and updated `latestSchemaVersion` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` to 37.

## Open issues

None.

## Next-phase notes

### Task 1

- `db.Game.HomeTimeouts` and `db.Game.AwayTimeouts` are populated on live scoreboard refreshes and cleared on `FINAL`; Phase 2 and Phase 3 can use them without further schema changes.

## Files touched

- `docs/reference/schema.md`
- `internal/db/games.go`
- `internal/db/games_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0037_game_timeouts.sql`
- `internal/ingest/espn/scoreboard.go`
- `internal/ingest/espn/scoreboard_test.go`
- `internal/progress/situation.go`
- `internal/progress/situation_test.go`
- `internal/refresh/live_snapshots.go`
- `internal/refresh/live_snapshots_test.go`
- `internal/refresh/sources.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix changed: docs/reference/schema.md, generate 700ms, format reused, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
