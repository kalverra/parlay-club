# Design: Visual research page with historical lines and correlated trends

## Key decisions

- **Approach:** Snapshot primary closing lines into a compact `historical_lines` SQLite table inside `PruneSettledWeeks`
  right before deleting raw `odds` rows (with a best-effort backfill helper reading archived `odds:*` responses for
  prior settled weeks). Extend `research.PlayerReport` to support L5/L10/Season windows, per-bar historical line markers
  with a "Beat own line" hit count, and market-mapped game-by-game correlated stats from `nflverse_player_weeks`
  rendered directly beneath each bar. Replace dense stat-tile walls with lightweight HTML/CSS visual primitives (hit
  dots, range bullet bar, 1–32 EPA spectrum bar, expected-vs-actual callout, and collapsible "Why this line is here"
  breakdown). Ruled out retaining raw `odds` rows indefinitely (too large for SQLite/Litestream) and ruled out adding a
  JS charting library (keeps phone loads fast and server-rendered).
- **Touches:** `internal/db/migrations/` (next migration creating `historical_lines`), `internal/db/games.go`,
  `internal/db/historical_lines.go`, `internal/research/` (`player.go`, `charts.go`, `correlated.go`, `bet.go`),
  `internal/web/` (`research.go`, `engagement.go`), `web/templates/` (`partials.html`, `research_bet.html`), and docs
  (`docs/reference/schema.md`, `docs/concepts/slips.md`). Tier 1 Research Explorer filters and external API syncs stay
  unchanged (zero extra paid credits).
- **Done when:** Settled weeks retain compact primary closing lines after pruning, player charts display each past
  game's closing line tick alongside this week's target line with a "Beat own line" pill, market-relevant correlated
  stats (e.g., Snap % + Targets + Target Share for WR/TE, Snap % + Carries + Carry Share for RB, Pass Att + CPOE for QB)
  align game-by-game under the bars with trend arrows, and the Research page leads with compact visuals (hit dots, range
  bullet, EPA bar, L5/L10/Season toggle) instead of text/number grids.

## Context

`internal/research/charts.go` already defines `HitBar.Line *float64` and queries `Store.OddsForGamesMarket` in
`loadPlayerChartContext`. However, `Store.PruneSettledWeeks` (`internal/db/games.go`) runs
`DELETE FROM odds WHERE game_id IN (settledWeeks)` as soon as a week finishes, wiping out those lines.

Meanwhile, `nflverse_player_weeks` already stores per-game `offense_snaps`, `offense_pct`, `targets`, `target_share`,
`air_yards_share`, `wopr`, `carries`, `carry_share`, `pass_att`, `rz_opps`, `cpoe`, and `ff_opportunity` expected stats
(`exp_pass_yds`, `exp_rush_yds`, `exp_rec_yds`, `exp_receptions`, `exp_*_tds`). Currently `internal/research/player.go`
collapses those into four static L3 `UsageTile` text boxes, and `web/templates/partials.html` (`research-player`) +
`web/templates/research_bet.html` stack 10 numeric boxes and a `<dl>` table above the chart.

### Before

```mermaid
flowchart LR
  ODDS[("odds (all books, alts, links)")] -->|"PruneSettledWeeks deletes all"| GONE["Lost historical lines"]
  NFLV[("nflverse_player_weeks")] --> TILES["4 static L3 UsageTiles"]
  LOG[("player_gamelogs")] --> L5["Fixed L5 bar chart<br/>(no per-bar line, no aligned volume)"]
```

## Approach

### After

```mermaid
flowchart LR
  ODDS[("odds")] -->|"PruneSettledWeeks snapshots primary lines first"| HL[("historical_lines<br/>(1 compact row per game/market/subject)")]
  ARCH[("api_responses<br/>odds:*")] -.->|"optional one-time backfill"| HL
  HL --> CHART["L5 / L10 / Season chart<br/>(per-bar line tick + Beat own line X/N)"]
  LOG[("player_gamelogs")] --> CHART
  NFLV[("nflverse_player_weeks")] --> CORR["Market-mapped correlated rows<br/>(game-by-game under bars + trend ↑/↓)"]
  NFLV --> VIS["Visual summary<br/>(hit dots, range bullet, 1-32 EPA bar, exp vs actual)"]
```

