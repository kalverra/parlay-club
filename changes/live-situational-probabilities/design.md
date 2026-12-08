# Design: Live situational probabilities

## Key decisions

- **Approach:** Add a pure situational layer inside `internal/progress` (`situation.go`) that parses the already-cached
  `games.situation` string, computes a conservative Q4 endgame clock-bleed curve, applies zero-centered expected-points
  (EP) offsets to game markets, and applies bounded game-script multipliers plus proportional red-zone / FG-range boosts
  to player props. Ruled out adding a DB migration for structured ESPN situation/timeout columns (keeps zero schema
  churn and works on existing fixtures) and ruled out polling live sportsbook odds or external probability feeds.
- **Touches:** `internal/progress` (`situation.go`, `progress.go`, `props.go`, and tests) and
  `docs/reference/odds-math.md`. Must not change `EvaluateLeg`'s public signature, `RemainingFraction` /
  `GameProgressPct` linearity, `db.Game` schema, ESPN ingest, pre-game analyzer grading, or UI templates.
- **Done when:** Live leg and slip hit chances move in the right football direction for trailing vs. leading scripts,
  kneel-down blowouts, red-zone drives, and 4th-down FG range; kickoff anchoring (`Q1 15:00`, `0-0`) and Over/Under
  symmetry hold; and missing or unparseable `Situation` strings fall back cleanly to the baseline model.

## Context

`internal/progress` is a pure package with no database, HTTP, or wall-clock dependencies. Every live probability in the
app flows through a single entry point:

```text
EvaluateLeg(leg db.Leg, game *db.Game, box *espn.BoxScore) LegProgress
```

Currently, `evaluateLeg` computes a single linear `remFrac = RemainingFraction(game.Status, game.Period, game.Clock)`
and passes it directly to:

- Game-line evaluators in `internal/progress/progress.go`: `evaluateSpread`, `evaluateMoneyline`, `evaluateTotal`, and
  `evaluateTeamTotal` (Normal model with fixed `sigmaMargin = 13.5`, `sigmaGameTotal = 13.5`, `sigmaTeamTotal = 9.5`).
- Player-prop evaluators in `internal/progress/props.go`: `evaluateAnytimeTD` and `evaluatePassTDs` (Poisson models),
  plus 7 Normal-model props in `propSpecs` (`PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS`, `RUSH_ATT`, `RECEPTIONS`,
  `KICKER_PTS`).

```mermaid
flowchart LR
  Game["db.Game<br/>scores, period, clock, situation"] --> Clock["RemainingFraction"]
  Clock -->|"linear remFrac"| Eval["Game & Prop Evaluators"]
  Box["espn.BoxScore"] --> Eval
  Leg["db.Leg<br/>odds, line, side, team, player"] --> Eval
  Eval --> LP["LegProgress<br/>LiveProb, GameProgressPct"]
```

Key constraints and invariants already tested in `internal/progress`:

- **Kickoff anchoring:** At `Q1 15:00`, `0-0`, `LiveProb` must equal `PreGameProb` (clamped to `[0.02, 0.98]`).
- **Bounds & convergence:** Live legs stay in `[0.01, 0.99]` and converge toward `0` or `1` as time expires; monotonic
  markets (`TOTAL`, `TEAM_TOTAL`, `RUSH_ATT`, `RECEPTIONS`, `KICKER_PTS`, `ANYTIME_TD`, `PASS_TDS`) still settle early
  to `CASHED`/`BUSTED` when `cur > line` (or `curTDs >= 1`).
- **Linear game clock bar:** `GameProgressPct = clamp((1 - RemainingFraction(...)) * 100, 0, 100)` drives the UI clock
  progress bar and timeline markers and must remain wall-clock linear.
- **Cached situation format:** `internal/ingest/espn/scoreboard.go:parseLiveSituation` stores `games.situation` as
  `"<TEAM> · <down> & <dist> at <SIDE> <YARD>"` (e.g. `"DAL · 2nd & 9 at HOU 44"`), or `"<TEAM> at <SIDE> <YARD>"` when
  `downDistanceText` is absent, and `nil` during breaks or when ESPN omits situation data. Timeouts are not stored.
- **Player team availability:** `leg.Team` is sometimes `nil` on player props; `box.Players` carries `TeamAbbrev` and
  `leg.PlayerName` may carry a trailing tag stripped by `db.StripPlayerTag`.

## Approach

Add `internal/progress/situation.go` containing four small, deterministic building blocks, then thread them into
`progress.go` and `props.go` without changing `EvaluateLeg`'s signature.

