## Done

- Added all 14 new canonical prop market cases (`PASS_COMP`, `PASS_ATT`, `PASS_INT`, `PASS_RUSH_YDS`, `LONGEST_RUSH`, `RUSH_TDS`, `TARGETS`, `LONGEST_REC`, `REC_TDS`, `FG_MADE`, `XP_MADE`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`) to `PlayerMarketStat` in `internal/grader/grader.go`.
- Generalized `evaluatePassTDs` to `evaluateDiscreteCountProp` in `internal/progress/props.go` (covering `PASS_TDS`, `RUSH_TDS`, `REC_TDS`, `PASS_INT`, `FG_MADE`, and `XP_MADE`), added `propSpecs` entries for the remaining 9 new markets, and extended `propSegmentUnit` for all 14.
- Extended `scriptMultiplier` and `blowoutDampener` in `internal/progress/situation.go` to classify passing volume/receiving, rushing/longest rush, combined pass+rush, TD scoring, kicking, and defensive markets.
- Updated `docs/reference/odds-math.md` with the new normal-model specs, discrete count model list, and situational script/blowout rules.
- Added unit tests in `internal/grader/grader_test.go` (all 23 player markets in `TestIsPlayerMarket` plus `TestGradeLeg_ExpandedMarkets` including fractional `SACKS` lines) and `internal/progress/props_test.go` (`TestEvaluateExpandedPlayerProps`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

All 23 canonical player prop markets now grade against `espn.BoxScore` and evaluate live in `internal/progress` without returning `UNAVAILABLE`. Phase 3 can wire `CategoryDefense`, board/analyzer baselines, and web surfaces.
