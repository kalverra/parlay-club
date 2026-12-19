# Design: Expand Parlay API prop markets

## Key decisions

- **Approach:** Add 14 canonical full-game NFL player prop markets—`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`,
  `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, and
  `TACKLES_ASSISTS`—by expanding Parlay API's flat-cost `/props` request and alias map, ESPN box-score and game-log
  parsers, grading, live progress, dual-book pick board (adding a `Defense` category), analyzer hold baselines, web
  research/forms, and the external picks backtester. Delegate duplicated market checks in `internal/seed`,
  `internal/analyzer`, `internal/web`, and `internal/eval/picks` to `db.IsPlayerMarket` / `db.MarketLabel` so market
  membership stays centralized. Ruled out: fantasy points (incompatible per-book scoring formulas, absent on FanDuel,
  missing two-point conversions in ESPN box scores), longest passing completion (absent from ESPN passing box scores),
  passing+rushing+receiving yards (absent from Parlay API), expanding The Odds API per-event or lock-time enrichment
  lists (burns scarce 500/month credits), and SQLite migrations on `nflverse_player_weeks`.
- **Touches:** `internal/db/odds.go`, `internal/ingest/odds/props.go`, `internal/sandbox/registry.go`,
  `internal/seed/seed.go`, `internal/ingest/espn/boxscore.go`, `internal/ingest/espn/gamelog.go`,
  `internal/grader/grader.go`, `internal/progress/props.go`, `internal/progress/situation.go`,
  `internal/board/board.go`, `internal/board/player.go`, `internal/analyzer/value.go`, `internal/analyzer/rules.go`,
  `internal/web/games.go`, `internal/web/protection.go`, `internal/web/research.go`, `web/templates/partials.html`,
  `internal/eval/picks/types.go`, `internal/eval/picks/evaluate.go`, and living docs (`docs/reference/data-sources.md`,
  `docs/reference/odds-math.md`, `docs/reference/analyzer-rules.md`, `docs/reference/external-picks.md`,
  `docs/concepts/slips.md`). Must not change: `eventPropsMarkets` and `apiMarketKeys` (The Odds API spend stays
  unchanged), SQLite schema/migrations, `DualBook` DK ∩ FD pick-board filtering, refresh cadences, or credit floors.
- **Done when:** Parlay API `/props` ingests all 23 player prop markets (existing 9 + 14 new) with live-verified book
  aliases at the same 3-credit flat cost; real ESPN `/summary` fixtures grade every new market accurately (including
  half-sacks and passing vs. defensive interception isolation); live progress tracks every new market without returning
  unavailable; dual-book board/research/forms display all new markets including a `Defense` category; and
  `cmd/eval --picks` parses and grades `PASS_COMP`, `LONGEST_RUSH`, `TARGETS`, and the other 11 new markets from
  archived ESPN box scores (and existing `nflverse_player_weeks` columns for the 5 markets already present there).

## Context

### Before

```mermaid
flowchart LR
  PARLAY["Parlay API /props<br/>propsMarkets (11 keys)"] --> ALIAS["propMarketAliases<br/>(9 player markets + TEAM_TOTAL)"]
  TOA["The Odds API<br/>eventPropsMarkets + apiMarketKeys"] --> ALIAS
  ALIAS --> ODDS[("odds table<br/>(TEXT market_type)")]
  SANDBOX["sandbox.week9PropMarkets<br/>(exact mirror of propsMarkets)"] -. "URL match" .-> PARLAY
  ESPN_SUM["ESPN /summary<br/>boxscore.players"] --> BOX["espn.BoxScore<br/>(pass/rush/rec/kick core)"]
  BOX --> GRADER["grader.PlayerMarketStat<br/>+ progress.propSpecs"]
  ODDS --> BOARD["board (7 categories:<br/>Lines..Kicking)"]
  ODDS --> EVAL["eval/picks<br/>(archive + nflverse)"]
  BOX --> EVAL
