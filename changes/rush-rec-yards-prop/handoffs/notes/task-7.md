# Task 7: Document `RUSH_REC_YDS` in the market and combo-rule docs

## Done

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

- Most of the analyzer-rules market wording landed with task 5 alongside the code it describes. This task checked it
  against `combo_rules.go` and `rules.go` and tightened the one summary row that left the opposite-sides condition
  implicit.

## Open issues

None.

## Next-phase notes

- `docs/reference/data-sources.md` and `docs/reference/odds-math.md` already carry the ingestion/alias and live-progress
  entries from tasks 3–5, so no market doc still lists only the eight original player props.
- `analyzer.MatchupDefenseRank` still sends `RUSH_REC_YDS` through the rush defense split. That remains the one
  documented simplification: a receiving back's combined market also leans on pass defense.

## Commit

Document the rush and reception yards market

The market already moved through ingest, grading, analysis, the board, and web, but the market table still stopped at eight player props and the combo docs did not explain the new inverse pairs. These edits make the docs match the shipped market.