### 1. Compact `historical_lines` table and pruning snapshot (`internal/db/`)

Add the next SQLite migration (`0048_historical_lines.sql`, or next available sequence):

```sql
CREATE TABLE historical_lines (
  game_id     TEXT NOT NULL REFERENCES games(id) ON DELETE CASCADE,
  market_type TEXT NOT NULL,
  team        TEXT NOT NULL DEFAULT '',
  player_id   TEXT NOT NULL DEFAULT '',
  player_name TEXT NOT NULL DEFAULT '',
  line        REAL NOT NULL,
  dk_line     REAL,
  fd_line     REAL,
  captured_at TEXT NOT NULL,
  PRIMARY KEY (game_id, market_type, team, player_name)
);
CREATE INDEX idx_historical_lines_game_market ON historical_lines (game_id, market_type);
```

- **Snapshot inside `PruneSettledWeeks`:** In the same transaction, before `DELETE FROM odds`, compute one primary
  (`is_alt = 0`, `line IS NOT NULL`) closing line per `(game_id, market_type, team, player_name)` for the qualifying
  settled games—recording `dk_line` (`book = 'draftkings'`), `fd_line` (`book = 'fanduel'`), and consensus `line`
  (preferring FD/DK average or median of available books)—and `INSERT OR REPLACE INTO historical_lines`.
- **Chart lookup (`loadChartOddsByGame`):** Query `OddsForGamesMarket` for current/unpruned games and fall back to
  `HistoricalLinesForGamesMarket` for settled games, choosing `homeBook` (`dk_line` / `fd_line`) when set and falling
  back to consensus `line`.
- **Archive backfill helper:** Add a small idempotent `BackfillHistoricalLinesFromArchive` helper (run lazily or via
  migration/CLI when `historical_lines` is empty and `api_responses` has `odds:*` rows for settled games) so existing
  seasons immediately show historical lines where archived.

### 2. Chart window toggle, per-bar historical lines, and correlated trends (`internal/research/`)

- **Window toggle (`L5` / `L10` / `Season`):** Add `Window string` (`"l5"`, `"l10"`, `"season"`, defaulting to `"l5"`)
  to `PlayerRequest` and `PlayerReport`, wired via `?window=l5|l10|season` on `/research/players/{espnID}` and
  `/research/bet`.
- **Per-bar historical line & "Beat own line":** On `HitBar`, compute `LinePct int` (positioned on the same Y-axis scale
  as `HeightPct`), `BeatOwnLine *bool` (`Value > *Line`), and report `OwnLineHits` / `OwnLineTotal` on `PlayerReport`
  (e.g., `Beat own line: 4/5`). In the template, draw a crisp horizontal tick mark directly across each bar at
  `LinePct%` when that game has a historical line, plus a small `vs 62.5` label beneath the bar.
- **Market-mapped correlated stats (`internal/research/correlated.go`):** Map each `activeMarket` to 2–3 high-signal
  metrics from `nflverse_player_weeks`, aligned 1:1 by `(season, season_type, week_num)` with the chart's game bars:
  - Receiving (`REC_YDS`, `RECEPTIONS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`): **Snap %** (`offense_pct`), **Targets**
    (`targets`), **Target Share** (`target_share`) or **Air Yards %** (`air_yards_share`).
  - Rushing (`RUSH_YDS`, `RUSH_ATT`, `LONGEST_RUSH`, `RUSH_TDS`, `RUSH_REC_YDS`): **Snap %** (`offense_pct`),
    **Carries** (`carries`), **Carry Share** (`carry_share`) / **Targets** (for `RUSH_REC_YDS`).
  - Passing (`PASS_YDS`, `PASS_ATT`, `PASS_COMP`, `PASS_TDS`, `PASS_INT`, `PASS_RUSH_YDS`): **Pass Att** (`pass_att`),
    **CPOE** (`cpoe`), **Total EPA** (`total_epa`).
  - Touchdowns (`ANYTIME_TD`): **RZ Opps** (`rz_opps`), **Snap %** (`offense_pct`), **Touches** (`carries + targets`).
  - Each correlated row carries per-game values aligned under the chart columns, a recent-3 average vs. season average
    delta, and a trend direction (`up`, `down`, `flat`) rendered as a compact color-coded arrow (`↑` / `↓` / `→`).
