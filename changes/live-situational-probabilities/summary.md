---
slug: live-situational-probabilities
run: 20261208-020851-live-situational-probabilities
outcome: done
generated: 2026-12-08T02:21:47Z
---

# Run summary: live-situational-probabilities

## Outcome

- Status: done
- Branch: live-situational-probabilities
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 4
- Duration: 12m5s
- Cost: $—
- Fresh input tokens: 687308
- Cache read tokens: 6898500
- Cache write tokens: 0
- Output tokens: 159456

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 5397772 | $— |
| gemini-4-neon-medium | 2347492 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 9m20s | 77% |
| Gate checks | 4s | 1% |
| Review | 1m18s | 11% |
| Other | 1m23s | 11% |

## Phases

### Phase 1: Situation parser and game-market adjustments

Tasks:

- [x] Add `internal/progress/situation.go` with `Situation`, `parseSituation` (including ESPN team-abbrev aliases, `& Goal`, `& Inches`, midfield `50`, and spot-only fallbacks), `expectedPoints`, and `effectiveRemainingFraction` (Q4 conservative clock bleed, neutral in Q1–Q3 and OT), along with unit tests in `internal/progress/situation_test.go`.
- [x] Wire `parseSituation`, zero-sum / neutral-baselined EP offsets (neutralized at `Q1 15:00` 0–0), and `effRemFrac` into `evaluateSpread`, `evaluateMoneyline`, `evaluateTotal`, and `evaluateTeamTotal` in `internal/progress/progress.go` while keeping `GameProgressPct` linear, with unit tests verifying kickoff anchoring, Over/Under and Home/Away symmetry, red-zone swings, kneel-down convergence, and missing-situation fallback.

Phase totals: 2 checkpoints, 4m3s, $—, 1477766 input / 47374 output / 1322318 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/progress/situation.go` with `Situation`, `parseSituation` (including ESPN…

- Added `internal/progress/situation.go` with `Situation`, `normalizeTeamAbbrev` (including ESPN aliases `HST`, `WSH`, `LAR`, `JAC`, `BLT`, `CLV`, `ARZ`), `parseSituation` (`& Goal`, `& Inches`, midfield `50`, and spot-only fallbacks), `expectedPoints`, and `effectiveRemainingFraction`.
- Added unit tests in `internal/progress/situation_test.go` covering situation parsing, EP monotonicity and 4th-down FG/punt behavior, and Q4 clock-bleed curves.

### Task 2: Wire `parseSituation`, zero-sum / neutral-baselined EP offsets (neutralized at…

- Added `isKickoff`, `marginEPOffset`, `totalEPDelta`, and `teamTotalEPDelta` helpers in `internal/progress/situation.go`.
- Wired `parseSituation`, zero-sum / neutral-baselined EP offsets (neutralized at `Q1 15:00` 0–0), and `effectiveRemainingFraction` into `evaluateSpread`, `evaluateMoneyline`, `evaluateTotal`, and `evaluateTeamTotal` in `internal/progress/progress.go`, while keeping `GameProgressPct` linear via `RemainingFraction`.
- Normalized team abbreviations in `teamScores` via `normalizeTeamAbbrev` so ESPN aliases match parsed situations consistently.
- Updated `evaluateMonotonicNormalTotal` and `evaluateNormalOverUnder` to accept `muDelta` (passing `0` from `internal/progress/props.go` for now).
- Added unit tests in `internal/progress/progress_test.go` (`TestEvaluateLegGameMarketsSituational`) covering kickoff anchoring with an opening-drive situation, Home/Away and Over/Under symmetry at `p0 = 0.50`, red-zone vs. backed-up 4th-and-long swings, Q4 kneel-down convergence with linear `GameProgressPct`, and missing/invalid/alias situation fallbacks.

### Phase 2: Player-prop game script and situational scoring boosts

Tasks:

- [x] Add `scriptMultiplier` and `scoringPropBoost` in `internal/progress/situation.go` and `resolvePlayerTeam` in `internal/progress/props.go`, wiring `effRemFrac`, bounded script multipliers, and proportional red-zone (`ANYTIME_TD`, `PASS_TDS`) plus FG-range (`KICKER_PTS`) boosts into `evaluatePlayerProp`, `evaluateAnytimeTD`, and `evaluatePassTDs` with unit tests covering trailing/leading scripts, OT neutrality, red-zone vs. 4th-down FG boosts, `leg.Team == nil` resolution, unknown-team fallback, and kickoff anchoring.

Phase totals: 1 checkpoints, 3m4s, $—, 738883 input / 23687 output / 661159 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `scriptMultiplier` and `scoringPropBoost` in `internal/progress/situation.go` and…

- Added `scriptMultiplier` and `scoringPropBoost` in `internal/progress/situation.go` to compute bounded (`[0.75, 1.25]`) regulation game-script multipliers (neutral in Q1 and OT) and possession-gated red-zone / FG-range boosts (`ANYTIME_TD`, `PASS_TDS`, `KICKER_PTS`).
- Added `resolvePlayerTeam` and `playerTeamMargin` in `internal/progress/props.go`, resolving `leg.Team` -> `player.TeamAbbrev` -> `db.StripPlayerTag(leg.PlayerName)` against normalized game teams with neutral fallback when unresolved.
- Wired `effRemFrac`, `scriptMultiplier`, and `scoringPropBoost` into `evaluatePlayerProp`, `evaluateAnytimeTD`, `evaluatePassTDs`, `evaluateMonotonicNormalTotal`, and `evaluateNormalOverUnder`.
- Added unit tests in `internal/progress/situation_test.go` and `internal/progress/props_test.go` covering trailing/leading scripts, OT neutrality, red-zone vs. 4th-down FG boosts, `leg.Team == nil` resolution, unknown-team fallback, Over/Under symmetry, and kickoff anchoring.

### Phase 3: End-to-end scenarios and living docs

Tasks:

- [x] Add multi-leg live-slip scenario tests in `internal/progress/progress_test.go` (trailing Q4 QB, kneel-down blowout, red-zone vs. 4th-and-long, missing situation fallback) and update `docs/reference/odds-math.md` to document the situational EP, Q4 clock-bleed, game-script, and red-zone/FG-range adjustments.

Phase totals: 1 checkpoints, 4m29s, $—, 4211590 input / 72218 output / 3851557 cache read / 0 cache write tokens

Checkpoints: task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add multi-leg live-slip scenario tests in `internal/progress/progress_test.go`…

- Added `TestEvaluateSlipSituationalScenarios` in `internal/progress/progress_test.go` covering four end-to-end multi-leg live-slip scenarios: trailing Q4 QB, kneel-down blowout, red-zone vs. 4th-and-long, and missing/malformed/unknown-team situation fallback.
- Updated `docs/reference/odds-math.md` to document `effectiveRemainingFraction` Q4 clock bleed, `expectedPoints` game-market offsets/deltas, `scriptMultiplier` game-script scaling, and `scoringPropBoost` red-zone and FG-range adjustments.
- Verified with `go test -race ./internal/progress/...`, `good-vibes docs lint`, `good-vibes verify lint`, and `good-vibes verify test`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
