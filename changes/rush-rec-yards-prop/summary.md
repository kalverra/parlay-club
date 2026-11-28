---
slug: rush-rec-yards-prop
run: 20261128-175508-rush-rec-yards-prop
outcome: done
generated: 2026-11-28T18:16:29Z
---

# Run summary: rush-rec-yards-prop

## Outcome

- Status: done
- Branch: rush-rec-yards-prop
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 19m30s
- Cost: $1.00
- Fresh input tokens: 625341
- Cache read tokens: 25210788
- Cache write tokens: 135917
- Output tokens: 117994

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1640795 | $0.54 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 24449245 | $0.47 |

## Phases

### Phase 1: Core market identity, odds ingest, and sandbox replay

Tasks:

- [x] Add `RUSH_REC_YDS` (`"Rush + Rec Yds"`) to `internal/db/odds.go` (`IsPlayerMarket`, `MarketLabel`), add `MarketRushRecYds`, `player_rush_reception_yds`, and DraftKings/defensive aliases to `internal/ingest/odds/props.go` (`propsMarkets`, `propMarketAliases`, `apiMarketKeys`), mirror the market key in `internal/sandbox/registry.go` (`week9PropMarkets`), and add unit tests in `internal/db`, `internal/ingest/odds`, and `internal/sandbox`.
- [x] Docs: add `player_rush_reception_yds` and its aliases to the Parlay API prop table in `docs/reference/data-sources.md`.

Phase totals: 2 checkpoints, 3m7s, $0.07, 2394627 input / 18071 output / 2292702 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `RUSH_REC_YDS` (`"Rush + Rec Yds"`) to `internal/db/odds.go` (`IsPlayerMarket`, `MarketLabel`), add `MarketRushRecYds`, `player_rush_reception_yds`, and DraftKings/defensive aliases to `internal/ingest/odds/props.go` (`propsMarkets`, `propMarketAliases`, `apiMarketKeys`), mirror the market key in `internal/sandbox/registry.go` (`week9PropMarkets`), and add unit tests in `internal/db`, `internal/ingest/odds`, and `internal/sandbox`.

- Added `RUSH_REC_YDS` to `db.IsPlayerMarket` and `db.MarketLabel` with the display label `Rush + Rec Yds`.
- Added `odds.MarketRushRecYds`, `player_rush_reception_yds` to `propsMarkets` and `apiMarketKeys`, and four ingest aliases
  (`player_rush_reception_yds`, `player_rushing_+_receiving_yards`, `player_rushing_receiving_yards`, `player_rush_rec_yds`).
- Mirrored `player_rush_reception_yds` in `sandbox.week9PropMarkets` so replayed `/props` requests keep matching.
- Added tests covering player-market identity and labels in `internal/db`, alias normalization, side expansion, and merging
  in `internal/ingest/odds`, and the replayed props market filter in `internal/sandbox`.

### Task 2: Docs: add `player_rush_reception_yds` and its aliases to the Parlay API prop table in `docs/reference/data-sources.md`.

- Added `player_rush_reception_yds` to the Parlay API prop table with its aliases
  `player_rushing_+_receiving_yards`, `player_rushing_receiving_yards`, and `player_rush_rec_yds`, mapped to
  `RUSH_REC_YDS`.
- Noted that FanDuel sends the canonical key and DraftKings sends the `+` alias, and that alias mapping is what lets the
  dual-book board pair their quotes.
- Added the market to the documented `/props` request, and refreshed the market and credit counts from 9 to 10 in the same
  doc where adding a market made them stale.

### Phase 2: Game logs, live progress, auto-grading, and eval replay

Tasks:

- [x] Compute `RUSH_REC_YDS` from rushing + receiving yards in `internal/ingest/espn/gamelog.go` and `internal/eval/replay.go`, grade `RUSH_REC_YDS` from box scores in `internal/grader/grader.go`, and add `RUSH_REC_YDS` to `internal/progress/props.go`, with unit tests covering positive, zero, negative-yard, and push/void edge cases.
- [x] Docs: add `RUSH_REC_YDS` to the ESPN game log market list in `docs/reference/data-sources.md`.

Phase totals: 2 checkpoints, 2m49s, $0.07, 2943721 input / 17137 output / 2835588 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Compute `RUSH_REC_YDS` from rushing + receiving yards in `internal/ingest/espn/gamelog.go` and `internal/eval/replay.go`, grade `RUSH_REC_YDS` from box scores in `internal/grader/grader.go`, and add `RUSH_REC_YDS` to `internal/progress/props.go`, with unit tests covering positive, zero, negative-yard, and push/void edge cases.

- `espn/gamelog.go` now emits a `RUSH_REC_YDS` series whenever either rushing or receiving yard columns exist, summing
  `statOrZero(rushYds) + statOrZero(recYds)` per game so a single missing column counts as zero.
- `grader.PlayerMarketStat` returns `RushingYards + ReceivingYards` for `RUSH_REC_YDS`, which also feeds
  `progress.EvaluateLeg` through the existing player-prop path.
- `progress/propSpecs` gains `RUSH_REC_YDS` at `cv: 0.40`, `monotonic: false`, `unit: "yds"`, so live progress can drop
  on negative plays and never settles early.
- `eval/replay.go` adds the market to the nflverse L5 fallback game logs as `RushYds + RecYds`.
- Tests cover positive, zero, negative-yard, combine-one-column-only, push, void, and missing-input cases in gamelog,
  grader, progress, and replay.