```

- **Storage:** `odds.market_type` and `legs.market_type` are unconstrained `TEXT` columns (`0001_init.sql`,
  `0038_alt_lines.sql`), so adding canonical market codes needs zero SQLite migrations.
- **Ingest & sandbox mirror:** `internal/ingest/odds/props.go` splits `eventPropsMarkets` (10 keys sent to The Odds API
  fallback) from `propsMarkets` (sent to Parlay API `/props`), and `apiMarketKeys` (`APIMarketKey`) controls lock-time
  The Odds API link enrichment in `internal/refresh/refresh.go`. `internal/sandbox/registry.go` mirrors `propsMarkets`
  verbatim in `week9PropMarkets` for fail-closed URL matching.
- **Live Parlay API key inventory:** Verified against
  `GET https://parlay-api.com/v1/sports/americanfootball_nfl/props/markets`,
  `GET https://parlay-api.com/v1/meta/markets`, and `GET https://parlay-api.com/v1/markets`. Individual books emit
  book-specific keys (e.g. DraftKings `player_passing_completions`, `player_tackles_+_assists`, `player_*_milestones`;
  PrizePicks `player_rec_targets`, `player_pass_plus_rush_yds`, `player_tackles_plus_ast`; Novig `exchange_*`; ProphetX
  `prophetx_player_total_tackles*`).
- **ESPN `/summary` box score keys:** Verified across all real fixtures (`summary_401873043.json` through
  `summary_401873050.json` and `summary_week9_featured.json`):
  - `passing`: `completions/passingAttempts`, `passingYards`, `passingTouchdowns`, `interceptions` (note:
    `"interceptions"` also appears as a key in the `interceptions` defensive group!). No `longPassing` key exists.
  - `rushing`: `rushingAttempts`, `rushingYards`, `rushingTouchdowns`, `longRushing`.
  - `receiving`: `receptions`, `receivingYards`, `receivingTouchdowns`, `longReception`, `receivingTargets`.
  - `kicking`: `fieldGoalsMade/fieldGoalAttempts`, `extraPointsMade/extraPointAttempts`, `totalKickingPoints` (already
    parsed).
  - `defensive`: `totalTackles`, `soloTackles`, `sacks` (decimal values such as `0.5`, `1.5`).
- **Enumerated seams:** `db.IsPlayerMarket` / `db.MarketLabel`, `seed.knownMarket`, `board` (`Categories`,
  `tabCategories`, `foldCategory`, `narrowCategory`, `categoryFor`, `marketSectionHeading`, `marketRank`,
  `lineProminenceScore`, `playerCategories`), `analyzer` (`baselineHold`, `marketLabel`, `MatchupDefenseRank`),
  `progress` (`propSpecs`, `propSegmentUnit`, `scriptMultiplier`, `blowoutDampener`), `web` (`propMarketRank`,
  `isProtectionEligibleLeg`, `inferLegPosition`, `research.go`, `web/templates/partials.html`), and `eval/picks`
  (`types.go`, `evaluate.go`).

## Approach

### After

```mermaid
flowchart LR
  PARLAY["Parlay API /props<br/>propsMarkets (+14 markets,<br/>flat 3 credits/game)"]
  ALIAS["propMarketAliases<br/>(23 player markets + TEAM_TOTAL,<br/>_alternate/_milestones alt-tagged)"]
  PARLAY --> ALIAS
  TOA["The Odds API<br/>(unchanged eventPropsMarkets<br/>&amp; apiMarketKeys)"] --> ALIAS
  ALIAS --> ODDS[("odds table<br/>(no migration)")]
  SANDBOX["sandbox.week9PropMarkets<br/>(updated mirror)"] -. "URL match" .-> PARLAY
  ESPN_SUM["ESPN /summary<br/>boxscore.players"]
  BOX["espn.BoxScore<br/>(+pass comp/att/int,<br/>long rush/rec, targets,<br/>def sacks/tackles)"]
  ESPN_SUM --> BOX
  ESPN_LOG["ESPN /gamelog"] --> GLOG["espn.GameLog<br/>(+matching market series)"]
  BOX --> GRADER["grader.PlayerMarketStat<br/>+ progress (all 23 markets)"]
  ODDS --> BOARD["board (+Defense category,<br/>DK ∩ FD unchanged)"]
  ODDS --> EVAL["eval/picks (all 23 markets,<br/>ESPN + 5 reused nflverse cols)"]
  BOX --> EVAL
```

