---
slug: research-advanced-stats
run: 20261230-044448-research-advanced-stats
outcome: done
generated: 2026-12-30T05:30:55Z
---

# Run summary: research-advanced-stats

## Outcome

- Status: done
- Branch: research-advanced-stats
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 2
- Duration: 18m4s
- Cost: $2.20
- Fresh input tokens: 900384
- Cache read tokens: 46045798
- Cache write tokens: 0
- Output tokens: 184193

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 26185247 | $2.04 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 20945128 | $0.16 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 6m6s | 34% |
| Worker commands | 1m23s | 8% |
| Gate checks | 0s | 0% |
| Review | 8m57s | 50% |
| Other | 1m38s | 9% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify test` | other | 5 | 42s |
| `go test -short ./...` | test | 3 | 30s |
| `go test ./...` | test | 3 | 22s |
| `good-vibes verify lint` | other | 1 | 21s |
| `go test ./internal/record/... ./internal/web/...` | test | 2 | 20s |

Duplicate work:

- `go test -short ./...`: 3 runs, 30s; the gate ran `test` 6 times, 52s.
## Phases

### Phase 1: Ingest and store richer nflverse metrics and Next Gen Stats

Tasks:

- [x] Extend `internal/ingest/nflverse` (`player_stats.go`, `team_stats.go`, `snap_counts.go`, `opportunity.go`) to parse air yards, YAC, explosive plays, sacks, QB hits, interceptions, expected interceptions, and defensive snaps as optional columns, add `internal/ingest/nflverse/nextgen.go` for `ngs_passing.csv`, `ngs_rushing.csv`, and `ngs_receiving.csv` (filtering to `season` and `week > 0`), add unit tests with fixtures, and update `docs/reference/data-sources.md`.
- [x] Add migration `internal/db/migrations/0051_research_advanced_stats.sql` with additive columns (nullable `REAL` for NGS fields), extend `internal/db/nflverse.go` structs, upserts, and scanners, wire fail-soft NGS fetching and merging in `internal/refresh/nflverse.go` and `internal/refresh/refresh.go` (plus test fakes), add DB and refresh tests, and update `docs/reference/schema.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Market-tailored player tiles, overlays, and bar-tap details

Tasks:

- [x] Extend `UsageTile` with `TermSlug` and emit market-scoped NGS/air-yards/explosive/def-snap tiles (capped at 4 tiles, omitting metrics with fewer than 2 non-NULL weeks) in `internal/research/player.go`, add `Air Yards` and `Def Snap %` correlated overlays and bar-tap YAC/explosive details in `internal/research/correlated.go`, add neutral `PASS_INT` actual-vs-expected context in `internal/research/story.go`, and add unit tests covering each position group and NULL NGS fallback.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Extend `UsageTile` with `TermSlug` and emit market-scoped…

- Added `TermSlug` to `UsageTile` and market-scoped advanced tiles in `internal/research/player.go` (Time to Throw, Tight-Window %, aDOT, Exp INTs, Separation, Air Yards, YAC, YAC+, 20+ Yd Plays/Runs, Stacked Box %, RYOE/Att, Def Snap %), averaging non-NULL values over the active L5/L10/season window, omitting metrics with fewer than two present weeks, and capping the Shape & Usage card at four tiles with base position tiles filling remaining slots.
- Added `Air Yards` and `Def Snap %` correlated overlays plus weekly `YAC`, `20+ Yd Plays`, and `20+ Yd Runs` correlated detail rows in `internal/research/correlated.go` so they appear in bar-tap inspection strips.
- Added neutral `PASS_INT` actual-vs-expected interception story context in `internal/research/story.go`, gated to at least three weeks with `exp_pass_ints`.
- Added position-group, NULL-NGS fallback, correlated-def, and PASS_INT story unit tests, and updated existing correlated/window expectations.

### Phase 3: Team pace/pass-rush visuals, templates, and glossary explainers

Tasks:

- [x] Add `TeamStyleMatchup` (Pace, Pass Rate, and Pass Rush vs. Protection with ranks and tiers) to `internal/research/team_charts.go` and `internal/research/bet.go`, map it and `UsageTile.TermSlug` in `internal/web/research.go`, add plain-English `glossaryEntries` in `internal/web/docs.go`, render `term-tip` on new player tiles and the compact team style block in `web/templates/partials.html` and `web/templates/research_bet.html`, run `go generate ./...`, and verify research, glossary, copy-guard, and price-guard tests.

Phase totals: 2 checkpoints, 17m48s, $2.20, 46847264 input / 181534 output / 45960346 cache read / 0 cache write tokens

Checkpoints: sync, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `TeamStyleMatchup` (Pace, Pass Rate, and Pass Rush vs. Protection with ranks and…

- Added `TeamStyleMatchup` with away/home `PaceRows` (plays/game and pass rate) and `PassRushRows` (offensive-line sacks allowed versus opposing pass rush of sacks plus QB hits) showing values, league ranks 1..32, and rank tiers, loaded from cached nflverse team weeks for each game context.
- Mapped `TeamStyleMatchup` and `UsageTile.TermSlug` through `internal/web/research.go`, and rendered one-tap `term-tip` popovers on new player usage tiles plus a compact Pace & Pass Rush block below the EPA matchup chart in `web/templates/research_bet.html`.
- Added plain-English glossary entries for `air-yards`, `yac`, `explosive-plays`, `separation`, `stacked-box`, `ryoe`, `time-to-throw`, `tight-window-pct`, `pace`, `pass-rate`, and `pass-rush`, and updated the glossary rendering/filter tests for the expanded term list.
- Added research and web mapping/rendering tests covering ranks, tiers, Week 1 omission when pace/pass-rush values are absent, and term-tip output on advanced tiles; ran `go generate ./...`, `go test -short ./...`, and `golangci-lint run ./internal/research ./internal/web`.

### Phase review fix

- Gated team style rows per team and metric: a side without data now shows `—` with no rank or bar, missing teams are excluded from league rankings, and a row is omitted when neither game team has that metric. Added a partial-data test covering both partial sides and an all-missing matchup.
- Added a `def-snap-share` glossary entry and pointed the defensive `Def Snap %` usage tile at it instead of the offensive `snap-share` entry.
- Gated `loadTeamStyleMatchup` behind a new `IncludeStyleMatchup` request flag (mirroring `IncludeFormChart`) in `BetRequest` and `LoadTeamContext`, passed only from the full bet research page so pick-time and slip-leg previews skip the query.
- Extracted the duplicated style row markup into a shared `team-style-row` partial in `partials.html` and used it for both pace and pass-rush groups.
- Shortened the pass-rush row labels and showed each side's metric label next to its value without clipping the row label.

## Final gate

- Rounds used: 3; verify failures: 0
- Final verify: passed
- Follow-ups:
  - [Naming/Comments] docs/reference/routes.md:544 — The `/build/bet` parenthetical of market-scoped tiles (`separation, stacked box %, RYOE, aDOT, YAC over expected, air yards, YAC, 20+ yards, and defensive snaps`) omits Time to Throw, Tight-Window %, and Exp INTs, all of which `buildMarketUsageTiles` still emits for passing markets (`Exp INTs` on `PASS_INT`). `docs/concepts/docs-hub.md:88` lists those same three as inline research term tips, and last round's docs verdict asked for expected interceptions in this list. Fix: add time to throw, tight-window %, and expected interceptions to the parenthetical.

## Ship

- Sync: main d988a3b → ca89d9d; resolved changes/research-advanced-stats/design.md, changes/research-advanced-stats/proposal.md; folded 7 checkpoint(s)
- Recipe: ask
