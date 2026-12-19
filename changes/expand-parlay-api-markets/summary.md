---
slug: expand-parlay-api-markets
run: 20261219-185830-expand-parlay-api-markets
outcome: done
generated: 2026-12-19T19:17:58Z
---

# Run summary: expand-parlay-api-markets

## Outcome

- Status: done
- Branch: expand-parlay-api-markets
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 8
- Duration: 17m56s
- Cost: $—
- Fresh input tokens: 1358971
- Cache read tokens: 14013952
- Cache write tokens: 0
- Output tokens: 157008

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 10363774 | $— |
| gemini-4-neon-medium | 5166157 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 11m36s | 65% |
| Gate checks | 1m46s | 10% |
| Review | 2m31s | 14% |
| Other | 2m2s | 11% |

## Phases

### Phase 1: Canonical market registry, Parlay API ingest, and sandbox mirror

Tasks:

- [x] Expand `internal/db/odds.go` (`IsPlayerMarket` and `MarketLabel`) with the 14 new canonical player prop markets, delegate `internal/seed/seed.go`'s `knownMarket` to `db.IsPlayerMarket`, and add unit tests in `internal/db/odds_test.go` and `internal/seed/seed_test.go`.
- [x] Expand `propsMarkets` and `propMarketAliases` (plus `_alternate`/`_milestones` alt-tag handling and newly observed `RUSH_REC_YDS` aliases) in `internal/ingest/odds/props.go` while leaving `eventPropsMarkets` and `apiMarketKeys` unchanged, sync `week9PropMarkets` in `internal/sandbox/registry.go`, update `docs/reference/data-sources.md`, and add unit tests in `internal/ingest/odds/props_test.go` and `internal/sandbox/`.

Phase totals: 2 checkpoints, 2m55s, $—, 1857176 input / 28009 output / 1669106 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Expand `internal/db/odds.go` (`IsPlayerMarket` and `MarketLabel`) with the 14 new…