### 1. Canonical market table (14 new markets)

| Canonical code | `db.MarketLabel` | Board category | Parlay API requested keys (`propsMarkets`) | Additional `propMarketAliases` keys | ESPN box score source | `nflverse_player_weeks` fallback |
| --- | --- | --- | --- | --- | --- | --- |
| `PASS_COMP` | `Pass Comp` | `CategoryPassing` | `player_pass_completions`, `player_passing_completions` | `exchange_passing_completions`, `player_pass_completions_alternate`, `player_passing_completions_milestones` | `passing`: `completions/passingAttempts` (left int) | archive only |
| `PASS_ATT` | `Pass Att` | `CategoryPassing` | `player_pass_attempts`, `player_passing_attempts` | `exchange_passing_attempts`, `player_passing_attempts_milestones` | `passing`: `completions/passingAttempts` (right int) | `PassAtt` (existing) |
| `PASS_INT` | `Pass INT` | `CategoryPassing` | `player_pass_interceptions`, `player_interceptions_thrown`, `player_interceptions`, `player_int`, `player_ints_thrown`, `player_passing_interceptions` | `exchange_interceptions_thrown`, `player_interceptions_thrown_milestones` | `passing` group only: `interceptions` | archive only |
| `PASS_RUSH_YDS` | `Pass + Rush Yds` | `CategoryPassing` | `player_pass_rush_yds`, `player_pass_plus_rush_yds`, `player_passing_rushing_yards`, `player_passing_and_rushing_yards`, `player_passing_+_rushing_yards`, `player_pass___rush_yards` | `exchange_passing_and_rushing_yards`, `player_passing_+_rushing_yards_milestones` | `PassingYards + RushingYards` | `PassYds + RushYds` (existing) |
| `LONGEST_RUSH` | `Longest Rush` | `CategoryRushing` | `player_longest_rush` | `exchange_longest_rush`, `player_longest_rush_milestones` | `rushing`: `longRushing` | archive only |
| `RUSH_TDS` | `Rush TDs` | `CategoryRushing` | `player_rush_tds` | — | `rushing`: `rushingTouchdowns` (existing) | `RushTDs` (existing) |
| `TARGETS` | `Targets` | `CategoryReceiving` | `player_receiving_targets`, `player_rec_targets`, `player_targets` | — | `receiving`: `receivingTargets` | `Targets` (existing) |
| `LONGEST_REC` | `Longest Rec` | `CategoryReceiving` | `player_longest_reception`, `player_longest_rec` | `exchange_longest_reception`, `player_longest_reception_milestones` | `receiving`: `longReception` | archive only |
| `REC_TDS` | `Rec TDs` | `CategoryReceiving` | `player_reception_tds`, `player_rec_tds` | — | `receiving`: `receivingTouchdowns` (existing) | `RecTDs` (existing) |
| `FG_MADE` | `FG Made` | `CategoryKicking` | `player_field_goals`, `player_field_goals_made`, `player_fg_made`, `player_field_goal_made` | `player_total_field_goals_made`, `exchange_field_goals_made`, `player_field_goals_made_milestones` | `kicking`: `FieldGoalsMade` (existing) | archive only |
| `XP_MADE` | `XP Made` | `CategoryKicking` | `player_extra_points_made`, `player_extra_point_made`, `player_xp_made` | `player_extra_points_made_milestones` | `kicking`: `ExtraPointsMade` (existing) | archive only |
| `SACKS` | `Sacks` | `CategoryDefense` | `player_sacks` | `player_sacks_milestones` | `defensive`: `sacks` (`float64`) | archive only |
| `SOLO_TACKLES` | `Solo Tackles` | `CategoryDefense` | `player_solo_tackles`, `player_tackles` | `prophetx_player_total_tackles`, `player_tackles_milestones` | `defensive`: `soloTackles` | archive only |
| `TACKLES_ASSISTS` | `Tackles + Ast` | `CategoryDefense` | `player_tackles_assists`, `player_tackles_+_assists`, `player_tackles_plus_ast`, `player_tackles__assists`, `player_tackles_and_assists` | `prophetx_player_total_tackles_assists`, `exchange_tackles_assists`, `player_tackles_+_assists_milestones` | `defensive`: `totalTackles` | archive only |