```mermaid
flowchart TD
  Game["db.Game"] --> BaseRem["RemainingFraction<br/>(linear, used by GameProgressPct)"]
  Game --> Parse["parseSituation<br/>(possession, down, dist, ydsToGoal)"]
  BaseRem --> Bleed["effectiveRemainingFraction<br/>(Q4 conservative kneel-down curve)"]
  Game --> Bleed
  Parse --> Bleed
  Parse --> EP["expectedPoints<br/>(piecewise table + 4th-down FG)"]
  Game --> Script["scriptMultiplier<br/>(Q2-Q4 margin, neutral in OT)"]
  Parse --> Boost["scoringPropBoost<br/>(red zone & FG range)"]
  Bleed --> GameEval["SPREAD / ML / TOTAL / TEAM_TOTAL"]
  EP --> GameEval
  Bleed --> PropEval["Normal & Poisson Prop Evaluators"]
  Script --> PropEval
  Boost --> PropEval
```

### 1. Situation parser (`parseSituation`)

```go
type Situation struct {
    Possession  string // normalized abbrev matching game.HomeTeam or game.AwayTeam
    Down        int    // 1..4, or 0 when only field spot is present
    Distance    int    // yards to first down (or YardsToGoal on "& Goal"), 0 if unknown
    YardsToGoal int    // 1..99 yards to opponent's end zone
    IsGoal      bool
}

func parseSituation(raw *string, homeTeam, awayTeam string) (Situation, bool)
```

- Normalizes team abbreviations (uppercase trim + ESPN alias map: `HST`→`HOU`, `WSH`→`WAS`, `LAR`→`LA`, `JAC`→`JAX`,
  `BLT`→`BAL`, `CLV`→`CLE`, `ARZ`→`ARI`).
- Supports the formats `parseLiveSituation` emits:
  - `"<POSS> · <1st|2nd|3rd|4th> & <N|Goal|Inches> at <SIDE> <YARD>"`
  - `"<POSS> · <1st|2nd|3rd|4th> & <N|Goal|Inches> at 50"` (midfield without team abbrev → `YardsToGoal = 50`)
  - `"<POSS> at <SIDE> <YARD>"` / `"<POSS> at 50"` (`Down = 0`, spot-only fallback)
- Computes `YardsToGoal`: `50` at midfield, `100 - yard` when `<SIDE>` matches `Possession` (own territory), and `yard`
  when `<SIDE>` matches the opponent (opponent territory). Validates `1 <= yard <= 50` and `1 <= YardsToGoal <= 99`.
- Returns `(Situation{}, false)` on `nil`, empty, unknown possession team, or unparseable text so callers degrade
  cleanly to the baseline model.

### 2. Expected points lookup (`expectedPoints`)

Deterministic piecewise linear EP table by `YardsToGoal` (1st-down baseline: `-1.2` at 99, `-0.2` at 90, `+0.8` at 75,
`+2.1` at 50, `+3.1` at 35, `+4.2` at 20, `+5.0` at 10, `+5.6` at 5, `+6.2` at 1), adjusted by down and distance:

- **2nd down:** `-0.35 - 0.06 * clamp(dist - 5, 0, 15)`
- **3rd down:** `-0.95 - 0.10 * clamp(dist - 4, 0, 16)`
- **4th down:** Inside FG range (`YardsToGoal <= 35`), floors EP at expected FG value (`~2.8` at 15 yds down to `~1.8`
  at 35 yds) so `4th & 8 at opp 20` retains realistic FG points; outside FG range, drops toward turnover-on-downs / punt
  value (`-1.4` to `+0.3`).
- **Spot-only (`Down == 0`):** Uses `0.5 * (baseEP - neutralDriveEP) + neutralDriveEP`.
- Clamped to `[-2.5, +6.5]`.

How EP applies to game markets (skipped at kickoff:
`period == 1 && baseRemFrac >= 0.999 && homeScore == 0 && awayScore == 0`):

- **`SPREAD` and `ML`:** Zero-sum margin offset `+ep` when the leg's team has possession, `-ep` when the opponent has
  possession, added to `cur + muRem` before dividing by `sigmaRem`. Preserves Home/Away symmetry.
- **`TOTAL`:** Zero-centered `epDelta = clamp(ep - neutralDriveEP, -2.0, +4.5)` with `neutralDriveEP = 1.0`, added to
  `muRem` for both Over and Under so average drives do not inflate Overs and `P(Over) + P(Under)` stays symmetric.
- **`TEAM_TOTAL`:** `epDelta = clamp(ep - neutralDriveEP, -1.5, +4.5)` when the leg's team has possession, `0` when the
  opponent has possession.

### 3. Endgame clock-bleed curve (`effectiveRemainingFraction`)

Computes `effRemFrac` for probability math while `RemainingFraction` (and `GameProgressPct`) stays linear:

