## Done

- Added `scriptMultiplier` and `scoringPropBoost` in `internal/progress/situation.go` to compute bounded (`[0.75, 1.25]`) regulation game-script multipliers (neutral in Q1 and OT) and possession-gated red-zone / FG-range boosts (`ANYTIME_TD`, `PASS_TDS`, `KICKER_PTS`).
- Added `resolvePlayerTeam` and `playerTeamMargin` in `internal/progress/props.go`, resolving `leg.Team` -> `player.TeamAbbrev` -> `db.StripPlayerTag(leg.PlayerName)` against normalized game teams with neutral fallback when unresolved.
- Wired `effRemFrac`, `scriptMultiplier`, and `scoringPropBoost` into `evaluatePlayerProp`, `evaluateAnytimeTD`, `evaluatePassTDs`, `evaluateMonotonicNormalTotal`, and `evaluateNormalOverUnder`.
- Added unit tests in `internal/progress/situation_test.go` and `internal/progress/props_test.go` covering trailing/leading scripts, OT neutrality, red-zone vs. 4th-down FG boosts, `leg.Team == nil` resolution, unknown-team fallback, Over/Under symmetry, and kickoff anchoring.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All game-market and player-prop situational adjustments are wired into `EvaluateLeg`; Phase 3 only needs multi-leg live-slip scenario tests in `internal/progress/progress_test.go` and documentation updates in `docs/reference/odds-math.md`.

## Commit

feat(progress): add situational scripts and scoring boosts to player props

Player prop live probabilities previously ignored score margin, Q4 clock bleed, and red-zone or field-goal position. Threading game-script multipliers and possession-gated scoring boosts into the prop evaluators moves live player chances in line with the football state while preserving kickoff anchoring and Over/Under symmetry.