- Added the 14 new canonical player prop markets (`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) to `db.IsPlayerMarket` and `db.MarketLabel` in `internal/db/odds.go`.
- Delegated `knownMarket` in `internal/seed/seed.go` to `db.IsPlayerMarket` for player prop markets instead of maintaining a duplicate list.
- Expanded `TestIsPlayerMarket` and `TestMarketLabel` in `internal/db/odds_test.go` to cover all 23 player markets and added `TestLoadAcceptsExpandedPlayerPropMarkets` in `internal/seed/seed_test.go` covering all 14 new markets.
- Extracted `resolveArchivedGamePlayer` from `resolvePlayer` in `internal/eval/picks/evaluate.go` to clear the pre-existing `gocyclo` lint failure (complexity 31 > 30).

### Task 2: Expand `propsMarkets` and `propMarketAliases` (plus `_alternate`/`_milestones` alt-tag…

- Added the 14 canonical market constants (`MarketPassComp`, `MarketPassAtt`, `MarketPassInt`, `MarketPassRushYds`, `MarketLongestRush`, `MarketRushTds`, `MarketTargets`, `MarketLongestRec`, `MarketRecTds`, `MarketFGMade`, `MarketXPMade`, `MarketSacks`, `MarketSoloTackles`, `MarketTacklesAssists`) in `internal/ingest/odds/props.go`.
- Expanded `propsMarkets` and `propMarketAliases` with all 14 new markets, book-specific aliases, and the newly observed `RUSH_REC_YDS` aliases while leaving `eventPropsMarkets` and `apiMarketKeys` unchanged.
- Added `isAltMarketKey` in `internal/ingest/odds/props.go` so `_alternate` and `_milestones` market-key suffixes set `isAltTag = true` when picking the primary line while keeping `isAllowedPropType` filtering DFS non-standard rows.
- Synced `week9PropMarkets` in `internal/sandbox/registry.go` to mirror `propsMarkets`, updated `docs/reference/data-sources.md` (bulk props, alias table, suffix alt-tag rule, and budget note), and added unit tests in `internal/ingest/odds/props_test.go` and `internal/sandbox/sandbox_test.go`.

### Phase 2: ESPN box-score and game-log parsing, grading, and live progress

Tasks:

- [x] Expand `internal/ingest/espn/boxscore.go` (completions/attempts, passing-scoped interceptions, longest rush, receiving targets, longest reception, and defensive float sacks, solo tackles, and total tackles) and `internal/ingest/espn/gamelog.go` for matching game-log series, update `docs/reference/data-sources.md`, and add real fixture tests in `internal/ingest/espn/boxscore_test.go` and `gamelog_test.go`.
- [x] Add all 14 markets to `internal/grader/grader.go` (`PlayerMarketStat`), generalize discrete count tracking and add `propSpecs`, `propSegmentUnit`, `scriptMultiplier`, and `blowoutDampener` entries in `internal/progress/props.go` and `internal/progress/situation.go`, update `docs/reference/odds-math.md`, and add unit tests in `internal/grader/grader_test.go` and `internal/progress/props_test.go`.

Phase totals: 2 checkpoints, 4m5s, $—, 2675945 input / 41999 output / 2451744 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Expand `internal/ingest/espn/boxscore.go` (completions/attempts, passing-scoped…

- Extended `espn.PassingStats`, `espn.RushingStats`, and `espn.ReceivingStats`, and added `espn.DefensiveStats` on `espn.PlayerBoxStats` in `internal/ingest/espn/boxscore.go`.
- Updated `applyStatGroup` / `applyBoxKey` to pass the lowercased group name, parse `completions/passingAttempts` via `parseSlashPair`, scope `interceptions` to `passing` only, parse `longRushing`, `receivingTargets`, and `longReception`, and scope `sacks` (`float64`), `soloTackles`, and `totalTackles` to `defensive`.
- Extended `internal/ingest/espn/gamelog.go` to emit `PASS_COMP`, `PASS_ATT`, `PASS_INT` (passing-scoped), `PASS_RUSH_YDS` (when passing yards exist), `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, and `XP_MADE`.
- Updated `docs/reference/data-sources.md` with the expanded box-score fields and game-log market series.
- Added real fixture tests in `internal/ingest/espn/boxscore_test.go` (`summary_401873043.json`, `summary_401873045.json`, `summary_401873050.json`, updated `summary_week9_featured.json` expectations) and `internal/ingest/espn/gamelog_test.go` (`gamelog_burrow.json`, `gamelog_chase.json`, `gamelog_hall.json`, `gamelog_kicker.json`, plus defensive interception isolation).

### Task 4: Add all 14 markets to `internal/grader/grader.go` (`PlayerMarketStat`), generalize…

- Added all 14 new canonical prop market cases (`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) to `PlayerMarketStat` in `internal/grader/grader.go`.
- Generalized `evaluatePassTDs` to `evaluateDiscreteCountProp` in `internal/progress/props.go` (covering `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, `PASS_INT`, `FG_MADE`, and `XP_MADE`), added `propSpecs` entries for the remaining 9 new markets, and extended `propSegmentUnit` for all 14.
- Extended `scriptMultiplier` and `blowoutDampener` in `internal/progress/situation.go` to classify passing volume/receiving, rushing/longest rush, combined pass+rush, TD scoring, kicking, and defensive markets.
- Updated `docs/reference/odds-math.md` with the new normal-model specs, discrete count model list, and situational script/blowout rules.
- Added unit tests in `internal/grader/grader_test.go` (all 23 player markets in `TestIsPlayerMarket` plus `TestGradeLeg_ExpandedMarkets` including fractional `SACKS` lines) and `internal/progress/props_test.go` (`TestEvaluateExpandedPlayerProps`).

### Phase 3: Pick board, analyzer baselines, and web surfaces

Tasks:

- [x] Add `CategoryDefense` and wire all 14 markets across `internal/board/board.go` and `internal/board/player.go` (categories, headings, ranks, prominence scales), add `baselineHold` and `MatchupDefenseRank` support in `internal/analyzer/value.go` and `internal/analyzer/rules.go` (delegating `marketLabel` to `db.MarketLabel`), update `docs/reference/analyzer-rules.md`, and add unit tests in `internal/board/` and `internal/analyzer/`.
- [x] Wire the 14 markets across `internal/web/games.go` (`propMarketRank`), `internal/web/protection.go` (delegating `isProtectionEligibleLeg` to `db.IsPlayerMarket`), `internal/web/research.go` (`buildNFLversePlayerGames`, primary market lists, and options), and `web/templates/partials.html` (leg form `<select name="market_type">`), trim and update `docs/concepts/slips.md` within its line budget, and add handler tests in `internal/web/`.

Phase totals: 2 checkpoints, 3m38s, $—, 3500861 input / 35874 output / 3259534 cache read / 0 cache write tokens

Checkpoints: task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `CategoryDefense` and wire all 14 markets across `internal/board/board.go` and…

- Added `CategoryDefense` (`"defense"`, label `"Defense"`) to `Categories`, `tabCategories`, `foldCategory`, `narrowCategory`, and `playerCategories` across `internal/board/board.go` and `internal/board/player.go` (renamed `isOffensivePlayerCategory` to `isPlayerCategory`).
- Wired all 14 new canonical player prop markets into `categoryFor`, `marketSectionHeading`, `marketRank`, and `lineProminenceScore` in `internal/board/board.go`, keeping `DualBook` filtering unchanged.
- Added the 14 market constants, `MatchupDefenseRank` pass/rush splits, and `db.MarketLabel` delegation for `marketLabel` in `internal/analyzer/rules.go`, and added `baselineHold` entries (`0.08` and `0.09`) in `internal/analyzer/value.go`.
- Updated the baseline hold table in `docs/reference/analyzer-rules.md`.
- Updated `internal/board/explorer_test.go` for the new `CategoryDefense` facet key and added unit tests in `internal/board/board_test.go`, `internal/analyzer/value_test.go`, and `internal/analyzer/signals_test.go`.

### Task 6: Wire the 14 markets across `internal/web/games.go` (`propMarketRank`)…

- Wired all 14 new canonical player prop markets into `propMarketRank` in `internal/web/games.go`, matching `board.marketRank` ordering.
- Delegated `isProtectionEligibleLeg` in `internal/web/protection.go` to `db.IsPlayerMarket` (keeping `ANYTIME_TD`'s `YES`/empty side rule) and updated `inferLegPosition` for QB (`PASS_ATT`, `PASS_COMP`, `PASS_INT`, `PASS_RUSH_YDS`), RB (`RUSH_TDS`, `LONGEST_RUSH`), and K (`FG_MADE`, `XP_MADE`).
- Updated `buildNFLverseResearchGameLog`, `positionPrimaryMarkets` (including defensive positions), `defaultResearchMarket`, and `buildMarketOptions` in `internal/web/research.go` for the 5 reusable nflverse markets and all 23 canonical prop markets.
- Added the 14 markets to the manual leg form `<select name="market_type">` in `web/templates/partials.html`.
- Updated `docs/concepts/slips.md` (Legs table, Defense chip, segmented bar summary) and trimmed prose to 713 lines, under its 725-line budget; `good-vibes docs lint` passes with 0 errors.
- Added unit and template tests in `internal/web/market_wiring_unit_test.go` covering protection eligibility, position inference, pill ranking, nflverse fallback markets, defensive research options, and `leg-form` rendering.

### Phase 4: External picks backtester expansion

Tasks:

- [x] Add the 14 canonical markets and defensive position codes to `internal/eval/picks/types.go` (delegating `isPlayerPropMarket` to `db.IsPlayerMarket`), extend `gradeNFLversePlayerProp` in `internal/eval/picks/evaluate.go` for the 5 markets already present in `nflverse_player_weeks` (`PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_TDS`, `TARGETS`, `REC_TDS`), update `docs/reference/external-picks.md`, and add end-to-end CSV/backtest tests in `internal/eval/picks/` and `cmd/eval/picks_test.go`.

Phase totals: 2 checkpoints, 6m51s, $—, 7145945 input / 47583 output / 6482780 cache read / 0 cache write tokens

Checkpoints: task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add the 14 canonical markets and defensive position codes to…

- Added the 14 canonical player prop market constants and defensive position codes (`DE`, `DT`, `DL`, `EDGE`, `LB`, `ILB`, `OLB`, `CB`, `S`, `FS`, `SS`, `DB`, `NT`) in `internal/eval/picks/types.go`, delegating `isPlayerPropMarket` to `db.IsPlayerMarket` and checking `isValidMarket` through it.
- Extended `gradeNFLversePlayerProp` in `internal/eval/picks/evaluate.go` for the 5 reusable `nflverse_player_weeks` markets: `PASS_ATT`, `PASS_RUSH_YDS`, `RUSH_TDS`, `TARGETS`, and `REC_TDS`.
- Updated `docs/reference/external-picks.md` with the 23 player prop markets, defensive positions, and archive-only vs. `nflverse_player_weeks` fallback coverage.
- Added CSV parsing, dual-grading/CLV/isolation, and CLI end-to-end tests in `internal/eval/picks/csv_test.go`, `internal/eval/picks/evaluate_test.go`, and `cmd/eval/picks_test.go`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