- Active only in regulation Q4 (`period == 4`, `clockSec <= 180`) with non-nil scores. Disabled in Q1–Q3 and OT
  (`period >= 5`).
- **Multi-score lead (`abs(margin) >= 9`):** Smoothly scales `bleedFactor` from `1.0` at `180s` down to `0.35` at
  `<= 90s` (`0.25` when `hasSit && sit.Possession == leader`).
- **One-score victory formation (`1 <= abs(margin) <= 8` and `hasSit && sit.Possession == leader`):** Conservative
  window because timeouts are unavailable—ramps `bleedFactor` from `1.0` at `75s` down to `0.30` at `<= 40s`.
- **Tie game or trailing team with the ball:** `bleedFactor = 1.0` (two-minute drill).
- `effRemFrac = clamp(baseRemFrac * bleedFactor, minLiveRemFrac, 1.0)`. Both `muRem` (or `lambdaRem`) and `sigmaRem` use
  `effRemFrac` so late-game variance shrinks alongside remaining snaps.

### 4. Player-prop game script and situational scoring boosts

Resolve the player's team with `resolvePlayerTeam(leg, player, found)` in order: `leg.Team` → `player.TeamAbbrev` (when
`found`) → `db.StripPlayerTag(leg.PlayerName)`, normalized against `game.HomeTeam`/`game.AwayTeam`. If unresolved, use
neutral `scriptMult = 1.0` and zero scoring boost.

**Game-script multiplier (`scriptMultiplier(market, teamMargin, period)`):**

- Regulation only (`1 <= period <= 4`); OT returns `1.0`.
- Stage weight: Q1 `0.0` (preserves kickoff anchoring), Q2 `0.35`, Q3 `0.75`, Q4 `1.0`.
- Normalized margin: `m = clamp(float64(teamMargin)/14.0, -1.0, 1.0)`.
- Market rules (all bounded within `[0.75, 1.25]`):
  - `PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS`: `1.0 - 0.22 * stageWeight * m` (up when trailing, down when
    leading).
  - `RUSH_YDS`, `RUSH_ATT`: `1.0 + 0.22 * stageWeight * m` (up when leading, down when trailing).
  - `RUSH_REC_YDS`: `1.0` (pass and rush scripts offset).
  - `ANYTIME_TD`: `0.85` when leading by `>= 14` in Q4, else `1.0`.
  - `KICKER_PTS`: `0.75` when trailing by `>= 10` in Q4 (teams chase TDs), `1.10` when leading `1..13` in Q4, else
    `1.0`.

**Situational scoring boost (`scoringPropBoost`):** Applied only when `hasSit && sit.Possession == playerTeam` and not
at kickoff (`Q1 15:00`, `0-0`):

- **`ANYTIME_TD`** (proportional additive `Δλ = rzShare * lambdaFull`): active inside opponent 20 (`YardsToGoal <= 20`)
  on downs 1–3 (or 4th & `<= 2`), with `rzShare` ramping from `0.08` at opp 20 to `0.24` at opp 3 (halved on 3rd down).
  Scaling by `lambdaFull` keeps longshot and favorite TD props proportionally calibrated.
- **`PASS_TDS`** (proportional additive `Δλ = rzShare * lambdaFull`): active inside opponent 20 on downs 1–3 (or 4th &
  `<= 3`), with `rzShare` from `0.06` at opp 20 to `0.18` at opp 5 (halved on 3rd down).
- **`KICKER_PTS`** (additive expected points `Δpts` on `muRem`): active inside opponent 35 (`YardsToGoal <= 35`). On 4th
  down (`Distance >= 2` or `YardsToGoal > 5`), adds `+1.8` to `+2.5` pts by distance; on 1st–3rd down, adds `+0.6` to
  `+1.3` pts.

## Verification

- Run `go test -race ./internal/progress/...` and `golangci-lint run ./...` (plus `go test -short ./...`).
- **Kickoff anchoring:** All game markets and player props at `Q1 15:00`, `0-0` match `PreGameProb` within `1e-6`, both
  with `Situation == nil` and with an opening-drive `Situation` (`1st & 10 at own 25`).
- **Symmetry:** Opposite sides of `ML`, `SPREAD`, `TOTAL`, and `PASS_YDS` Over/Under at matching `p0 = 0.50` sum to
  `1.0` across red-zone, backed-up, and kneel-down states.
- **Directional football scenarios:**
  - Trailing QB in Q4 down 14 projects higher `PASS_YDS`/`PASS_TDS` live chance than the same stats in a tied game;
    leading RB up 14 in Q4 projects higher `RUSH_ATT`/`RUSH_YDS` than when trailing.
  - Up 14 with `1:10` left in Q4 pushes leader `ML`/`SPREAD` closer to `0.99` and dampens remaining prop rates more than
    linear `remFrac`, while `GameProgressPct` stays linear.
  - `1st & Goal at opp 5` down 2 boosts offense `ML`/`SPREAD`, `TOTAL` Over, `TEAM_TOTAL` Over, `ANYTIME_TD`, and
    `PASS_TDS` vs. `4th & 10 at own 20`.
  - `4th & 8 at opp 22` boosts `KICKER_PTS` Over without boosting `ANYTIME_TD`.
