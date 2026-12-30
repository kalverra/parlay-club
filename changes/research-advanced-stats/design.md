# Design: Add Next Gen Stats and richer nflverse metrics to research

## Key decisions

- **Approach:** Extend the existing pure-Go `internal/ingest/nflverse` CSV client to parse unused high-signal columns
  already present in `stats_player_week`, `stats_team_week`, `snap_counts`, and `ep_weekly`, plus add a fail-soft Next
  Gen Stats loader (`ngs_passing.csv`, `ngs_rushing.csv`, `ngs_receiving.csv`) from the `nextgen_stats` release tag.
  Persist all new metrics via additive SQLite columns on `nflverse_player_weeks` (nullable `REAL` for NGS so missing
  volume-threshold weeks stay `NULL`) and `nflverse_team_weeks`. Surface only 1–2 market-tailored tiles, compact team
  pace/pass-rush bars, and `Air Yards` / `Def Snap %` overlays inside the slots created by `research-visual-redesign`,
  pairing every new stat with a one-tap `term-tip` glossary explainer. Rule out scraping paywalled projection models
  (ELWAY/QBERT), ingesting raw play-by-play, or feeding new stats into analyzer grades.
- **Touches:** `internal/ingest/nflverse`, `internal/db` (new migration `0051_research_advanced_stats.sql` and
  `nflverse.go`), `internal/refresh/nflverse.go`, `internal/research` (`player.go`, `correlated.go`, `team_charts.go`,
  `bet.go`, `story.go`), `internal/web` (`research.go`, `docs.go`), `web/templates/partials.html`,
  `web/templates/research_bet.html`, `docs/reference/data-sources.md`, and `docs/reference/schema.md`. Must not change:
  paid odds sync cadence or credit floors, `internal/analyzer` Hit chance / Price tag / Parlay grade math,
  `price-chance` invariants, or `slips.LegVisible` Versus privacy boundaries.
- **Done when:** Weekly `nflverse` sync populates the new `nflverse_player_weeks` and `nflverse_team_weeks` columns
  (failing soft if any NGS CSV errors or omits a low-volume player); opening a player prop research page at 375px
  displays market-relevant tiles (e.g., Separation + Air Yards/YAC for WRs, Stacked Box % + RYOE for RBs, Time to
  Throw + Tight-Window % for QBs, Def Snap % for defenders) with working one-tap `?` glossary popups and `Air Yards` /
  `Def Snap %` chart overlays; and team research pages show compact Pace/Pass Rate and Pass Rush vs. Protection bars
  below the Head-to-Head EPA chart without breaking Week 1 empty-history fallbacks.

## Context

Weekly bulk stats flow through `internal/refresh/nflverse.go` (`syncNFLverse`), which runs in `laneBulk` using a plain
`*http.Client` (excluded from `api_responses` archiving). Today it fetches five CSVs (`players.csv`,
`stats_team_week_{season}.csv`, `stats_player_week_{season}.csv`, `snap_counts_{season}.csv`, and fail-soft
`ep_weekly_{season}.csv`), joins them by `gsis_id` / `pfr_id` -> `espn_id` via `nflverse_player_ids`, and upserts
`nflverse_team_weeks` and `nflverse_player_weeks` in one transaction.

### Current seams and constraints

- `nflverse_team_weeks` already stores `plays_per_game` and `pass_rate`, but team research only renders EPA ranks.
- `nflverse_player_weeks` stores offensive snaps (`offense_snaps`, `offense_pct`) and basic box/share stats, leaving
  defensive snaps, air yards, YAC, explosive plays, sacks, QB hits, and expected interceptions unparsed.
- `nflverse-data` hosts Next Gen Stats as multi-season CSVs under `/nextgen_stats/ngs_{passing,rushing,receiving}.csv`
  keyed by `player_gsis_id`, `season`, `season_type`, and `week` (where `week = 0` is a season aggregate row that must
  be skipped). Players below NFL weekly attempt/target/carry minimums have no NGS row.
- `internal/web/docs.go` (`glossaryEntries` + `termTip`) backs every inline `term-tip` (`?`) popover and
  `/docs/glossary`; `internal/web/copy_guard_test.go` enforces no `x-in-y` chance phrasing in glossary entries.

