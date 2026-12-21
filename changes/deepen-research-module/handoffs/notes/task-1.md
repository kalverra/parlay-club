## Done

- Created `internal/research/service.go` with `research.Service`, `New(store, now, logger)`, and shared game/team helpers.
- Created `internal/research/game.go` with `LoadGame` and domain types (`GameReport`, `TeamInjuries`, `Injury`, `PropMatch`, `RosterOption`) without `Initials`, URLs, or CSS classes.
- Created `internal/research/player_lines.go` with `LoadPlayerLines` and `ProbePlayerGame` covering standalone and slip-scoped player line loading, dual-book scoring, and board signals.
- Wired `Research *research.Service` into `web.Dependencies` and default initialization in `internal/web/routes.go`.
- Added unit tests in `internal/research/game_test.go` and `internal/research/player_lines_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 2 should switch `loadGameResearch` in `internal/web/research.go` and `loadStandaloneBody`, `loadSlipPlayer`, and `loadProps` in `internal/web/player.go` to delegate to `research.Service`, computing `Initials` in `web` when mapping `research.GameReport` to `GameResearchView`.
