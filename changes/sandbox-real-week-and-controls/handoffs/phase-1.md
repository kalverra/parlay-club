# Phase 1: Phase 1: Real completed-week fixtures and deterministic stage derivation

## Done

### Task 1: Add `internal/sandbox/derive.go` with `DeriveScoreboard` to build `morning`, `early-loss`, and `all-clear` scoreboards deterministically from a real captured final ESPN scoreboard, with unit tests covering status transitions, linescore-derived live scores, and byte-identical `sunday-complete` output.

- Added `DeriveScoreboard` in `internal/sandbox/derive.go` to derive `morning`, `early-loss`, and `all-clear` ESPN scoreboards deterministically from a captured final scoreboard JSON while returning a byte-identical clone for `sunday-complete`.
- Preserved top-level provider metadata, teams, venues, broadcasts, and JSON number formatting via `json.Decoder.UseNumber()`.
- Derived `early-loss` Q3 live scores and truncated `linescores` from periods 1–3, and cleared `winner` flags and `linescores` on scheduled or in-progress games.
- Added unit tests in `internal/sandbox/derive_test.go` covering `sunday-complete` byte identity, `morning` / `early-loss` / `all-clear` status transitions through `espn.Client.Scoreboard`, linescore-derived live scores, determinism, and invalid input handling.

### Task 2: Replace the hand-edited Week 9 sandbox fixtures with real completed-week captures (final ESPN scoreboard, pre-kickoff game lines, outdoor weather, nflverse CSVs, and multi-game prop boards, rosters, injury summaries, and player game logs while retaining labeled empty fallbacks), update `internal/sandbox` registry, clock, seed legs, and stage plans to match, and verify all four stages end to end in `internal/sandbox` and `cmd/server` tests.

- Captured the real completed 2026 Week 9 ESPN final scoreboard (`scoreboard_week9_final.json`), removed the three hand-edited stage scoreboards (`scoreboard_week9_live.json`, `scoreboard_week9_final_sunday.json`, `scoreboard_week9_complete.json`), and wired `internal/sandbox/registry.go` to derive `morning`, `early-loss`, and `all-clear` scoreboards in memory via `DeriveScoreboard`.
- Replaced the 9 synthesized outdoor weather fixtures with real unedited Open-Meteo archive captures for Week 9 kickoff windows, retaining `forecast_lumen.json` as captured.
- Added multi-game ESPN rosters, injury summaries, 12 player game logs, and roster-grounded prop boards across 4 additional Week 9 games (`401873045`, `401873043`, `401873049`, `401873050`) alongside the featured game (`401873038`) while keeping all labeled empty fallbacks.
- Updated `AllClearTime()` to `2026-11-09T05:00:00Z` (after Sunday Night Football and before Monday Night Football), updated `LegDefinitions()` (`LegBenPackersML`, `LegCleoFeaturedUnder`, `LegCleoPackersOver`) to match real Week 9 winning outcomes, and updated `internal/sandbox`, `cmd/server` tests, and `docs/reference/sandbox-replay.md`.

### Task 3: Docs: update `docs/reference/sandbox-replay.md` and `internal/ingest/*/testdata/README.md` with the new completed-week fixture provenance and deterministic stage derivation.