## Approach

### Data flow: Before vs. After

#### Before

```mermaid
flowchart LR
  CSV["4 core nflverse CSVs<br/>+ ep_weekly (fail-soft)"] --> SYNC["refresh.syncNFLverse"]
  SYNC --> DB[("nflverse_player_weeks<br/>nflverse_team_weeks")]
  DB --> RES["research.Service<br/>(basic shares + EPA)"]
```

#### After

```mermaid
flowchart LR
  CSV["4 core nflverse CSVs<br/>(+ air yds, YAC, explosives,<br/>def snaps, sacks, QB hits)"] --> SYNC["refresh.syncNFLverse"]
  OPP["ep_weekly (fail-soft)<br/>(+ pass_interception_exp)"] --> SYNC
  NGS["nextgen_stats CSVs [new, fail-soft]<br/>(passing, rushing, receiving)"] --> SYNC
  SYNC --> DB[("nflverse_player_weeks (+ nullable NGS)<br/>nflverse_team_weeks (+ pass rush)")]
  DB --> PRES["research.LoadPlayer<br/>(market tiles + overlays + popover)"]
  DB --> TRES["research.LoadTeamContext<br/>(pace/pass-rate + pass-rush bars)"]
  GLOSS["web.glossaryEntries [new slugs]"] --> UI["partials.html & research_bet.html"]
  PRES --> UI
  TRES --> UI
```

### Module details

1. **Ingest (`internal/ingest/nflverse`):**
   - Parse additional optional columns (using `parseCSVWithOptional` so older fixtures and schema drifts fail soft):
     - `player_stats.go`: `passing_air_yards`, `passing_yards_after_catch`, `passing_interceptions`, `sacks_suffered`,
       `passing_20`, `rushing_20`, `receiving_air_yards`, `receiving_yards_after_catch`, `receiving_20`, `receiving_40`,
       `def_sacks` (`float64`), `def_qb_hits`, `def_tackles_solo`, `def_tackle_assists`.
     - `team_stats.go`: `sacks_suffered`, `def_sacks` (`float64`), `def_qb_hits` (plus opponent-joined fields when
       needed).
     - `snap_counts.go`: `defense_snaps`, `defense_pct`.
     - `opportunity.go`: `pass_interception_exp`.
   - Add `nextgen.go` with `NextGenPassing(ctx, season)`, `NextGenRushing(ctx, season)`, and
     `NextGenReceiving(ctx, season)` reading `/nextgen_stats/ngs_{type}.csv`, streaming row-by-row and keeping only rows
     matching `season` with `week > 0` and regular/postseason `season_type`.
     - Passing struct: `AvgTimeToThrow`, `Aggressiveness`, `AvgIntendedAirYards` (`*float64`).
     - Rushing struct: `StackedBoxPct` (`percent_attempts_gte_eight_defenders`), `RYOEPerAtt`
       (`rush_yards_over_expected_per_att`), `Efficiency` (`*float64`).
     - Receiving struct: `AvgCushion`, `AvgSeparation`, `YACAboveExp` (`avg_yac_above_expectation`) (`*float64`).
2. **Storage & Refresh (`internal/db`, `internal/refresh`):**
   - Add `internal/db/migrations/0051_research_advanced_stats.sql`:
     - `ALTER TABLE nflverse_player_weeks` adding `defense_snaps INTEGER NOT NULL DEFAULT 0`,
       `defense_pct REAL NOT NULL DEFAULT 0`, `pass_air_yards INTEGER NOT NULL DEFAULT 0`,
       `pass_yac INTEGER NOT NULL DEFAULT 0`, `pass_ints INTEGER NOT NULL DEFAULT 0`,
       `exp_pass_ints REAL NOT NULL DEFAULT 0`, `sacks_suffered INTEGER NOT NULL DEFAULT 0`,
       `rec_air_yards INTEGER NOT NULL DEFAULT 0`, `rec_yac INTEGER NOT NULL DEFAULT 0`,
       `pass_20 INTEGER NOT NULL DEFAULT 0`, `rush_20 INTEGER NOT NULL DEFAULT 0`, `rec_20 INTEGER NOT NULL DEFAULT 0`,
       `rec_40 INTEGER NOT NULL DEFAULT 0`, and nullable `REAL` NGS columns: `ngs_time_to_throw`, `ngs_aggressiveness`,
       `ngs_intended_air_yards`, `ngs_stacked_box_pct`, `ngs_ryoe_per_att`, `ngs_rush_efficiency`, `ngs_avg_separation`,
       `ngs_avg_cushion`, `ngs_yac_above_exp`.
     - `ALTER TABLE nflverse_team_weeks` adding `sacks_suffered INTEGER NOT NULL DEFAULT 0`,
       `def_sacks REAL NOT NULL DEFAULT 0`, `def_qb_hits INTEGER NOT NULL DEFAULT 0`.
   - Extend `NFLverseClient` in `internal/refresh/refresh.go` and `syncNFLverse` in `internal/refresh/nflverse.go` to
     fetch the three NGS datasets fail-soft (logging a warning per failed feed and continuing with `nil`), merging onto
     `playerWeekRows` by `(espnByGSIS[player_gsis_id], season, seasonType, week)`.
