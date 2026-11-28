# Design: Add Rush + Rec Yards player prop

## Context

The app currently defines eight player prop markets (`PASS_YDS`, `PASS_TDS`, `RUSH_YDS`, `RUSH_ATT`, `REC_YDS`,
`RECEPTIONS`, `ANYTIME_TD`, and `KICKER_PTS`) plus `TEAM_TOTAL` and the three game lines (`ML`, `SPREAD`, `TOTAL`).
Because SQLite stores `odds.market_type` and `legs.market_type` as unconstrained `TEXT` and keys `odds` on
`(game_id, book, market_type, team, player_name, side)`, a new two-sided Over/Under prop requires no schema migration.

Instead, market support is distributed across a fixed set of pure-Go seams that each enumerate known markets:

```mermaid
flowchart TD
  Ingest["internal/ingest/odds<br/>(propsMarkets, aliases, apiMarketKeys)"]
  DB["internal/db<br/>(IsPlayerMarket, MarketLabel, FormatSelection)"]
  Sandbox["internal/sandbox/registry.go<br/>(week9PropMarkets mirror)"]
  ESPN["internal/ingest/espn/gamelog.go"]
  Research["internal/web/research.go"]
  Eval["internal/eval/replay.go"]
  Board["internal/board<br/>(categoryFor, signals, highlights)"]
  Analyzer["internal/analyzer + modelv2/copula.go"]
  Grader["internal/grader/grader.go"]
  Progress["internal/progress/props.go"]
  Web["internal/web + web/templates/partials.html"]

  Ingest --> DB
  Sandbox -. "must match propsMarkets" .-> Ingest
  ESPN --> Research
  ESPN --> Eval
  DB --> Board
  DB --> Analyzer
  DB --> Grader
  DB --> Progress
  DB --> Web
```

Key invariants to preserve:

- **Flat Parlay API cost:** `odds.Client.Props` requests all prop markets in one 3-credit `/props` call (`limit=10000`).
  Adding one standard market adds zero browsing credits.
- **Lock-only Odds API enrichment:** `refresh.KickSlipExportEnrich` calls `EventPropsForMarkets` only for markets
  present on a locked slip that lack a DraftKings link or a `42.*` FanDuel link, translating via `odds.APIMarketKey`.
- **Dual-book pick board:** `board.BuildDualBook` surfaces only selections quoted by both DraftKings and FanDuel. On
  Parlay API, FanDuel emits `player_rush_reception_yds` while DraftKings emits `player_rushing_+_receiving_yards`, so
  alias normalization at ingest is required for both books to collapse onto `RUSH_REC_YDS`.
- **Sandbox URL parity:** `internal/sandbox/registry.go` mirrors `propsMarkets` in `week9PropMarkets`; any change to
  `propsMarkets` must update `week9PropMarkets` so replayed `/props` requests keep matching.

## Approach

Add `RUSH_REC_YDS` (`"Rush + Rec Yds"`) as a standard two-sided Over/Under player prop across every seam above.

### Data flow

```mermaid
flowchart LR
  subgraph Ingest["Ingest & Identity"]
    Parlay["Parlay API /props<br/>(+player_rush_reception_yds)"]
    TOA["The Odds API /events/{id}/odds<br/>(lock-only enrich)"]
    Norm["parseProps -> RUSH_REC_YDS"]
    Store[("odds table (no migration)")]
    Parlay -->|"FD: player_rush_reception_yds<br/>DK: player_rushing_+_receiving_yards"| Norm
    TOA -->|"player_rush_reception_yds"| Norm
    Norm --> Store
  end

  subgraph Stats["ESPN & Replay Stats"]
    GL["espn.GameLog"] -->|"rushYds + recYds"| GMap["Markets[RUSH_REC_YDS]"]
    Box["espn.BoxScore"] -->|"RushingYards + ReceivingYards"| LiveGrade["grader & progress"]
  end

  Store --> Board["board.BuildDualBook (CategoryRushing)"]
  GMap --> Research["Player & Bet Research"]
  Store --> Analyzer["EngineV2 + Combo Rules + Copula"]
```

### Module seams and key choices