- Updated [docs/reference/sandbox-replay.md](docs/reference/sandbox-replay.md) to document `DeriveScoreboard` in `internal/sandbox/derive.go`, the 15-game completed Week 9 slate, the five covered Week 9 games (prop boards, 10 team rosters, 5 summaries, and 16 player game logs), the 10 real Open-Meteo captures, and the updated empty fallback and test descriptions.
- Updated [internal/ingest/espn/testdata/README.md](internal/ingest/espn/testdata/README.md) so empty fallback descriptions (`roster_empty.json`, `summary_empty.json`, `gamelog_empty.json`) reflect the five covered Week 9 games and 16 captured prop-board athletes.
- Verified `internal/ingest/{odds,weather,nflverse}/testdata/README.md` already document all current fixtures and their provenance, and ran `good-vibes docs lint` with zero errors or warnings on `docs/reference/sandbox-replay.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

`DeriveScoreboard` classifies `early-loss` and `all-clear` events relative to the supplied `clock` (`kickoff.After(clock)` is scheduled; for `early-loss`, `clock.Sub(kickoff) < 4h` is live at Q3 and older games stay final), so `AllClearTime()` for the real captured week should be set after Sunday Night Football's kickoff and before Monday Night Football's kickoff.

### Task 2

- `AllClearTime()` is `2026-11-09T05:00:00Z` and `MorningTime()` is `2026-11-08T13:00:00Z`; multi-week `SeedHistory` in Phase 2 should place prior weeks (`weeks 5–8` or `6–8`) strictly before Week 9's earliest kickoff (`2026-11-06T01:15:00Z`) and archive active-week pre-kickoff `odds:lines` and rosters at `MorningTime()`.
- Note that `LegBenEaglesML`, `LegCleoFeaturedOver`, and `LegCleoRamsOver` were renamed to `LegBenPackersML`, `LegCleoFeaturedUnder`, and `LegCleoPackersOver` in `internal/sandbox/seed.go` to match the real Week 9 winning legs.

### Task 3

Phase 2 (`SeedHistory` in `internal/sandbox/history.go`) should document any newly seeded Record Book fixtures or archive behavior in `docs/reference/sandbox-replay.md` when implemented.

## Files touched

- `cmd/server/sandbox_test.go`
- `docs/reference/sandbox-replay.md`
- `internal/ingest/espn/testdata/README.md`
- `internal/ingest/espn/testdata/gamelog_daniels.json`
- `internal/ingest/espn/testdata/gamelog_hall.json`
- `internal/ingest/espn/testdata/gamelog_love.json`
- `internal/ingest/espn/testdata/gamelog_mahomes.json`
- `internal/ingest/espn/testdata/gamelog_maye.json`
- `internal/ingest/espn/testdata/gamelog_mayfield.json`
- `internal/ingest/espn/testdata/gamelog_nacua.json`
- `internal/ingest/espn/testdata/gamelog_odunze.json`
- `internal/ingest/espn/testdata/gamelog_rice.json`
- `internal/ingest/espn/testdata/gamelog_stafford.json`
- `internal/ingest/espn/testdata/gamelog_watson.json`
- `internal/ingest/espn/testdata/gamelog_williams.json`
- `internal/ingest/espn/testdata/roster_chi.json`
- `internal/ingest/espn/testdata/roster_gb.json`
- `internal/ingest/espn/testdata/roster_kc.json`
- `internal/ingest/espn/testdata/roster_lar.json`
- `internal/ingest/espn/testdata/roster_ne.json`
- `internal/ingest/espn/testdata/roster_nyj.json`
- `internal/ingest/espn/testdata/roster_tb.json`
- `internal/ingest/espn/testdata/roster_wsh.json`
- `internal/ingest/espn/testdata/scoreboard_week9_complete.json`
- `internal/ingest/espn/testdata/scoreboard_week9_final.json`
- `internal/ingest/espn/testdata/scoreboard_week9_final_sunday.json`
- `internal/ingest/espn/testdata/scoreboard_week9_live.json`
- `internal/ingest/espn/testdata/summary_401873043.json`
- `internal/ingest/espn/testdata/summary_401873045.json`
- `internal/ingest/espn/testdata/summary_401873049.json`
- `internal/ingest/espn/testdata/summary_401873050.json`
- `internal/ingest/odds/testdata/README.md`
- `internal/ingest/odds/testdata/props_401873043.json`
- `internal/ingest/odds/testdata/props_401873045.json`
- `internal/ingest/odds/testdata/props_401873049.json`
- `internal/ingest/odds/testdata/props_401873050.json`
- `internal/ingest/weather/testdata/README.md`
- `internal/ingest/weather/testdata/forecast_arrowhead.json`
- `internal/ingest/weather/testdata/forecast_bank_of_america.json`
- `internal/ingest/weather/testdata/forecast_gillette.json`
- `internal/ingest/weather/testdata/forecast_hard_rock.json`
- `internal/ingest/weather/testdata/forecast_levis.json`
- `internal/ingest/weather/testdata/forecast_lincoln_financial.json`
- `internal/ingest/weather/testdata/forecast_northwest.json`
- `internal/ingest/weather/testdata/forecast_sofi.json`
- `internal/ingest/weather/testdata/forecast_soldier.json`
- `internal/sandbox/derive.go`
- `internal/sandbox/derive_test.go`
- `internal/sandbox/registry.go`
- `internal/sandbox/sandbox_test.go`
- `internal/sandbox/scenario.go`
- `internal/sandbox/seed.go`
- `web/static/app.css`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: generate 400ms, test 400ms; skipped: lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