3. **Player research (`internal/research/player.go`, `correlated.go`, `story.go`):**
   - Add `TermSlug string` to `UsageTile` so the template attaches `term-tip` (`?`) when non-empty.
   - Keep Shape & Usage capped at 4 tiles per market, averaging non-NULL NGS weeks over the active window (omitting a
     tile cleanly when fewer than 2 non-NULL weeks exist):
     - Passing markets: `Time to Throw`, `Tight-Window %`, `aDOT`, plus `Exp INTs` on `PASS_INT`.
     - Receiving markets: `Separation`, `Air Yards / YAC` split, `YAC+`, plus `20+ Yd Plays` on `LONGEST_REC`.
     - Rushing markets: `Stacked Box %`, `RYOE/Att`, plus `20+ Yd Runs` on `LONGEST_RUSH`.
     - Defensive markets (`SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`): `Def Snap %` with L5 sparkline.
   - Add `Air Yards` (`rec_air_yards` / `pass_air_yards`) and `Def Snap %` (`defense_pct`) to `correlatedMetricDefs` for
     Game Log SVG overlays, and include weekly `YAC` / `20+ Yd Plays` in bar-tap inspection details.
   - In `story.go`, add neutral `PASS_INT` actual-vs-expected INT context when `>= 3` weeks have `exp_pass_ints`.
4. **Team research & Glossary (`internal/research/team_charts.go`, `internal/web/docs.go`, templates):**
   - Add `TeamStyleMatchup` to `TeamBetContext`:
     - `PaceRows`: Away vs. Home `Plays/gm` and `Pass %` with league ranks (`1..32`).
     - `PassRushRows`: `Away O-Line (Sacks Allowed)` vs. `Home Pass Rush (Sacks + QB Hits)` and vice versa, reusing the
       diverging bar style from `EPAMatchupRow`.
   - Register plain-English glossary entries in `internal/web/docs.go`: `air-yards`, `yac`, `explosive-plays`,
     `separation`, `stacked-box`, `ryoe`, `time-to-throw`, `tight-window-pct`, `pace`, `pass-rate`, `pass-rush`.
   - Render `term-tip` on `UsageTile` labels with `TermSlug` in `web/templates/partials.html` and render the compact
     Pace & Pass Rush block in `web/templates/research_bet.html` below the EPA matchup chart.

## Verification

- **Automated checks:** Run `go generate ./... && go mod tidy && golangci-lint run ./... && go test -short ./...`
  (covering `internal/ingest/nflverse`, `internal/db`, `internal/refresh`, `internal/research`, `internal/web` including
  `copy_guard_test.go`, `docs_handlers_test.go`, `template_price_guard_test.go`, and Versus privacy tests), plus
  `go test -race ./...` at final gate.
- **Ingest & fail-soft scenarios:**
  - NGS CSVs with `week = 0` season rows, blank/`NA` cells, or HTTP 500 errors skip `week = 0`, store `NULL` for empty
    cells, and let `syncNFLverse` succeed without NGS data.
  - Older CSV fixtures missing newly added optional columns still parse cleanly with zero defaults.
