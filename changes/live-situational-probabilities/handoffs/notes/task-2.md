## Done

- Added `isKickoff`, `marginEPOffset`, `totalEPDelta`, and `teamTotalEPDelta` helpers in `internal/progress/situation.go`.
- Wired `parseSituation`, zero-sum / neutral-baselined EP offsets (neutralized at `Q1 15:00` 0–0), and `effectiveRemainingFraction` into `evaluateSpread`, `evaluateMoneyline`, `evaluateTotal`, and `evaluateTeamTotal` in `internal/progress/progress.go`, while keeping `GameProgressPct` linear via `RemainingFraction`.
- Normalized team abbreviations in `teamScores` via `normalizeTeamAbbrev` so ESPN aliases match parsed situations consistently.
- Updated `evaluateMonotonicNormalTotal` and `evaluateNormalOverUnder` to accept `muDelta` (passing `0` from `internal/progress/props.go` for now).
- Added unit tests in `internal/progress/progress_test.go` (`TestEvaluateLegGameMarketsSituational`) covering kickoff anchoring with an opening-drive situation, Home/Away and Over/Under symmetry at `p0 = 0.50`, red-zone vs. backed-up 4th-and-long swings, Q4 kneel-down convergence with linear `GameProgressPct`, and missing/invalid/alias situation fallbacks.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`evaluateLeg` already parses `sit, hasSit := parseSituation(...)`, `kickoff := isKickoff(game, baseRemFrac)`, and `effRemFrac := effectiveRemainingFraction(...)`, and `evaluateMonotonicNormalTotal` / `evaluateNormalOverUnder` now accept `muDelta` for Phase 2's `KICKER_PTS` FG-range boost. `evaluatePlayerProp` still receives `baseRemFrac` until Phase 2 wires `effRemFrac`, `scriptMultiplier`, and `scoringPropBoost` into player props.

## Commit

feat(progress): apply situational EP and clock bleed to game markets

Live game-market probabilities now reflect field position, down and distance, and late-Q4 clock bleed while preserving kickoff anchoring, Over/Under and Home/Away symmetry, and a linear game clock bar.
