## Done

- Captured the real completed 2026 Week 9 ESPN final scoreboard (`scoreboard_week9_final.json`), removed the three hand-edited stage scoreboards (`scoreboard_week9_live.json`, `scoreboard_week9_final_sunday.json`, `scoreboard_week9_complete.json`), and wired `internal/sandbox/registry.go` to derive `morning`, `early-loss`, and `all-clear` scoreboards in memory via `DeriveScoreboard`.
- Replaced the 9 synthesized outdoor weather fixtures with real unedited Open-Meteo archive captures for Week 9 kickoff windows, retaining `forecast_lumen.json` as captured.
- Added multi-game ESPN rosters, injury summaries, 12 player game logs, and roster-grounded prop boards across 4 additional Week 9 games (`401873045`, `401873043`, `401873049`, `401873050`) alongside the featured game (`401873038`) while keeping all labeled empty fallbacks.
- Updated `AllClearTime()` to `2026-11-09T05:00:00Z` (after Sunday Night Football and before Monday Night Football), updated `LegDefinitions()` (`LegBenPackersML`, `LegCleoFeaturedUnder`, `LegCleoPackersOver`) to match real Week 9 winning outcomes, and updated `internal/sandbox`, `cmd/server` tests, and `docs/reference/sandbox-replay.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `AllClearTime()` is `2026-11-09T05:00:00Z` and `MorningTime()` is `2026-11-08T13:00:00Z`; multi-week `SeedHistory` in Phase 2 should place prior weeks (`weeks 5–8` or `6–8`) strictly before Week 9's earliest kickoff (`2026-11-06T01:15:00Z`) and archive active-week pre-kickoff `odds:lines` and rosters at `MorningTime()`.
- Note that `LegBenEaglesML`, `LegCleoFeaturedOver`, and `LegCleoRamsOver` were renamed to `LegBenPackersML`, `LegCleoFeaturedUnder`, and `LegCleoPackersOver` in `internal/sandbox/seed.go` to match the real Week 9 winning legs.

## Commit

Replace Week 9 sandbox fixtures with real captures

Using real completed-week ESPN scoreboards, Open-Meteo archive weather, and multi-game rosters, summaries, game logs, and prop boards eliminates ~1.8 MB of hand-edited JSON and ensures local sandbox testing exercises real provider shapes and outcomes.