- **UI & phone-width checks (375px):**
  - Player prop pages for QB, WR/TE, RB, and defensive props show at most 4 usage tiles, every new tile opens its
    glossary `term-tip`, and players with `NULL` NGS rows degrade without `0.0` placeholders.
  - Team research pages display Pace/Pass Rate and Pass Rush vs. Protection cleanly below Head-to-Head EPA, omitting
    both in Week 1 when no prior team weeks exist.

## Risks

- **Multi-season NGS CSV size and memory:** `ngs_{type}.csv` files contain seasons back to 2016. Streaming via
  `csv.NewReader` and discarding rows where `season != targetSeason || week == 0` keeps memory flat and SQLite writes
  small.
- **NGS column name changes or missing rows:** Upstream `nflverse` can rename or omit optional columns; parsing with
  fail-soft per-feed logging and nullable SQLite columns ensures a broken NGS feed never blocks core weekly stats.
- **Phone card crowding:** Adding too many tiles would undo `research-visual-redesign`. Enforcing a 4-tile cap per
  market and keeping Pace/Pass Rush compact preserves the five-second mobile read.

## TODO

### Phase 1: Ingest and store richer nflverse metrics and Next Gen Stats

Complexity: medium (coordinates optional CSV parsing, three new multi-season NGS feeds, a SQLite migration, and
fail-soft refresh merging across ingest, db, and refresh)

Risk: medium (adds persistent schema columns and parses external CSV feeds where missing cells or upstream schema drift
must fail soft)

- [x] Extend `internal/ingest/nflverse` (`player_stats.go`, `team_stats.go`, `snap_counts.go`, `opportunity.go`) to
      parse air yards, YAC, explosive plays, sacks, QB hits, interceptions, expected interceptions, and defensive snaps
      as optional columns, add `internal/ingest/nflverse/nextgen.go` for `ngs_passing.csv`, `ngs_rushing.csv`, and
      `ngs_receiving.csv` (filtering to `season` and `week > 0`), add unit tests with fixtures, and update
      `docs/reference/data-sources.md`.
- [x] Add migration `internal/db/migrations/0051_research_advanced_stats.sql` with additive columns (nullable `REAL` for
      NGS fields), extend `internal/db/nflverse.go` structs, upserts, and scanners, wire fail-soft NGS fetching and
      merging in `internal/refresh/nflverse.go` and `internal/refresh/refresh.go` (plus test fakes), add DB and refresh
      tests, and update `docs/reference/schema.md`.

### Phase 2: Market-tailored player tiles, overlays, and bar-tap details

Complexity: medium (shapes market-scoped NGS and volume metrics across player tiles, correlated overlays, bar-tap
details, and PASS_INT stories while handling NULL NGS gaps cleanly)

Risk: low (pure deterministic read-only shaping in `internal/research` with strong unit test coverage and no schema or
sync side effects)

- [x] Extend `UsageTile` with `TermSlug` and emit market-scoped NGS/air-yards/explosive/def-snap tiles (capped at 4
      tiles, omitting metrics with fewer than 2 non-NULL weeks) in `internal/research/player.go`, add `Air Yards` and
      `Def Snap %` correlated overlays and bar-tap YAC/explosive details in `internal/research/correlated.go`, add
      neutral `PASS_INT` actual-vs-expected context in `internal/research/story.go`, and add unit tests covering each
      position group and NULL NGS fallback.

### Phase 3: Team pace/pass-rush visuals, templates, and glossary explainers

Complexity: low (follows existing `EPAMatchupRow`, `term-tip`, and `glossaryEntries` patterns across
`internal/research`, `internal/web`, and templates)

Risk: medium (adds new mobile UI blocks and interactive `term-tip` popovers where 375px layout and copy rules need
template, copy-guard, and visual verification)

- [x] Add `TeamStyleMatchup` (Pace, Pass Rate, and Pass Rush vs. Protection with ranks and tiers) to
      `internal/research/team_charts.go` and `internal/research/bet.go`, map it and `UsageTile.TermSlug` in
      `internal/web/research.go`, add plain-English `glossaryEntries` in `internal/web/docs.go`, render `term-tip` on
      new player tiles and the compact team style block in `web/templates/partials.html` and
      `web/templates/research_bet.html`, run `go generate ./...`, and verify research, glossary, copy-guard, and
      price-guard tests.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [ ] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
