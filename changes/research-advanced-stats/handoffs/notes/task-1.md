## Done

- Extended `PlayerWeek`, `TeamWeek`, `SnapCount`, and `PlayerOpportunity` with optional-column parsing for air yards, YAC, explosive plays, interceptions, expected interceptions, sacks (including half-sacks), QB hits, solo/assist tackles, and defensive snaps.
- Added `internal/ingest/nflverse/nextgen.go` with `NextGenPassing`, `NextGenRushing`, and `NextGenReceiving`, filtering `ngs_{passing,rushing,receiving}.csv` to the requested season, `week > 0`, and regular/postseason rows while keeping blank/`NA`/`NaN` stat cells as `*float64(nil)`.
- Added saved 2026 Week 9 NGS fixtures, tests for parsed values, filtering, nullable cells, missing optional columns, and parser errors, and updated `docs/reference/data-sources.md` and the fixture README.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- New ingest struct fields ready for DB/refresh mapping: `PlayerWeek` adds `PassingAirYards`, `PassingYAC`, `PassingInterceptions`, `SacksSuffered`, `Passing20`, `Rushing20`, `ReceivingAirYards`, `ReceivingYAC`, `Receiving20`, `Receiving40`, `DefSacks` (`float64`), `DefQBHits`, `DefTacklesSolo`, `DefTackleAssists`; `TeamWeek` adds `SacksSuffered`, `DefSacks` (`float64`), `DefQBHits`; `SnapCount` adds `DefenseSnaps`, `DefensePct`; `PlayerOpportunity` adds `ExpPassInts`.
- Next Gen Stats rows are `NGSPassing`, `NGSRushing`, and `NGSReceiving`, keyed by `PlayerID` (GSIS), `Season`, `SeasonType`, and `Week`, with `Team` already mapped via `mapTeam`; all stat fields are `*float64` so missing values stay `NULL`.
- New optional CSV columns are missing-safe through `parseCSVWithOptional`; the unused `parseCSV` wrapper was removed. Task 2 should add the three NGS methods to the refresh client interface and fakes.
- Fixtures are `testdata/ngs_{passing,rushing,receiving}_2026.csv` (2026 Week 9 rows, fetched 2026-12-29). `docs/reference/schema.md` was not touched; that belongs to the DB task.

## Commit

feat(nflverse): parse advanced stats and NGS

Research needs air yards, YAC, explosive plays, defensive snaps, pass-rush counts, expected interceptions, and Next Gen Stats without blocking the core weekly feed.