Also map the newly observed live `RUSH_REC_YDS` aliases (`player_rush__rec_yards`, `player_rush_plus_rec_yds`,
`player_rushing_and_receiving_yards`, `player_rush___rec_yards`, `exchange_rushing_and_receiving_yards`,
`player_rushing_and_receiving_yards_milestones`, `player_rush_rec_yds_alternate`) into `propMarketAliases`.

### 2. Parlay API ingestion & alt-line safety

```mermaid
flowchart TD
  ROW["Parlay API /props row"] --> PERIOD{"period == '' or 'FULL'?"}
  PERIOD -->|no| DROP["Skip row"]
  PERIOD -->|yes| TYPE{"isAllowedPropType<br/>(book, odds_type, projection_type)"}
  TYPE -->|no| DROP
  TYPE -->|yes| MAP{"propMarketAliases[marketKey]"}
  MAP -->|miss| DROP
  MAP -->|hit| ALT["isAltTag = isAltPropTag(odds_type, projection_type)<br/>OR suffix _alternate / _milestones"]
  ALT --> GROUP["Group by (book, marketType, normSubject)<br/>pickPrimaryPropQuote -> 1 primary + N alts"]
```

- **Why keep an explicit `propsMarkets` filter instead of omitting `markets`:** Parlay API serves 800+ raw NFL market
  keys including quarter/half props, drive specials, and per-player Bovada keys. Omitting `markets` risks overflowing
  `limit=10000` into multi-page calls and bloating `api_bodies`. Sending the explicit union of canonical and observed
  keys keeps responses compact and one page per game.
- **Why treat `_alternate` and `_milestones` market-key suffixes as `isAltTag = true`:** Traditional sportsbooks on
  Parlay API sometimes emit milestone rungs without setting `odds_type: "alt"`. Marking `_alternate`/`_milestones`
  suffixes as alt-tagged ensures `pickPrimaryPropQuote` always prefers the untagged main O/U line when both exist while
  still allowing a standalone milestone ladder to normalize cleanly. DFS rows on `_milestones`/`_alternate` keys stay
  filtered via `isAllowedPropType` (rejecting non-standard DFS projections).
- **The Odds API isolation:** `eventPropsMarkets` and `apiMarketKeys` (`APIMarketKey`) stay untouched. Fallback stays at
  10 markets, and `KickSlipExportEnrich` skips markets absent from `apiMarketKeys` so lock-time enrichment never spends
  credits on unsupported or non-existent Odds API keys. Unlinked legs render cleanly as manual export entries.

### 3. ESPN box-score & game-log parsing, grading, and live progress

- **`internal/ingest/espn/boxscore.go`:**
  - Extend `PassingStats` with `Completions int`, `PassingAttempts int`, `Interceptions int`.
  - Extend `RushingStats` with `LongRushing int`.
  - Extend `ReceivingStats` with `Targets int`, `LongReception int`.
  - Add `DefensiveStats{Sacks float64, SoloTackles int, TotalTackles int}` as `Defense DefensiveStats` on
    `PlayerBoxStats`.
  - Pass `group.Name` (lowercased) into `applyBoxKey(p, groupName, key, val)` so `"interceptions"` sets
    `p.Passing.Interceptions` **only** when `groupName == "passing"`, never colliding with the defensive `interceptions`
    group.
  - Parse `completions/passingAttempts` (and `completions-passingAttempts`) with a small
    `parseSlashPair(val) (int, int)` helper so `"26/43"` sets `Completions = 26` and `PassingAttempts = 43` in one pass.
  - Parse `defensive` `"sacks"` with `parseStat(val)` (preserving `float64` half-sacks like `0.5` and `1.5`),
    `"soloTackles"` and `"totalTackles"` with `parseBoxInt(val)`.
