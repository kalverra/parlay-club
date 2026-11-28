# Phase 3: Phase 3: Analyzer, copula, pick board, and web surfaces

## Done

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

## Deviations

### Task 5

- The design named an `isRushMarket` helper in `internal/analyzer`; no such function exists. Rush membership lives in
  `rushOver`, `MatchupDefenseRank`, `resolveLegRole`, and the v2 script-fit switch, so those were all updated instead.

### Task 7

- Most of the analyzer-rules market wording landed with task 5 alongside the code it describes. This task checked it
  against `combo_rules.go` and `rules.go` and tightened the one summary row that left the opposite-sides condition
  implicit.

## Open issues

None.

## Next-phase notes

### Task 5

- `RUSH_REC_YDS` is deliberately mapped to the rush split for `MatchupDefenseRank`. A combined market also depends on
  passing defense, but the analyzer has no position-aware split here; revisit if research cards look misleading for
  receiving backs.
- The board and web surfaces from this phase still need the market. `docs/concepts/slips.md` still lists only the eight
  original player markets.
- Copula correlation for a same-player `RUSH_REC_YDS` plus `RUSH_YDS` pair is positive (0.5 with the current loading),
  so it correctly raises joint probability rather than tripping a conflict.

### Task 6

- `isReceivingMarket` in `board/signals.go` deliberately still excludes `RUSH_REC_YDS`. The receiving branch would pair a
  combined-yards prop on the underdog team with a favorite spread, which is the wrong game script.
- `analyzer.MatchupDefenseRank` still routes `RUSH_REC_YDS` through the rush split, so smash-matchup and matchup-sort
  badges only hear about rush defense. Task 5 flagged the same gap for receiving backs.
- The research chart renders whatever `RUSH_REC_YDS` series is present; ESPN game logs supply it, so the nflverse sum is
  only a fallback when the stored game log lacks the market.
- Task 7 still owns `docs/concepts/slips.md`; the board UI now shows the market under Rushing, so that doc's category
  wording should match.

### Task 7

- `docs/reference/data-sources.md` and `docs/reference/odds-math.md` already carry the ingestion/alias and live-progress
  entries from tasks 3–5, so no market doc still lists only the eight original player props.
- `analyzer.MatchupDefenseRank` still sends `RUSH_REC_YDS` through the rush defense split. That remains the one
  documented simplification: a receiving back's combined market also leans on pass defense.

## Files touched

- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/analyzer_test.go`
- `internal/analyzer/combo_rules.go`
- `internal/analyzer/combo_rules_test.go`
- `internal/analyzer/docs.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/rules.go`
- `internal/analyzer/signals.go`
- `internal/analyzer/signals_test.go`
- `internal/board/board.go`
- `internal/board/board_internal_test.go`
- `internal/board/board_test.go`
- `internal/board/highlights.go`
- `internal/board/signals.go`
- `internal/board/signals_test.go`
- `internal/modelv2/artifact.go`
- `internal/modelv2/artifact_test.go`
- `internal/modelv2/copula.go`
- `internal/modelv2/copula_internal_test.go`
- `internal/modelv2/copula_test.go`
- `internal/web/games.go`
- `internal/web/games_test.go`
- `internal/web/market_wiring_unit_test.go`
- `internal/web/protection.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/research_unit_test.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, task-7
- Verify: verify passed: test 600ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
