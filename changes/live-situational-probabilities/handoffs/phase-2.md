# Phase 2: Phase 2: Player-prop game script and situational scoring boosts

## Done

### Task 3: Add `scriptMultiplier` and `scoringPropBoost` in `internal/progress/situation.go` and…

- Added `scriptMultiplier` and `scoringPropBoost` in `internal/progress/situation.go` to compute bounded (`[0.75, 1.25]`) regulation game-script multipliers (neutral in Q1 and OT) and possession-gated red-zone / FG-range boosts (`ANYTIME_TD`, `PASS_TDS`, `KICKER_PTS`).
- Added `resolvePlayerTeam` and `playerTeamMargin` in `internal/progress/props.go`, resolving `leg.Team` -> `player.TeamAbbrev` -> `db.StripPlayerTag(leg.PlayerName)` against normalized game teams with neutral fallback when unresolved.
- Wired `effRemFrac`, `scriptMultiplier`, and `scoringPropBoost` into `evaluatePlayerProp`, `evaluateAnytimeTD`, `evaluatePassTDs`, `evaluateMonotonicNormalTotal`, and `evaluateNormalOverUnder`.
- Added unit tests in `internal/progress/situation_test.go` and `internal/progress/props_test.go` covering trailing/leading scripts, OT neutrality, red-zone vs. 4th-down FG boosts, `leg.Team == nil` resolution, unknown-team fallback, Over/Under symmetry, and kickoff anchoring.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

All game-market and player-prop situational adjustments are wired into `EvaluateLeg`; Phase 3 only needs multi-leg live-slip scenario tests in `internal/progress/progress_test.go` and documentation updates in `docs/reference/odds-math.md`.

## Files touched

- `internal/progress/progress.go`
- `internal/progress/props.go`
- `internal/progress/props_test.go`
- `internal/progress/situation.go`
- `internal/progress/situation_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: generate 700ms, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
