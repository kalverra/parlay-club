### Done

- Added migration `0051_research_advanced_stats.sql` with additive player/team stats columns and nullable `REAL` Next Gen Stats columns, and updated `internal/db/nflverse.go` structs, column lists, upserts, scanners, and `updated_at` change detection.
- Extended `NFLverseClient` and `syncNFLverse` to fetch `ngs_passing`, `ngs_rushing`, and `ngs_receiving` fail-soft with a warning per failed feed, and to merge NGS values onto existing player-week rows by `(espn_id, season, season_type, week_num)`.
- Mapped the new snap-count defensive fields, opportunity expected interceptions, player air yards/YAC/interceptions/sacks/explosives, and team sacks/pass-rush fields through the refresh builders.
- Added DB round-trip, migration 0051, refresh NGS merge/fail-soft, and test-fake coverage; updated `cmd/server` fake nflverse paths and migration version expectations.
- Updated `docs/reference/schema.md` for migration 0051, DDL columns, table summaries, and conventions.

### Deviations

- None.

### Open issues

- None.

### Next-phase notes

- New `db.NFLversePlayerWeek` fields ready for Phase 2: `DefenseSnaps`, `DefensePct`, `PassAirYards`, `PassYAC`, `PassInts`, `ExpPassInts`, `SacksSuffered`, `RecAirYards`, `RecYAC`, `Pass20`, `Rush20`, `Rec20`, `Rec40`, and nullable pointers `NGSTimeToThrow`, `NGSAggressiveness`, `NGSIntendedAirYards`, `NGSStackedBoxPct`, `NGSRYOEPerAtt`, `NGSRushEfficiency`, `NGSAvgSeparation`, `NGSAvgCushion`, `NGSYACAboveExp`.
- New `db.NFLverseTeamWeek` fields: `SacksSuffered`, `DefSacks`, `DefQBHits`.
- NGS rows only decorate existing player-week rows; unmatched GSIS IDs, off-season/preseason rows, and `week <= 0` aggregates are skipped. Nullable NGS columns round-trip as `nil`/`NULL`.
- Ingest structs also parse defensive box stats (`DefSacks`, `DefQBHits`, `DefTacklesSolo`, `DefTackleAssists`) that this migration intentionally does not persist, matching the design's additive column list.

### Commit

feat(nflverse): Persist advanced stats and NGS

Research pages need air yards, YAC, explosive plays, defensive snaps, and Next Gen Stats stored beside existing nflverse weekly rows. The sync stays fail-soft so a missing or broken NGS feed never blocks core weekly stats, and nullable NGS columns preserve missing low-volume weeks instead of writing zeroes.
