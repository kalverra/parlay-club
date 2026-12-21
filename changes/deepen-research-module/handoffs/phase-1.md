# Phase 1: Phase 1: Scaffold internal/research with Game research and Player lines

## Done

### Task 1: Create `internal/research` (`service.go`, `game.go`, `player_lines.go`) with `Service`…

- Created `internal/research/service.go` with `research.Service`, `New(store, now, logger)`, and shared game/team helpers.
- Created `internal/research/game.go` with `LoadGame` and domain types (`GameReport`, `TeamInjuries`, `Injury`, `PropMatch`, `RosterOption`) without `Initials`, URLs, or CSS classes.
- Created `internal/research/player_lines.go` with `LoadPlayerLines` and `ProbePlayerGame` covering standalone and slip-scoped player line loading, dual-book scoring, and board signals.
- Wired `Research *research.Service` into `web.Dependencies` and default initialization in `internal/web/routes.go`.
- Added unit tests in `internal/research/game_test.go` and `internal/research/player_lines_test.go`.

### Task 2: Switch `loadGameResearch` in `internal/web/research.go` and `loadStandaloneBody`…

- Added `researchService()` helpers on `researchHandlers` (`internal/web/research.go`) and `playerHandlers` (`internal/web/player.go`) using `h.deps.Research` with a fallback to `research.New(h.deps.Store, h.deps.Now, h.deps.Logger)`.
- Switched `loadGameResearch` in `internal/web/research.go` to delegate to `research.Service.LoadGame` and added `gameResearchViewFromReport` to map `research.GameReport` to `GameResearchView` (computing `Initials` for injuries and matched prop players in `web`).
- Removed the now-unused `buildInjuryViews`, `gameTeamName`, and `gameTeamLogo` helpers from `internal/web/research.go`.
- Switched `loadStandaloneBody`, `loadSlipPlayer`, and `loadProps` in `internal/web/player.go` to delegate to `research.Service.LoadPlayerLines` and `research.Service.ProbePlayerGame`, reusing `report.AllGames` and `report.Rows` when building `PickDockView`.
- Removed the now-unused `boardSignalsForPlayer` helper and unused imports (`analyzer`, `slips`, `time`) from `internal/web/player.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

Task 2 should switch `loadGameResearch` in `internal/web/research.go` and `loadStandaloneBody`, `loadSlipPlayer`, and `loadProps` in `internal/web/player.go` to delegate to `research.Service`, computing `Initials` in `web` when mapping `research.GameReport` to `GameResearchView`.

### Task 2

Phase 2 can reuse `h.researchService()` in `internal/web/research.go` when switching `loadPlayerResearch` to `research.Service.LoadPlayer`.

## Files touched

- `internal/research/game.go`
- `internal/research/game_test.go`
- `internal/research/player_lines.go`
- `internal/research/player_lines_test.go`
- `internal/research/service.go`
- `internal/web/player.go`
- `internal/web/research.go`
- `internal/web/routes.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint 4.2s, test 2.7s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