- **Expected vs. Actual (`ff_opportunity`):** When `exp_*` fields are non-zero for the active market (`exp_rec_yds`,
  `exp_receptions`, `exp_rush_yds`, `exp_pass_yds`, `exp_*_tds`), compute L5 actual mean vs. L5 expected mean and
  surface a compact visual gap pill (e.g., `Actual 54 vs 71 exp yds` with a visual bar) when the gap is meaningful
  (`>= 10%`).

### 3. Visual-first layout (`web/templates/partials.html`, `web/templates/research_bet.html`, `internal/web/research.go`)

- **Hit-rate dot strip:** Replace the separate `L5 Hit` / `Season Hit` text boxes with a compact visual strip: `L5`
  rendered as 5 colored circles (`● ● ○ ● ●`, green over, rose under, amber push) + `4/5` + Season mini progress bar +
  `Beat own line 4/5` pill when historical lines exist.
- **Range bullet bar:** Replace the `Line`, `L5 Median`, `Season Mean`, and `L5 Range` 4-box grid with one clean
  horizontal bullet track showing the L5 Min–Max bar, a median tick, a season-mean dot, and a highlighted marker for
  today's `O/U` line so you see immediately whether today's line sits near the player's floor, median, or ceiling.
- **1–32 EPA matchup spectrum bars:** On both player matchup context and `research_bet.html` team context, render
  horizontal 1–32 rank bars (green soft → neutral → rose tough) for Offense vs. Defense Pass/Rush/Overall EPA instead of
  plain `<dl>` text tables.
- **Compact "Why this line is here":** Keep the 1-line thesis headline visible and tuck the detailed driver rows inside
  a `<details>` toggle (`data-track="research-why-toggle"`) so the chart and visual summary stay above the fold on a
  phone.
- **Engagement tracking:** Register new `data-track` names (`research-window-toggle`, `research-why-toggle`) in
  `internal/web/engagement.go`.

## Verification

- Standard unit, lint, and template checks: `go generate ./... && golangci-lint run ./... && go test -short ./...`
- `internal/db` tests verifying `PruneSettledWeeks` snapshots primary closing lines into `historical_lines` before
  deleting `odds` rows, ignores alt lines (`is_alt = 1`), preserves DK/FD/consensus lines, and keeps `historical_lines`
  intact on repeated prune passes.
- `internal/research` tests verifying:
  - `LoadPlayer` reads `historical_lines` for settled games, computes `LinePct` and `OwnLineHits`/`OwnLineTotal`, and
    degrades cleanly when no historical lines exist.
  - `L5`, `L10`, and `Season` windows slice game logs and aligned correlated rows accurately.
  - Market-mapped correlated stats (`REC_YDS`, `RUSH_YDS`, `PASS_YDS`, `ANYTIME_TD`) align with chart bars by week,
    compute `up`/`down`/`flat` trends, and populate expected-vs-actual callouts when `exp_*` is present.
- `internal/web` handler/template tests for `/research/players/{espnID}` and `/research/bet` verifying the visual
  primitives (hit dots, range bullet bar, per-bar line tick, correlated trend rows, L5/L10/Season links, collapsible
  "Why this line is here") and `TestEngagementTemplates`.

## Risks

