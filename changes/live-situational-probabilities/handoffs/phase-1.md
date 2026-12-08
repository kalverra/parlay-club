# Phase 1: Phase 1: Situation parser and game-market adjustments

## Done

### Task 1: Add `internal/progress/situation.go` with `Situation`, `parseSituation` (including ESPN…

- Added `internal/progress/situation.go` with `Situation`, `normalizeTeamAbbrev` (including ESPN aliases `HST`, `WSH`, `LAR`, `JAC`, `BLT`, `CLV`, `ARZ`), `parseSituation` (`& Goal`, `& Inches`, midfield `50`, and spot-only fallbacks), `expectedPoints`, and `effectiveRemainingFraction`.
- Added unit tests in `internal/progress/situation_test.go` covering situation parsing, EP monotonicity and 4th-down FG/punt behavior, and Q4 clock-bleed curves.

### Task 2: Wire `parseSituation`, zero-sum / neutral-baselined EP offsets (neutralized at…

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

### Task 1

`Situation.Possession` is normalized via `normalizeTeamAbbrev`; callers in `progress.go` and `props.go` should compare against `normalizeTeamAbbrev(game.HomeTeam)` / `normalizeTeamAbbrev(game.AwayTeam)` rather than raw `game.HomeTeam` / `game.AwayTeam` in case a game row uses an ESPN alias. Also note that `minLiveRemFrac` (0.005) floors `effectiveRemainingFraction` in very late Q4 (e.g., `Q4 1:10` multi-score or `Q4 0:40` one-score).

### Task 2

`evaluateLeg` already parses `sit, hasSit := parseSituation(...)`, `kickoff := isKickoff(game, baseRemFrac)`, and `effRemFrac := effectiveRemainingFraction(...)`, and `evaluateMonotonicNormalTotal` / `evaluateNormalOverUnder` now accept `muDelta` for Phase 2's `KICKER_PTS` FG-range boost. `evaluatePlayerProp` still receives `baseRemFrac` until Phase 2 wires `effRemFrac`, `scriptMultiplier`, and `scoringPropBoost` into player props.

## Files touched

- `internal/progress/progress.go`
- `internal/progress/progress_test.go`
- `internal/progress/props.go`
- `internal/progress/situation.go`
- `internal/progress/situation_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, lint reused, changed: internal/progress/progress.go, internal/progress/progress_test.go, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
