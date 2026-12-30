# Phase 1: Phase 1: Ingest and store richer nflverse metrics and Next Gen Stats

## Done

### Task 1: Extend `internal/ingest/nflverse` (`player_stats.go`, `team_stats.go`…

- Extended `PlayerWeek`, `TeamWeek`, `SnapCount`, and `PlayerOpportunity` with optional-column parsing for air yards, YAC, explosive plays, interceptions, expected interceptions, sacks (including half-sacks), QB hits, solo/assist tackles, and defensive snaps.
- Added `internal/ingest/nflverse/nextgen.go` with `NextGenPassing`, `NextGenRushing`, and `NextGenReceiving`, filtering `ngs_{passing,rushing,receiving}.csv` to the requested season, `week > 0`, and regular/postseason rows while keeping blank/`NA`/`NaN` stat cells as `*float64(nil)`.
- Added saved 2026 Week 9 NGS fixtures, tests for parsed values, filtering, nullable cells, missing optional columns, and parser errors, and updated `docs/reference/data-sources.md` and the fixture README.

### Task 2: Add migration `internal/db/migrations/0051_research_advanced_stats.sql` with additive…

- Added migration `0051_research_advanced_stats.sql` with additive player/team stats columns and nullable `REAL` Next Gen Stats columns, and updated `internal/db/nflverse.go` structs, column lists, upserts, scanners, and `updated_at` change detection.
- Extended `NFLverseClient` and `syncNFLverse` to fetch `ngs_passing`, `ngs_rushing`, and `ngs_receiving` fail-soft with a warning per failed feed, and to merge NGS values onto existing player-week rows by `(espn_id, season, season_type, week_num)`.
- Mapped the new snap-count defensive fields, opportunity expected interceptions, player air yards/YAC/interceptions/sacks/explosives, and team sacks/pass-rush fields through the refresh builders.
- Added DB round-trip, migration 0051, refresh NGS merge/fail-soft, and test-fake coverage; updated `cmd/server` fake nflverse paths and migration version expectations.
- Updated `docs/reference/schema.md` for migration 0051, DDL columns, table summaries, and conventions.

### Phase review fix

- Changed `preserveUnavailableFeeds` to take `nflverseOptionalFeeds` and read availability flags inside, removing the positional boolean call site.
- Extended `TestSyncNFLverseFFOpportunityFailsSoftAndKeepsCarryShareCPOE` to cover fresh failure, recovery with seeded expected-opportunity values (including `ExpPassInts`), and preservation across a later feed failure.
- Kept stored expected-opportunity and Next Gen Stats columns intact whenever a fail-soft feed errors during sync.

## Deviations

### Task 2

- None.

## Open issues

### Task 2

- None.

## Next-phase notes

### Task 1

- New ingest struct fields ready for DB/refresh mapping: `PlayerWeek` adds `PassingAirYards`, `PassingYAC`, `PassingInterceptions`, `SacksSuffered`, `Passing20`, `Rushing20`, `ReceivingAirYards`, `ReceivingYAC`, `Receiving20`, `Receiving40`, `DefSacks` (`float64`), `DefQBHits`, `DefTacklesSolo`, `DefTackleAssists`; `TeamWeek` adds `SacksSuffered`, `DefSacks` (`float64`), `DefQBHits`; `SnapCount` adds `DefenseSnaps`, `DefensePct`; `PlayerOpportunity` adds `ExpPassInts`.
- Next Gen Stats rows are `NGSPassing`, `NGSRushing`, and `NGSReceiving`, keyed by `PlayerID` (GSIS), `Season`, `SeasonType`, and `Week`, with `Team` already mapped via `mapTeam`; all stat fields are `*float64` so missing values stay `NULL`.
- New optional CSV columns are missing-safe through `parseCSVWithOptional`; the unused `parseCSV` wrapper was removed. Task 2 should add the three NGS methods to the refresh client interface and fakes.
- Fixtures are `testdata/ngs_{passing,rushing,receiving}_2026.csv` (2026 Week 9 rows, fetched 2026-12-29). `docs/reference/schema.md` was not touched; that belongs to the DB task.

### Task 2

- New `db.NFLversePlayerWeek` fields ready for Phase 2: `DefenseSnaps`, `DefensePct`, `PassAirYards`, `PassYAC`, `PassInts`, `ExpPassInts`, `SacksSuffered`, `RecAirYards`, `RecYAC`, `Pass20`, `Rush20`, `Rec20`, `Rec40`, and nullable pointers `NGSTimeToThrow`, `NGSAggressiveness`, `NGSIntendedAirYards`, `NGSStackedBoxPct`, `NGSRYOEPerAtt`, `NGSRushEfficiency`, `NGSAvgSeparation`, `NGSAvgCushion`, `NGSYACAboveExp`.
- New `db.NFLverseTeamWeek` fields: `SacksSuffered`, `DefSacks`, `DefQBHits`.
- NGS rows only decorate existing player-week rows; unmatched GSIS IDs, off-season/preseason rows, and `week <= 0` aggregates are skipped. Nullable NGS columns round-trip as `nil`/`NULL`.
- Ingest structs also parse defensive box stats (`DefSacks`, `DefQBHits`, `DefTacklesSolo`, `DefTackleAssists`) that this migration intentionally does not persist, matching the design's additive column list.

### Phase review fix

Phase 2 can rely on nullable NGS columns and expected-opportunity fields surviving a transient feed error on a later sync.

## Files touched

- `cmd/server/main_test.go`
- `docs/reference/data-sources.md`
- `docs/reference/schema.md`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0051_research_advanced_stats.sql`
- `internal/db/nflverse.go`
- `internal/db/nflverse_test.go`
- `internal/ingest/nflverse/client.go`
- `internal/ingest/nflverse/nextgen.go`
- `internal/ingest/nflverse/nflverse_test.go`
- `internal/ingest/nflverse/opportunity.go`
- `internal/ingest/nflverse/player_stats.go`
- `internal/ingest/nflverse/snap_counts.go`
- `internal/ingest/nflverse/team_stats.go`
- `internal/ingest/nflverse/testdata/README.md`
- `internal/ingest/nflverse/testdata/ngs_passing_2026.csv`
- `internal/ingest/nflverse/testdata/ngs_receiving_2026.csv`
- `internal/ingest/nflverse/testdata/ngs_rushing_2026.csv`
- `internal/refresh/nflverse.go`
- `internal/refresh/nflverse_test.go`
- `internal/refresh/refresh.go`
- `internal/refresh/scheduler_test.go`
- `internal/research/player.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-3
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint 8.1s, test 6.6s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