- **SQLite transaction time in `PruneSettledWeeks`:** Snapshotting closing lines adds one
  `INSERT OR REPLACE ... SELECT ... GROUP BY` before `DELETE FROM odds`; bounded to one settled week at a time (a few
  hundred rows), so it runs in milliseconds well within the 30s `busy_timeout`.
- **Phone width crowding on `L10` / `Season` charts:** Ten or more bars with aligned correlated numbers underneath can
  squeeze on a 375px phone screen. Mitigate by making the chart + aligned correlated grid horizontally scrollable
  (`overflow-x-auto`) with fixed minimum column width when `len(Bars) > 5`, while keeping `L5` fit-to-width with zero
  scroll.
- **Missing nflverse rows for rookies/new weeks or missing historical lines for older weeks:** Every new visual element
  (per-bar line tick, "Beat own line" pill, correlated trend rows, expected-vs-actual callout) omits cleanly when data
  is absent rather than showing zeros or broken bars.

## TODO

### Phase 1: Preserve historical closing lines on settled-week prune

Complexity: medium (touches `PruneSettledWeeks` transactional SQLite state, new `historical_lines` table, and
`internal/research` historical line lookup)

Risk: medium (modifies settled-week pruning in persistent SQLite storage; must never drop current-week odds or lose
primary closing lines)

- [x] Add migration `0048_historical_lines.sql` (next sequence) creating `historical_lines`, snapshot primary closing
      lines (`is_alt = 0`) inside `Store.PruneSettledWeeks` (`internal/db/games.go`) before deleting settled `odds`, add
      `HistoricalLinesForGamesMarket` in `internal/db/historical_lines.go` (plus best-effort archive backfill helper),
      and add store tests; update `docs/reference/schema.md`.
- [x] Update `internal/research/charts.go` to fall back to `HistoricalLinesForGamesMarket` for settled games, compute
      per-bar `LinePct` and `BeatOwnLine` plus `OwnLineHits`/`OwnLineTotal` on `PlayerReport`, and add unit tests
      covering mixed current/historical games and missing lines.

### Phase 2: Market-mapped correlated trends, expected-vs-actual, and L5/L10/Season windows

Complexity: medium (aligns ESPN game logs with `nflverse_player_weeks` across variable chart windows and
market-to-metric mappings)

Risk: low (pure deterministic read-only computation in `internal/research` with thorough unit tests and clean
missing-data fallbacks)

- [x] Add `internal/research/correlated.go` mapping each player prop market to its 2–3 core volume/opportunity metrics
      from `nflverse_player_weeks`, aligning game-by-game values to chart bars with recent-vs-season trend arrows and
      `ff_opportunity` expected-vs-actual gaps, with unit tests per position/market.
- [x] Add `Window` (`l5` / `l10` / `season`) support to `research.PlayerRequest`, `LoadPlayer`, and
      `internal/web/research.go` (`?window=`), with unit and handler tests.

### Phase 3: Visual-first Research templates

Complexity: medium (replaces dense text/number grids across `research-player` and `research_bet.html` with phone-first
visual primitives while preserving HTMX market/window swaps)

Risk: medium (UI/template overhaul across phone widths and multiple themes; must preserve semantic theme tokens,
`data-track` allowlist, and graceful empty states)

- [x] Upgrade `research-player` in `web/templates/partials.html` to render the L5 hit-dot strip + "Beat own line" pill,
      horizontal range bullet bar, L5/L10/Season window toggle, per-bar historical line ticks on the chart, and aligned
      correlated trend rows underneath (horizontally scrollable for L10/Season), registering new `data-track` names in
      `internal/web/engagement.go`.
- [x] Upgrade `web/templates/research_bet.html` to render 1–32 EPA spectrum bars for team context, the
      expected-vs-actual visual callout when present, and collapse "Why this line is here" driver rows under the 1-line
      thesis headline, with handler/template tests in `internal/web/research_test.go` and doc updates in
      `docs/concepts/slips.md`.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