- **`internal/ingest/espn/gamelog.go`:**
  - Add `colIndices` fields for `passComp`, `passAtt`, `passInt`, `longRush`, `targets`, `longRec` and emit `PASS_COMP`,
    `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`,
    and `XP_MADE` whenever their columns exist. Scope `INT` / `"interceptions"` to the `passing` category and `LNG` to
    its category (`rushing` → `longRush`, `receiving` → `longRec`).
- **`internal/grader/grader.go`:**
  - Add all 14 cases to `PlayerMarketStat(market, p)`: `PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`
    (`PassingYards + RushingYards`), `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`,
    `XP_MADE`, `SACKS` (`p.Defense.Sacks`), `SOLO_TACKLES`, `TACKLES_ASSISTS` (`p.Defense.TotalTackles`).
- **`internal/progress/props.go` and `internal/progress/situation.go`:**
  - Reuse the discrete Poisson helper (`evaluatePassTDs` generalized to
    `evaluateDiscreteCountProp(market, cur, line, unit, ...)`) for low-count discrete props: `PASS_TDS`, `RUSH_TDS`,
    `REC_TDS`, `PASS_INT`, `FG_MADE`, `XP_MADE` (monotonic: once `cur > line`, immediately returns early `StateWon` on
    `OVER` / `StateLost` on `UNDER`).
  - Add `propSpecs` entries for:
    - `PASS_COMP` (`cv: 0.25, monotonic: true, unit: "comp"`), `PASS_ATT` (`cv: 0.22, monotonic: true, unit: "att"`),
      `PASS_RUSH_YDS` (`cv: 0.28, monotonic: false, unit: "yds"`), `TARGETS`
      (`cv: 0.35, monotonic: true, unit: "tgts"`), `LONGEST_RUSH` (`cv: 0.55, monotonic: true, unit: "yds"`),
      `LONGEST_REC` (`cv: 0.50, monotonic: true, unit: "yds"`), `SACKS` (`cv: 0.70, monotonic: true, unit: "sacks"`),
      `SOLO_TACKLES` (`cv: 0.40, monotonic: true, unit: "tkl"`), `TACKLES_ASSISTS`
      (`cv: 0.35, monotonic: true, unit: "tkl"`).
  - Add `propSegmentUnit` cases (`1` for
    `RUSH_TDS`/`REC_TDS`/`PASS_INT`/`FG_MADE`/`XP_MADE`/`SACKS`/`SOLO_TACKLES`/`TACKLES_ASSISTS`/`TARGETS`; `5` for
    `PASS_COMP`/`PASS_ATT`/`LONGEST_RUSH`/`LONGEST_REC`; `25`/`50` for `PASS_RUSH_YDS`) and extend `scriptMultiplier`
    and `blowoutDampener` (passing volume/rec props follow the passing branch; rushing/TD props follow the rushing
    branch; kicking/defense follow conservative neutral or blowout rules).

### 4. Centralized market registry, pick board, analyzer, web, and external picks

- **Centralization (deepening `internal/db`):**
  - Update `db.IsPlayerMarket` and `db.MarketLabel` with all 14 markets.
  - Delegate `internal/seed/seed.go`'s `knownMarket`, `internal/analyzer/rules.go`'s `marketLabel`,
    `internal/web/protection.go`'s `isProtectionEligibleLeg` (for `OVER` legs), and `internal/eval/picks/types.go`'s
    `isPlayerPropMarket` to `db.IsPlayerMarket` / `db.MarketLabel` to eliminate four duplicated switch lists.
- **Pick board (`internal/board`):**
  - Add `CategoryDefense Category = "defense"` (`Label() -> "Defense"`) to `Categories`, `tabCategories`,
    `foldCategory`, `narrowCategory`, and `internal/board/player.go` (`playerCategories` and `isPlayerCategory`, renamed
    from `isOffensivePlayerCategory`).
  - Update `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` for all 14 markets (grouping
    `PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS` under `CategoryPassing`; `LONGEST_RUSH`, `RUSH_TDS` under
    `CategoryRushing`; `TARGETS`, `LONGEST_REC`, `REC_TDS` under `CategoryReceiving`; `FG_MADE`, `XP_MADE` under
    `CategoryKicking`; `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS` under `CategoryDefense`).
  - Keep `DualBook` filtering unchanged: only markets quoted by both `draftkings` and `fanduel` appear on the live pick
    board; single-book or DFS-only markets remain stored in `odds` for archive replay, CLV, and manual legs.