1. **Canonical key and aliases (`odds`, `db`, `sandbox`)**
   - Export `odds.MarketRushRecYds = "RUSH_REC_YDS"` and append `player_rush_reception_yds` to `propsMarkets`,
     `apiMarketKeys`, and `sandbox.week9PropMarkets`.
   - Map `player_rush_reception_yds`, `player_rushing_+_receiving_yards` (DraftKings live key),
     `player_rushing_receiving_yards`, and `player_rush_rec_yds` in `propMarketAliases` to `MarketRushRecYds`.
   - Add `"RUSH_REC_YDS"` to `db.IsPlayerMarket` and `db.MarketLabel` (`"Rush + Rec Yds"`). `FormatSelection`,
     `BuildLegSelection`, `SameSelection`, and `SameLineGroup` already handle standard two-sided player markets via
     their default branches.

2. **ESPN game logs, auto-grading, live progress, and eval replay (`espn`, `grader`, `progress`, `eval`)**
   - `espn/gamelog.go`: initialize `Markets["RUSH_REC_YDS"]` whenever either rushing or receiving yard columns exist,
     recording `statOrZero(rushYds) + statOrZero(recYds)` per game.
   - `grader/grader.go`: in `PlayerMarketStat`, return
     `float64(player.Rushing.RushingYards + player.Receiving.ReceivingYards), true` for `"RUSH_REC_YDS"`.
   - `progress/props.go`: add `"RUSH_REC_YDS": {cv: 0.40, monotonic: false, unit: "yds"}` to `propSpecs`. Yardage can
     decrease on negative plays (`monotonic: false`), and combined scrimmage yards carry slightly lower relative
     variance than standalone rushing (`0.45`) or receiving (`0.50`) yards.
   - `eval/replay.go`: populate `"RUSH_REC_YDS"` in `buildNFLversePlayerGames` as `float64(r.RushYds + r.RecYds)`.

3. **Analyzer, copula, pick board, and web surfaces (`modelv2`, `analyzer`, `board`, `web`)**
   - `modelv2/artifact.go` & `modelv2/copula.go`: add `MarketRushRecYds = "RUSH_REC_YDS"` and map it to the player's
     role rushing/receiving copula proxy nodes (`RB1_RUSH_YDS` / `RB1_REC_YDS` fallback). `EngineV2` keeps its existing
     graceful fallback when a market has no GBDT tree in the embedded artifact, so no model retraining is required.
   - `analyzer`: add `marketRushRecYds = "RUSH_REC_YDS"` to `isPlayerPropMarket`, `isYardageMarket`, the rush
     predicates (`rushOver`, `MatchupDefenseRank`, and the v2 script-fit split), `marketLabel`, `grade.go`,
     `grade_v2.go`, `signals.go`, and `docs.go`. In `combo_rules.go`, extend `isInversePlayerPropPair` to warn on
     opposite-side same-player pairs combining `RUSH_REC_YDS` with `RUSH_YDS`, `RUSH_ATT`, `REC_YDS`, or `RECEPTIONS`.
   - `board`: map `"RUSH_REC_YDS"` to `CategoryRushing` in `categoryFor` (keeping the phone-first category chip bar
     compact rather than adding a ninth chip), set `lineProminenceScore` scale to `120.0`, and include `RUSH_REC_YDS` in
     `signals.go` and `highlights.go` rushing/scrimmage helpers.
   - `web`: add `"RUSH_REC_YDS"` to the manual leg form `<select>` in `web/templates/partials.html`, standalone game
     props in `internal/web/games.go`, injury protection tiers in `internal/web/protection.go`, and nflverse fallback
     logs / RB primary markets / market option lists in `internal/web/research.go`.

### Trade-offs and rejected options

- **Dedicated "Combo" category chip vs. `CategoryRushing`:** Rejected adding a new category chip because it crowds the
  375px phone chip bar for a single market mostly quoted on running backs. Grouping under `Rushing` keeps the bar clean
  while `Group by: Player`, `Group by: Grade`, and search still surface WR/TE scrimmage-yard props directly.
- **Retraining `modelv2` before launch:** Rejected because the embedded v2 artifact already supports markets without
  dedicated GBDT trees (such as `RUSH_ATT` and `KICKER_PTS`) via de-vigged pricing, copula proxies, and L5/nflverse
  overlays. Training can follow once archived `RUSH_REC_YDS` history accumulates.

## Verification

- Run `go generate ./... && golangci-lint run ./... && go test -race ./...` after every phase.
- **Ingest & alias parity:** Unit tests verify Parlay API `player_rush_reception_yds` (FanDuel) and
  `player_rushing_+_receiving_yards` (DraftKings) both parse to `RUSH_REC_YDS`, merge cleanly via `MergeProps`, and
  translate back to `player_rush_reception_yds` via `APIMarketKey` for lock-time Odds API enrichment.