- **Edge cases & fallbacks:** `Situation == nil`, malformed string, unknown team abbrev, midfield `"50"`, `"& Goal"`,
  `"& Inches"`, spot-only `"DAL at HOU 44"`, ESPN alias (`"HST"`/`"WSH"`), overtime (`period == 5`), and player props
  with `leg.Team == nil` resolving via `box.Players[i].TeamAbbrev` or falling back neutrally.

## Risks

- **Unseen ESPN situation phrasing:** Live games occasionally emit unexpected `downDistanceText` formats (e.g., PATs,
  kickoffs, penalties). `parseSituation` fails closed to `(Situation{}, false)`, so the worst case is falling back to
  the baseline model rather than producing wild probabilities.
- **Over- or under-tuned constants:** EP offsets, script multipliers, or red-zone shares could feel too aggressive or
  too subtle on live Sunday games. All constants live together in `internal/progress/situation.go` with bounded caps and
  scenario tests, making post-Sunday tuning a single-file adjustment.
- **No timeout awareness:** In a 1-score game at `1:15` in Q4, a leader with possession might still face 3 defensive
  timeouts. Keeping the 1-score kneel-down ramp strictly under `75s` (full effect `<= 40s`) avoids premature lock-in.

## TODO

### Phase 1: Situation parser and game-market adjustments

Complexity: medium (parses varied ESPN situation strings, normalizes team aliases, and integrates zero-centered EP and
Q4 clock bleed across four game-line evaluators while preserving kickoff anchoring and symmetry)

Risk: medium (changes live hit-chance math for all game-line legs; unit tests verify parser edge cases, anchoring,
symmetry, and fallbacks, while real-world ESPN phrasing relies on fixture coverage)

- [x] Add `internal/progress/situation.go` with `Situation`, `parseSituation` (including ESPN team-abbrev aliases,
      `& Goal`, `& Inches`, midfield `50`, and spot-only fallbacks), `expectedPoints`, and `effectiveRemainingFraction`
      (Q4 conservative clock bleed, neutral in Q1–Q3 and OT), along with unit tests in
      `internal/progress/situation_test.go`.
- [x] Wire `parseSituation`, zero-sum / neutral-baselined EP offsets (neutralized at `Q1 15:00` 0–0), and `effRemFrac`
      into `evaluateSpread`, `evaluateMoneyline`, `evaluateTotal`, and `evaluateTeamTotal` in
      `internal/progress/progress.go` while keeping `GameProgressPct` linear, with unit tests verifying kickoff
      anchoring, Over/Under and Home/Away symmetry, red-zone swings, kneel-down convergence, and missing-situation
      fallback.

### Phase 2: Player-prop game script and situational scoring boosts

Complexity: medium (coordinates player-team resolution across leg, box score, and name tag with per-market script
multipliers and proportional red-zone / FG-range boosts across Normal and Poisson evaluators)

Risk: medium (alters live hit-chance numbers across all nine player-prop markets; unit tests check directionality,
bounds, neutral fallbacks, and kickoff anchoring, while calibration depends on synthetic scenarios)

- [x] Add `scriptMultiplier` and `scoringPropBoost` in `internal/progress/situation.go` and `resolvePlayerTeam` in
      `internal/progress/props.go`, wiring `effRemFrac`, bounded script multipliers, and proportional red-zone
      (`ANYTIME_TD`, `PASS_TDS`) plus FG-range (`KICKER_PTS`) boosts into `evaluatePlayerProp`, `evaluateAnytimeTD`, and
      `evaluatePassTDs` with unit tests covering trailing/leading scripts, OT neutrality, red-zone vs. 4th-down FG
      boosts, `leg.Team == nil` resolution, unknown-team fallback, and kickoff anchoring.

### Phase 3: End-to-end scenarios and living docs

Complexity: low (adds cross-market scenario tests and updates the existing odds-math reference doc with no production
code changes)

Risk: low (doc and test additions only, verified directly by `go test` and `good-vibes docs lint`)

- [x] Add multi-leg live-slip scenario tests in `internal/progress/progress_test.go` (trailing Q4 QB, kneel-down
      blowout, red-zone vs. 4th-and-long, missing situation fallback) and update `docs/reference/odds-math.md` to
      document the situational EP, Q4 clock-bleed, game-script, and red-zone/FG-range adjustments.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