- **Analyzer (`internal/analyzer`):**
  - Add all 14 markets to `baselineHold` in `internal/analyzer/value.go` (`0.08` for `PASS_COMP`, `PASS_ATT`,
    `PASS_RUSH_YDS`, `LONGEST_RUSH`, `TARGETS`, `LONGEST_REC`; `0.09` for `PASS_INT`, `RUSH_TDS`, `REC_TDS`, `FG_MADE`,
    `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) so Price tag hold calculations stay accurate when two-way
    quotes are absent.
  - Extend `MatchupDefenseRank` in `internal/analyzer/rules.go` (`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `TARGETS`,
    `LONGEST_REC`, `REC_TDS` → `"pass"`; `LONGEST_RUSH`, `RUSH_TDS`, `PASS_RUSH_YDS` → `"rush"`).
- **Web (`internal/web` + `web/templates/partials.html`):**
  - Update `propMarketRank` (`internal/web/games.go`), `inferLegPosition` (`internal/web/protection.go`),
    `buildNFLversePlayerGames` / `positionPrimaryMarkets` / `defaultResearchMarket` / `buildMarketOptions`
    (`internal/web/research.go`), and the manual leg form `<select name="market_type">` in
    `web/templates/partials.html`.
- **External picks (`internal/eval/picks`):**
  - Add the 14 canonical market constants to `internal/eval/picks/types.go`, delegate `isPlayerPropMarket` to
    `db.IsPlayerMarket`, update `isValidMarket`, and expand `isValidPosition` to allow standard NFL defensive positions
    (`DE`, `DT`, `DL`, `EDGE`, `LB`, `ILB`, `OLB`, `CB`, `S`, `FS`, `SS`, `DB`, `NT`).
  - Extend `gradeNFLversePlayerProp` in `internal/eval/picks/evaluate.go` for the 5 markets whose columns already exist
    on `db.NFLversePlayerWeek` (`PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_TDS`, `TARGETS`, `REC_TDS`). The other 9 grade from
    archived ESPN box scores via `grader.GradeLeg` and return `parlay.NeedsGrading` on archive-free weeks.

## Verification

- **Standard checks:** Run `go generate ./...`, `golangci-lint run ./...`, and `go test -race ./...` (plus
  `good-vibes docs lint`).
- **Ingest & sandbox verification:** Unit tests in `internal/ingest/odds/props_test.go` verify every new canonical and
  book-specific alias key, `_alternate`/`_milestones` alt-tagging, DFS non-standard rejection, and that
  `eventPropsMarkets` and `APIMarketKey` remain unchanged. Sandbox registry tests confirm `week9PropMarkets` matches
  `odds.Client.Props` query encoding.
- **ESPN box-score, grading, and live progress verification:** Parse real fixtures
  (`summary_401873043.json`–`summary_401873050.json`, `gamelog_burrow.json`, `gamelog_chase.json`, `gamelog_hall.json`,
  `gamelog_kicker.json`) to prove:
  - `completions/passingAttempts` splits cleanly (`26/43` → `26`, `43`).
  - `"interceptions"` in `passing` populates `Passing.Interceptions` while defensive `"interceptions"` does not
    overwrite or cross-contaminate it.
  - Fractional sacks (`0.5`, `1.5`, `3`) grade exact `OVER`/`UNDER`/`PUSH` lines (`0.5` sacks vs line `0.5` → `Push`; vs
    `0.25` → `Won`; vs `1.5` → `Lost`).
  - Monotonic `LONGEST_RUSH` / `LONGEST_REC` and discrete count markets flip immediately to `StateWon`/`StateLost` when
    crossed live, and every new market returns `StateLive` (never unavailable) with populated segments.