- **Sandbox replay:** Existing `internal/sandbox` tests pass with the updated `week9PropMarkets` URL filter.
- **Stats, live progress, and grading:** Unit tests verify `espn.GameLog` sums rushing + receiving yards (including
  players with only one column present or negative yardage), `grader.GradeLeg` settles Over/Under/Push/Void from box
  scores, and `progress.EvaluateLeg` tracks yardage without premature monotonic settlement.
- **Board, analyzer, and web:** Unit tests verify dual-book pairing on the pick board (`CategoryRushing`), inverse
  same-player combo warnings (`RUSH_REC_YDS` vs. `RUSH_YDS`/`REC_YDS`), Build Grade scoring without panics or missing
  market labels, player research tabs, and manual leg creation via the leg form.

## Risks

- **Parlay API market-key drift:** If DraftKings or FanDuel changes its raw key string on Parlay API, `parseProps`
  silently drops those quotes and the market disappears from the dual-book board. Existing markets are unaffected, and
  raw responses remain inspectable in `api_responses` / `api_bodies`.
- **Sandbox replay mismatch:** Updating `propsMarkets` without updating `sandbox.week9PropMarkets` breaks sandbox prop
  replay immediately; Phase 1 updates both together and `internal/sandbox` tests catch any drift.
- **Missing market switch branch:** A forgotten switch branch in board, analyzer, or web could misclassify
  `RUSH_REC_YDS` as a game line or hide it in research. Each phase covers its package's switch branches with explicit
  `RUSH_REC_YDS` unit tests.

## TODO

### Phase 1: Core market identity, odds ingest, and sandbox replay

Complexity: low (follows the existing two-sided player prop pattern across three small packages with clear aliases and
no schema changes)

Risk: low (changes are additive to one new market and immediately verified by ingest, db, and sandbox unit tests)

- [x] Add `RUSH_REC_YDS` (`"Rush + Rec Yds"`) to `internal/db/odds.go` (`IsPlayerMarket`, `MarketLabel`), add
      `MarketRushRecYds`, `player_rush_reception_yds`, and DraftKings/defensive aliases to
      `internal/ingest/odds/props.go` (`propsMarkets`, `propMarketAliases`, `apiMarketKeys`), mirror the market key in
      `internal/sandbox/registry.go` (`week9PropMarkets`), and add unit tests in `internal/db`, `internal/ingest/odds`,
      and `internal/sandbox`.
- [x] Docs: add `player_rush_reception_yds` and its aliases to the Parlay API prop table in
  `docs/reference/data-sources.md`.

### Phase 2: Game logs, live progress, auto-grading, and eval replay

Parallel: surfaces

Complexity: low (each package adds one deterministic `rushYds + recYds` branch following existing yardage markets)

Risk: low (pure functions with no I/O or schema impact, verified directly by unit tests for game logs, box-score
grading, live probability, and replay)

- [x] Compute `RUSH_REC_YDS` from rushing + receiving yards in `internal/ingest/espn/gamelog.go` and
      `internal/eval/replay.go`, grade `RUSH_REC_YDS` from box scores in `internal/grader/grader.go`, and add
      `RUSH_REC_YDS` to `internal/progress/props.go`, with unit tests covering positive, zero, negative-yard, and
      push/void edge cases.
- [x] Docs: add `RUSH_REC_YDS` to the ESPN game log market list in `docs/reference/data-sources.md`.

### Phase 3: Analyzer, copula, pick board, and web surfaces

Parallel: surfaces

Complexity: medium (coordinates market switches across `modelv2`, `analyzer`, `board`, `web`, and HTML templates so
grading, combo warnings, research tabs, and leg forms stay aligned)

Risk: low (all branches are deterministic Go and template wiring isolated to `RUSH_REC_YDS`, covered by unit and handler
tests)

- [x] Wire `RUSH_REC_YDS` through `internal/modelv2` (`artifact.go`, `copula.go`) and `internal/analyzer` (`rules.go`,
      `combo_rules.go` inverse component-prop warnings, `grade.go`, `grade_v2.go`, `signals.go`, `docs.go`) with unit
      tests.
- [x] Wire `RUSH_REC_YDS` through `internal/board` (`board.go`, `signals.go`, `highlights.go`), `internal/web`
      (`games.go`, `research.go`, `protection.go`), and `web/templates/partials.html` (leg form market list) with unit
      and handler tests.
- [x] Docs: add `RUSH_REC_YDS` to the market table in `docs/concepts/slips.md` and update inverse-prop combo rule docs
  in `docs/reference/analyzer-rules.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