### Task 4: Docs: add `RUSH_REC_YDS` to the ESPN game log market list in `docs/reference/data-sources.md`.

- `docs/reference/data-sources.md` now lists `RUSH_REC_YDS` among the markets `espn.GameLog` populates, noting it is
  rushing plus receiving yards, emitted whenever either yard column exists, with a missing column counted as zero.

### Phase 3: Analyzer, copula, pick board, and web surfaces

Tasks:

- [x] Wire `RUSH_REC_YDS` through `internal/modelv2` (`artifact.go`, `copula.go`) and `internal/analyzer` (`rules.go`, `combo_rules.go` inverse component-prop warnings, `grade.go`, `grade_v2.go`, `signals.go`, `docs.go`) with unit tests.
- [x] Wire `RUSH_REC_YDS` through `internal/board` (`board.go`, `signals.go`, `highlights.go`), `internal/web` (`games.go`, `research.go`, `protection.go`), and `web/templates/partials.html` (leg form market list) with unit and handler tests.
- [x] Docs: add `RUSH_REC_YDS` to the market table in `docs/concepts/slips.md` and update inverse-prop combo rule docs in `docs/reference/analyzer-rules.md`.

Phase totals: 4 checkpoints, 12m48s, $0.85, 20363058 input / 77716 output / 19837834 cache read / 135917 cache write tokens

Checkpoints: task-5, task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Wire `RUSH_REC_YDS` through `internal/modelv2` (`artifact.go`, `copula.go`) and `internal/analyzer` (`rules.go`, `combo_rules.go` inverse component-prop warnings, `grade.go`, `grade_v2.go`, `signals.go`, `docs.go`) with unit tests.

- `modelv2` exports `MarketRushRecYds` and gives the market copula proxies: RB1/RB2 fall back to `RB1_RUSH_YDS` then
  `RB1_REC_YDS`, WR/TE use their own receiving node (then `RB1_RUSH_YDS`), and QB uses `GAME_TOTAL`. The artifact still
  has no dedicated GBDT tree, so `EngineV2` keeps its market-anchor and overlay fallback.
- `analyzer` treats `RUSH_REC_YDS` as a player prop, yardage market, and rush over. That turns on the median trap,
  shrinking role, teammate-out bump, favorable/tough matchup rush split, trailing-RB warning, clock-drain stack, v1
  sharp-line thresholds and diff text, and v2 RB role/script fit.
- Same-player inverse combo warnings now cover `RUSH_REC_YDS` against `RUSH_YDS`, `RUSH_ATT`, `REC_YDS`, and
  `RECEPTIONS`.
- `signals.go` sums `RushYds + RecYds` for research ranks and L5 opponent profiles.
- `docs.go` rule thresholds and `docs/reference/analyzer-rules.md` / `docs/reference/odds-math.md` list the market and
  its live-progress variance.
- Unit tests cover copula proxy selection and correlation, the missing GBDT fallback, inverse combo warnings, trailing
  RB, median trap, v1 sharp-line threshold, and research rank/materialized stat sums.

### Task 6: Wire `RUSH_REC_YDS` through `internal/board` (`board.go`, `signals.go`, `highlights.go`), `internal/web` (`games.go`, `research.go`, `protection.go`), and `web/templates/partials.html` (leg form market list) with unit and handler tests.

- `board` maps `RUSH_REC_YDS` to the Rushing chip, gives it a 120-yard prominence scale, treats it as a rush market for
  fits-slip badges and matchup ranks, and allows an Over as a B-grade stack partner.
- `web/games.go` ranks the combined market between rushing attempts and receiving yards on a player's prop pills, and
  `web/protection.go` makes an Over protection-eligible as an RB leg.
- `web/research.go` sums nflverse rushing plus receiving yards into a `RUSH_REC_YDS` fallback series, lists it among RB
  primary markets and the standard research/option order.
- `web/templates/partials.html` offers the market in the manual leg form select.
- Unit tests pin the board category, prominence scale, stack-partner rule, protection tier, and pill rank; handler tests
  cover the standalone game-props partial, RB research market tab/chart, the leg form option, and manual leg creation.

### Task 7: Docs: add `RUSH_REC_YDS` to the market table in `docs/concepts/slips.md` and update inverse-prop combo rule docs in `docs/reference/analyzer-rules.md`.

- `docs/concepts/slips.md` lists `RUSH_REC_YDS` in the leg market table as a two-sided player prop with the
  `James Cook Over 89.5 Rush + Rec Yds` selection example, and notes that the market groups under the Rushing category
  chip beside rush attempts and rush yards.
- Raised that doc's line budget from 615 to 620 and named the market table in the reason, so docs lint stays clean after
  the row and category note.
- `docs/reference/analyzer-rules.md` documents the same-player inverse pairs as `RUSH_REC_YDS` against `RUSH_YDS`,
  `RUSH_ATT`, `REC_YDS`, or `RECEPTIONS` on opposite `OVER`/`UNDER` sides, matching `isInversePlayerPropPair`, and
  places the market in the rush paths of `trailing_rb`, `stack_clock_drain`, `median_trap`, `tough_matchup`,
  `shrinking_role`, `teammate_out_bump`, and the sharp-line factors. Its `book_combo_restricted` table row now states the
  opposite-sides condition directly instead of leaving it to the prose.
- Corrected the design's analyzer seam list, which named a nonexistent `isRushMarket` helper.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