- **Board, web, and phone-width UI verification:** Board unit tests verify `CategoryDefense`, market headings, ranks,
  prominence scales, and dual-book pairing; web handler tests verify manual leg creation/editing and Bet Research tabs
  for new markets; check pick-board category chips at 375px phone width so the 8-chip bar wraps or scrolls cleanly.
- **External picks end-to-end verification:** `internal/eval/picks` and `cmd/eval` tests parse and grade CSV rows for
  `PASS_COMP`, `LONGEST_RUSH`, `TARGETS`, `SACKS` (`0.5`), `FG_MADE`, `XP_MADE`, `PASS_RUSH_YDS`, `RUSH_TDS`, `REC_TDS`,
  `PASS_ATT`, `PASS_INT`, `LONGEST_REC`, `SOLO_TACKLES`, and `TACKLES_ASSISTS` against archived ESPN box scores (plus
  `nflverse_player_weeks` fallback for the 5 reusable columns) and compute line/prob CLV when archived pre-kickoff odds
  exist.

## Risks

- **Parlay API key drift:** Book-specific raw keys (e.g., DraftKings `player_tackles_+_assists` or Novig `exchange_*`)
  can be renamed upstream without errors, silently dropping quotes for that book. *Detection:* Raw `/props` responses
  stay archived in `api_responses`/`api_bodies` and can be compared against
  `GET /v1/sports/americanfootball_nfl/props/markets`.
- **Parlay API `/props` pagination/payload growth:** Adding 14 markets increases rows per game response. Because
  `Client.Props` already requests `limit=10000` and follows `x-next-offset` up to 5 pages, a large slate game could
  spill onto a second page (extra 3 credits). *Mitigation:* Keeping the explicit `propsMarkets` allowlist (excluding
  period, drive, and team-special markets) keeps single-game payloads well below 10,000 rows; monitor archive body sizes
  and `credits_used` after first live game-day pre-fill.
- **Ambiguous `"interceptions"` or `"tackles"` semantics:** ESPN uses `"interceptions"` in both `passing` and defensive
  `interceptions` groups; Parlay API uses `player_tackles` (DraftKings/Sleeper) for solo tackles alongside explicit
  `player_tackles_+_assists` / `player_tackles_and_assists`. *Mitigation:* Scope ESPN parsing by `group.Name` and pin
  both passing and defensive fixtures in `boxscore_test.go`; keep `player_tackles` mapped to `SOLO_TACKLES` and verify
  against live quotes on first sync.
- **Archive-free backtest gaps:** Nine of the 14 new markets have no column in `nflverse_player_weeks` (and
  `LONGEST_RUSH` / `LONGEST_REC` do not exist in nflverse weekly CSVs at all). External picks for those 9 markets on
  pre-archive seasons report `NeedsGrading` instead of fabricating results; documented clearly in
  `docs/reference/external-picks.md`.
- **Phone-width chip bar density:** Adding `Defense` brings the category chip bar from 7 to 8 chips. Verify at 375px
  width that chips remain readable and tappable without horizontal overflow bugs.

## TODO

### Phase 1: Canonical market registry, Parlay API ingest, and sandbox mirror

Complexity: medium (multi-package coordination across `db`, `ingest/odds`, `sandbox`, and `seed`, plus verifying every
canonical and book-specific Parlay API alias key and alt-tag rule while leaving The Odds API paths untouched)

Risk: medium (touches live Parlay API `/props` query filtering, alias mapping, and fail-closed sandbox URL matching
where a key typo silently drops markets or breaks sandbox replay)

- [x] Expand `internal/db/odds.go` (`IsPlayerMarket` and `MarketLabel`) with the 14 new canonical player prop markets,
      delegate `internal/seed/seed.go`'s `knownMarket` to `db.IsPlayerMarket`, and add unit tests in
      `internal/db/odds_test.go` and `internal/seed/seed_test.go`.
