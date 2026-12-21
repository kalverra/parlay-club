## Done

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

Phase 2 can reuse `h.researchService()` in `internal/web/research.go` when switching `loadPlayerResearch` to `research.Service.LoadPlayer`.