- [x] Expand `propsMarkets` and `propMarketAliases` (plus `_alternate`/`_milestones` alt-tag handling and newly observed
  `RUSH_REC_YDS` aliases) in `internal/ingest/odds/props.go` while leaving `eventPropsMarkets` and `apiMarketKeys`
  unchanged, sync `week9PropMarkets` in `internal/sandbox/registry.go`, update `docs/reference/data-sources.md`, and
  add unit tests in `internal/ingest/odds/props_test.go` and `internal/sandbox/`.

### Phase 2: ESPN box-score and game-log parsing, grading, and live progress

Complexity: medium (spans `ingest/espn`, `grader`, and `progress`, requiring group-scoped `"interceptions"` parsing,
fractional float sacks, and live probability models across counting, yardage, and monotonic max-play props)

Risk: medium (modifies final settlement math and live box-score parsing where mis-scoped interceptions or rounded
half-sacks directly misgrade real legs unless verified against real ESPN summary fixtures)

- [x] Expand `internal/ingest/espn/boxscore.go` (completions/attempts, passing-scoped interceptions, longest rush,
      receiving targets, longest reception, and defensive float sacks, solo tackles, and total tackles) and
      `internal/ingest/espn/gamelog.go` for matching game-log series, update `docs/reference/data-sources.md`, and add
      real fixture tests in `internal/ingest/espn/boxscore_test.go` and `gamelog_test.go`.
- [x] Add all 14 markets to `internal/grader/grader.go` (`PlayerMarketStat`), generalize discrete count tracking and add
      `propSpecs`, `propSegmentUnit`, `scriptMultiplier`, and `blowoutDampener` entries in `internal/progress/props.go`
      and `internal/progress/situation.go`, update `docs/reference/odds-math.md`, and add unit tests in
      `internal/grader/grader_test.go` and `internal/progress/props_test.go`.

### Phase 3: Pick board, analyzer baselines, and web surfaces

Parallel: surfaces

Complexity: medium (multi-package wiring across `board`, `analyzer`, `web`, and `web/templates`, adding the `Defense`
category while keeping `DualBook` filtering and 375px phone-width chip ergonomics intact)

Risk: medium (touches pick-board rendering, category chips, Research views, and manual leg forms where template and
layout regressions rely on handler tests and phone-width verification)

- [x] Add `CategoryDefense` and wire all 14 markets across `internal/board/board.go` and `internal/board/player.go`
      (categories, headings, ranks, prominence scales), add `baselineHold` and `MatchupDefenseRank` support in
      `internal/analyzer/value.go` and `internal/analyzer/rules.go` (delegating `marketLabel` to `db.MarketLabel`),
      update `docs/reference/analyzer-rules.md`, and add unit tests in `internal/board/` and `internal/analyzer/`.
- [x] Wire the 14 markets across `internal/web/games.go` (`propMarketRank`), `internal/web/protection.go` (delegating
  `isProtectionEligibleLeg` to `db.IsPlayerMarket`), `internal/web/research.go` (`buildNFLversePlayerGames`, primary
  market lists, and options), and `web/templates/partials.html` (leg form `<select name="market_type">`), trim and
  update `docs/concepts/slips.md` within its line budget, and add handler tests in `internal/web/`.

### Phase 4: External picks backtester expansion

Parallel: surfaces

Complexity: low (local, pattern-following expansion inside `internal/eval/picks` reusing `db.IsPlayerMarket`,
`grader.GradeLeg`, and existing `nflverse_player_weeks` columns)

Risk: low (read-only offline CLI evaluation path with comprehensive fixture test coverage and zero impact on live server
state)

- [x] Add the 14 canonical markets and defensive position codes to `internal/eval/picks/types.go` (delegating
      `isPlayerPropMarket` to `db.IsPlayerMarket`), extend `gradeNFLversePlayerProp` in
      `internal/eval/picks/evaluate.go` for the 5 markets already present in `nflverse_player_weeks` (`PASS_ATT`,
      `PASS_RUSH_YDS`, `RUSH_TDS`, `TARGETS`, `REC_TDS`), update `docs/reference/external-picks.md`, and add end-to-end
      CSV/backtest tests in `internal/eval/picks/` and `cmd/eval/picks_test.go`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
