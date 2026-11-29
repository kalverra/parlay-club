---
id: analyzer-rules
title: Analyzer rules
type: reference
summary: Stable IDs, triggers, and examples for all 18 analyzer rules, plus v2 market-grounded grading, BuildDiagnostics, Process vs. Outcome, Gaussian copula, context overlays, and v1 rubric.
tags: [analyzer, rules, grades, pillars, copula, overlays, rubric, warnings, correlation, severity, slips, nfelo, nflverse, model, quarterback, props, player-stats]
---

# Analyzer rules

## Summary

`internal/analyzer` holds the sharp-friend checks and grading engines that run under a slip. `AnalyzeSlip(legs, games, stats)`, `EvaluateSlip(legs, games, stats)`, `ScoreLeg(leg, games, stats)`, and `ScoreSlip(legs, games, stats)` are pure and deterministic: no I/O, no clock, no network, and no LLM calls. `AnalyzeSlip` returns warnings with a stable rule ID, severity, message, and involved legs. `ScoreLeg` and `ScoreSlip` delegate to `ActiveEngine` (currently `EngineV2`, with `EngineV1` preserved in `BuiltInEngines()` for comparison). `RuleDocs()` and `GradeRubric()` expose live rule and rubric data for `/analyzer/guide`.

When nfelo's model is fresh, `hook` and `chalk` add a sentence about it, and `qb_drag` reads it for a downgraded quarterback. When player game logs exist, `median_trap` warns when a yardage over sits above recent game medians. When `nflverse` team EPA and player usage are fresh, `tough_matchup`, `shrinking_role`, `pace_clash`, and `td_spike_risk` fire alongside v2 role-archetype, EWMA, and expected-opportunity features. A game or leg without those optional inputs behaves cleanly and fails soft.

Rule IDs are stable across releases. A warning's severity is `Info`, `Warn`, or `Danger`.

## How rules see a slip

- Legs with market `OTHER`, an empty `GameID`, or a `GameID` missing from the game map are skipped by every rule and receive no grade (`Letter == ""`).
- Output is sorted by severity, `Danger` first, then by the first involved leg's position in the slip. Stable sorting keeps the same input in the same order.
- **Same team** means an equal `Team`. **Opponent** is the other team in the leg's game.
- **Favorite**: a `SPREAD` with a line below 0, or an `ML` with negative odds. **Underdog**: a `SPREAD` with a line above 0, or an `ML` with positive odds.
- **Passing/receiving over**: an `OVER` on `PASS_YDS`, `PASS_TDS`, `REC_YDS`, or `RECEPTIONS`.
- **Model data**: nfelo's pre-game spread, win probability, and QB adjustments for the game. `LoadSlipSignals` attaches it only when the game is `SCHEDULED` and the last successful `nfelo:projections` fetch is under 72 hours old. Otherwise the game has no model, and the model sentences and `qb_drag` stay quiet.
- **MarketScript**: `Game.MarketScript` derives consensus `HomeSpread`, `GameTotal`, `HomeImpliedTotal`, and `AwayImpliedTotal` strictly from already-cached `SPREAD` and `TOTAL` odds rows.
- **Player stats & EWMA usage**: `stats` maps ESPN athlete IDs to recent game logs per market (most recent first), `Position` from `roster_players`, deterministic `Role` (`RoleArchetype`: `QB`, `WR1`, `WR2`, `TE1`, `RB1`, `RB2` ranked by trailing team target or carry/snap share), `PlayerUsage` (requiring `>= 3` weeks for usage warning rules), and `PlayerEWMAUsage` (3-week half-life EWMA populated whenever `>= 1` prior week exists, including `ff_opportunity` expected opportunity and `cpoe`).
- **Role defense allowed**: `Game.HomeRoleDefense` and `Game.AwayRoleDefense` map opposing `RoleArchetype` values to per-game yards, receptions, TDs, and EPA allowed (`RoleDefenseProfile`) when `nflverse:season:{year}` is under 7 days old.
- **Team injuries (roster + summary merge)**: `Game.Injuries` maps each team abbreviation to its merged injury list. `LoadSlipSignals` combines `games.injuries_json` (ESPN summary, kept primary) with key-position injuries (`QB`, `RB`, `WR`, `TE`, `LT`, `C`, `CB`, `S`) from `roster_players.injury_status`, backfilling any player truncated past ESPN's 5-per-team summary cap.
- **External context signals**: `Game.ContextSignals` and `PlayerStats.ContextSignals` accept optional structured `ContextSignal` events (`injury`, `news`, `line_move`, `inactive`, with an optional `Unpriced` flag) consumed by `external_context_signals` without model retraining.
- **nflverse team EPA**: `Game.HomeEPA` and `Game.AwayEPA` hold league ranks (`1..32`, where `1` is toughest defense, highest offense, fastest pace, or highest pass rate) for `DefPassEPAAllowedRank`, `DefRushEPAAllowedRank`, `OffPassEPARank`, `PlaysPerGameRank`, and `PassRateRank` when `nflverse:season:{year}` is under 7 days old.
- **Sharp-book benchmarks**: `Game.Sharp` maps `SharpKey` (`MarketType`, `Team`, normalized `PlayerName`, `Side`) and `Game.SharpByLine` maps `SharpLineKey` (`SharpKey` + `LineKey`) to de-vigged `SharpQuote` benchmarks built by `BuildSharpBenchmarks` and `BuildSharpLineBenchmarks` over `db.CurrentOdds`. Books are tiered: **Tier 1** (`Pinnacle`, `Circa`, `Bookmaker`), **Tier 2** (`LowVig`, `BetOnline`), **Tier 3** (`market consensus` across `>= 3` traditional sportsbooks quoting the exact same line, excluding DFS pick'em apps and peer-to-peer exchanges), and **Tier 4** (`two_way` same-book Power de-vigging across `< 3` traditional books quoting both sides at that exact line). Two-way quotes pair when overround falls in `[0.95, 1.25]` and populate multiplicative `FairProb`, Power-devigged `PowerFairProb`, `VigPct`, and `BookCount`. One-sided markets (`ANYTIME_TD`) and unpaired quotes fail soft cleanly.
- When a rule's legs belong to more than one person, the message names each owner.

## Rule Set A: Correlation

| Rule                   | Severity | Fires when                                                                                          |
| ---------------------- | -------- | --------------------------------------------------------------------------------------------------- |
| `blowout_passing`      | `Warn`   | A spread at −7.0 or lower and a passing or receiving yards over on that team.                       |
| `trailing_rb`          | `Danger` | An underdog leg and a rushing over on that team.                                                    |
| `total_contradiction`  | `Danger` | A total under and at least two legs in that game that need points.                                  |
| `stack_clock_drain`    | `Info`   | A favorite spread, a rush over on that team, and a team total under on the opponent, same game.     |
| `stack_shootout`       | `Info`   | A pass over, a different receiver's over on the same team, and a game total over, same game.        |

### `blowout_passing` — Warn

A `SPREAD` leg with a line of −7.0 or lower and a `PASS_YDS` or `REC_YDS` `OVER` on the same team in the same game. One
warning per spread leg, listing every matching prop. A big favorite tends to run the clock in the fourth quarter, while
passing and receiving overs need the volume.

> If BUF -7.5 covers, they'll likely run the clock in Q4. Josh Allen Over 245.5 pairs better with a closer spread, or
> try MIA's WR for garbage time.

### `trailing_rb` — Danger

An underdog leg and a `RUSH_YDS`, `RUSH_REC_YDS`, or `RUSH_ATT` `OVER` on the same team in the same game. The underdog
leg is a `SPREAD` with a line of +4.5 or higher, or any underdog `ML`. Trailing teams stop running, so the rush over
fights the script.
One warning per underdog leg, listing every matching prop.

> MIA +6.5 means they're probably trailing, and trailing teams stop running. De'Von Achane's rush over fights that
> script.

### `total_contradiction` — Danger

A `TOTAL` `UNDER` and two or more legs in the same game that need points. The qualifying legs are `ANYTIME_TD` or any
passing/receiving over, on either team. One warning per total under.

> Under 44.5 needs a quiet game, but 2 other legs here need points. One of these sides is going to lose.

### `stack_clock_drain` — Info

A favorite `SPREAD`, a `RUSH_YDS`, `RUSH_REC_YDS`, or `RUSH_ATT` `OVER` on the same team, and a `TEAM_TOTAL` `UNDER` on
the opponent, all in the same game. The three picks share one quiet, run-heavy script, so this is a friendly note rather than a warning.

> Nice stack: BUF -7.5 covers, James Cook grinds the clock, MIA Team Total Under 17.5 stays quiet. These all win
> together.

### `stack_shootout` — Info

A `PASS_YDS` `OVER`, a `REC_YDS` or `RECEPTIONS` `OVER` by a different player on the same team, and a `TOTAL` `OVER` in
the same game. One warning per passing over, using the first matching receiver and total in slip order.

> Shootout stack: Josh Allen Over 245.5 Pass Yds, Khalil Shakir Over 54.5 Rec Yds, game Over 47.5. If it's a track meet,
> all three hit.

## Rule Set B: Weather

These rules read only outdoor games with a known forecast. Indoor games, games with a nil `Weather`, and legs whose game
is missing from the map are skipped.

| Rule           | Severity                                                                                         | Fires when                                                                              |
| -------------- | ------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------- |
| `wind`         | `Danger` at sustained wind ≥ 20 mph; otherwise `Warn` at sustained wind ≥ 15 mph or gusts ≥ 25 mph | A passing, receiving, kicking, or game-total `OVER` in that game.                       |
| `fake_weather` | `Info`                                                                                           | Precipitation > 0 and < 0.1 in/hr, wind < 10 mph, and a `TOTAL` `UNDER` in that game.   |

### `wind` — Danger or Warn

A windy forecast flags every `OVER` leg in the game on `PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS`, `KICKER_PTS`, or
`TOTAL`. One warning per game, listing every flagged leg. Gusts only raise the level to `Warn`; the message names the
sustained wind when it meets the 15 mph bar, otherwise the gusts.

> Heads up: 22 mph winds in Buffalo today. Passing and kicking overs take a real hit in that, so Josh Allen Over 245.5
> Pass Yds gets tougher. Field goals drop to about 77%.

### `fake_weather` — Info

Light rain without wind is not the scoring brake the slip might expect. Fires when precipitation is above 0 and below
0.1 in/hr, sustained wind is below 10 mph, and the game has at least one `TOTAL` `UNDER`. One warning per game, listing
every under.

> FYI: light rain without wind doesn't actually lower NFL scoring. Under 45.5 gets no extra help here.

## Rule Set C: Key numbers

| Rule                | Severity | Fires when                                                              |
| ------------------- | -------- | ----------------------------------------------------------------------- |
| `hook`              | `Warn`   | A `SPREAD` leg at exactly −3.5, −7.5, +2.5, or +6.5.                     |
| `total_key_number`  | `Info`   | A `TOTAL` leg whose line is within 0.5 of 37, 41, 43, 44, 47, or 51.     |

### `hook` — Warn

A spread sitting on the hook loses when the game lands on the key number. One warning per spread leg. At −3.5 the
message notes that about 15% of games land on exactly 3 and suggests buying to −3 or switching to the ML. At −7.5 it
suggests buying to −7 or switching to the ML. At +2.5 and +6.5 it says landing on 3 or 7 loses by the hook and suggests
buying to +3 or +7.

> BUF -3.5 is on the hook. About 15% of games land on exactly 3, and that's a loss here. Buying to -3 or switching to
> the ML is worth a look.

For a plus spread on the hook:

> MIA +2.5 is on the hook. Landing on exactly 3 loses by the hook. Buying to +3 is worth a look.

With fresh model data, `hook` appends one sentence. The cushion is the leg's line minus the model's spread for the same
team. At +2 or more the model sits farther from the key number and the sentence says the hook matters less. At −2 or
less the model is closer to the key number and the sentence says the leg asks for more than the model does. Between them
the sentence says the model sees it near the number too, so the hook is live. The trigger and severity do not change.

> BUF -7.5 is on the hook. Landing on exactly 7 loses by the hook. Buying to -7 or switching to the ML is worth a look.
> nfelo has it nearer -10, so the hook matters less.

### `total_key_number` — Info

A game total within half a point of a common NFL final total: 37, 41, 43, 44, 47, or 51. One warning per total leg. A
line exactly on a key number gets a different message than a line half a point away or between two keys.

> 43 is one of the most common NFL final totals. A half point either way decides it.

Between two key numbers:

> 43.5 sits right between 43 and 44, two of the most common NFL final totals. The half point matters here.

## Chalk

| Rule    | Severity | Fires when                             |
| ------- | -------- | -------------------------------------- |
| `chalk` | `Warn`   | Any leg with American odds of −230 or lower. |

### `chalk` — Warn

A heavy favorite adds little to the payout while still losing the slip often. One warning per qualifying leg. The payout
multiplier is `1 + 100/|odds|`, and the bust chance is `1 − |odds|/(|odds| + 100)`. The warning never caps a grade: its
payout note rides along in the price row, and the payout and bust numbers also appear in its fit reasons.

> This -300 leg only bumps the payout 1.33× but still busts the slip about 25% of the time.

On an `ML` leg with fresh model data, the message also gives nfelo's win probability for that team. Other markets keep
the plain sentence.

> This -300 leg only bumps the payout 1.33× but still busts the slip about 25% of the time. nfelo has BUF at about 76%
> to win.

## Model (nfelo)

| Rule      | Severity | Fires when                                                                                                                       |
| --------- | -------- | -------------------------------------------------------------------------------------------------------------------------------- |
| `qb_drag` | `Info`   | nfelo marks a team's QB down by 30 Elo or more and the slip has that team's favorite spread or moneyline, or an over on its passing, receiving, or team total. |

### `qb_drag` — Info

nfelo's QB adjustment is in Elo points, and 25 Elo is about a point of spread, so −30 Elo is about 1.2 points. The rule
reads the level of the adjustment, not a change: nfelo has no game-day feed, so the message never says a QB is out. It
fires for that team's favorite `SPREAD` or `ML` and its `OVER` on `PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS`, or
`TEAM_TOTAL`. An underdog spread, an underdog moneyline, a rush over, and an under stay quiet. One warning per game and
team, naming the QB and every matching leg; when two people own legs, it names both.

> nfelo marks down MIN's QB, Carson Wentz, by about 1.4 points. That drags on Adam's MIN -3 and Sam's MIN Team Total
> Over 20.5.

A game without fresh model data never triggers the rule.

## Props and player stats

| Rule          | Severity | Fires when                                                                                           |
| ------------- | -------- | ---------------------------------------------------------------------------------------------------- |
| `median_trap` | `Warn`   | A yardage over on a matched player with ≥ 3 games where the line is above the player's last-5 median. |

### `median_trap` — Warn

A yardage `OVER` (`PASS_YDS`, `RUSH_YDS`, `RUSH_REC_YDS`, or `REC_YDS`) on a matched player with at least 3 games in that
market this season,
whose line sits higher than their median over the last 5 games (or all season games when under 5). One warning per
qualifying leg.

> Khalil Shakir's last-5 median is 41 yards, so 52.5 is a stretch.

When the line is also below the player's season average, the message adds that the average is propped up by one big
game:

> Khalil Shakir's last-5 median is 41 yards, so 52.5 is a stretch. His 58-yard average is propped up by one big game.

An unmatched player (`PlayerID` is empty), an `UNDER` side, non-yardage markets (`RECEPTIONS`, `PASS_TDS`, `ANYTIME_TD`),
and players with fewer than 3 games stay quiet.

## nflverse Efficiency, Usage, and Pace

| Rule             | Severity | Fires when |
| ---------------- | -------- | ---------- |
| `tough_matchup`  | `Warn`   | Yardage or TD `OVER` facing an opposing defense ranked `#1`–`#5` in matching `DefPassEPAAllowed` or `DefRushEPAAllowed`. |
| `shrinking_role` | `Warn`   | Player prop `OVER` where last-2-game `OffensePct` dropped `>= 15` percentage points or `TargetShare` dropped `>= 8` percentage points vs. season average. |
| `pace_clash`     | `Warn`   | `TOTAL` `OVER` when both teams rank `#25`–`#32` in `PlaysPerGame` and `#23`–`#32` in `PassRate`, or `TOTAL` `UNDER` when both rank `#1`–`#8` in `PlaysPerGame` and `OffPassEPA`. |
| `td_spike_risk`  | `Info`   | `ANYTIME_TD` `YES` with `>= 3` TDs in last 3 games on `< 15%` target share and `< 8` carries/game, or `PASS_TDS` `OVER` with `>= 6` TDs in last 3 games on `<= 0` avg `TotalEPA`. |

### `tough_matchup` — Warn

A yardage or TD `OVER` (`PASS_YDS`, `PASS_TDS`, `REC_YDS`, `RECEPTIONS` against `DefPassEPAAllowedRank` `#1`–`#5`, or `RUSH_YDS`, `RUSH_REC_YDS`, `RUSH_ATT` against `DefRushEPAAllowedRank` `#1`–`#5`). One warning per qualifying leg. Missing or zero rank fails soft.

> BAL ranks #2 against the rush by EPA allowed, so James Cook Over 68.5 Rush Yds is a tough matchup.

### `shrinking_role` — Warn

A player prop `OVER` (`PASS_YDS`, `PASS_TDS`, `RUSH_YDS`, `RUSH_REC_YDS`, `RUSH_ATT`, `REC_YDS`, `RECEPTIONS`) on a matched player with `>= 3` usage weeks where the average `OffensePct` over the last 2 games dropped by at least 15 percentage points below the season average, or the last-2-game `TargetShare` dropped by at least 8 percentage points below the season average.

> Dalton Kincaid's snap share dropped from 78% on the season to 55% over the last 2 games — recent volume is fading for Dalton Kincaid Over 45.5 Rec Yds.

### `pace_clash` — Warn

A game `TOTAL` leg that fights both teams' pace and efficiency profile. Fires on `TOTAL` `OVER` when both teams sit bottom-8 (`#25`–`#32`) in `PlaysPerGameRank` and bottom-10 (`#23`–`#32`) in `PassRateRank`, and on `TOTAL` `UNDER` when both teams sit top-8 (`#1`–`#8`) in `PlaysPerGameRank` and `OffPassEPARank`.

> Both PIT and CLE sit bottom-8 in pace and bottom-10 in pass rate, so Over 42.5 needs a lot of efficiency.

### `td_spike_risk` — Info

Touchdown scoring outpacing underlying opportunity over the last 3 games (requires `>= 3` game logs and `>= 3` usage weeks):

- `ANYTIME_TD` `YES`: `>= 3` TDs in the last 3 games with `< 15%` last-3-game `TargetShare` and `< 8` carries/game.
- `PASS_TDS` `OVER`: `>= 6` passing TDs in the last 3 games with `<= 0` average `TotalEPA` over the last 3 games.

> Dawson Knox has 3 TDs in the last 3 games on a 11% target share and 0 carries/game — TD luck can cool off.

## Sportsbook eligibility

| Rule | Severity | Fires when |
| ---- | -------- | ---------- |
| `book_combo_ineligible` | `Danger` | Same-game duplicate selection, opposite sides of the same market, same-team `ML` + `SPREAD`, `ML` + opponent favorite `SPREAD` (`< 0`), or mutually exclusive `TEAM_TOTAL`s vs. `TOTAL`. |
| `book_combo_restricted` | `Warn` | Same-player inverse prop pair on opposite `OVER`/`UNDER` sides (`PASS_YDS` vs. `PASS_TDS`, `REC_YDS` vs. `RECEPTIONS`, `RUSH_YDS` vs. `RUSH_ATT`, `RUSH_REC_YDS` vs. `RUSH_YDS`/`RUSH_ATT`/`REC_YDS`/`RECEPTIONS`), duplicate player-market milestones, or `KICKER_PTS` paired with `TOTAL` or `TEAM_TOTAL`. |

### `book_combo_ineligible` — Danger

Same-game combinations that DraftKings and FanDuel reject on a single parlay or SGP: duplicate selections, opposite sides of the same market (`SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`, or same-player prop `OVER`/`UNDER`), same-team `ML` + `SPREAD`, `ML` on one team paired with a favorite `SPREAD` (`< 0`) on the opponent, or mutually exclusive `TEAM_TOTAL`s against a game `TOTAL`. Also powers inline pick-board heads-up notes via `analyzer.CheckComboConflict`.

> Heads up: DraftKings and FanDuel usually won't combine BUF ML with BUF -3.5 on the same slip.

### `book_combo_restricted` — Warn

Same-game combinations that DraftKings or FanDuel frequently drop or block from SGP builders: `KICKER_PTS` paired with `TOTAL` or `TEAM_TOTAL`, same-player inverse prop pairs (`PASS_YDS` vs. `PASS_TDS`, `REC_YDS` vs. `RECEPTIONS`, `RUSH_YDS` vs. `RUSH_ATT`, or `RUSH_REC_YDS` vs. `RUSH_YDS`/`RUSH_ATT`/`REC_YDS`/`RECEPTIONS`, on opposite `OVER`/`UNDER` sides), and duplicate player-market milestones.

> Heads up: DraftKings and FanDuel frequently block combining Tyler Bass Over 7.5 Kicking Pts with Over 47.5 on an SGP.

## Score Bands and Pillar Tones

Both `EngineV2` and `EngineV1` map clamped `0..100` integer scores to `A`–`F` letter grades:

| Letter | Range    | Description |
| ------ | -------- | ----------- |
| `A`    | `85–100` | Fair or better price with clean script alignment and no major red flags. |
| `B`    | `73–84`  | Solid market price or minor headwinds (including unverified one-way TD estimates). |
| `C`    | `60–72`  | Steep vig, an estimated same-game cut, or mixed script and context flags. |
| `D`    | `48–59`  | Heavy vig, a large estimated same-game cut, or multiple headwinds dragging down the ticket. |
| `F`    | `0–47`   | Junk price, severe script conflict, or stacked headwinds. |

In v2, each individual `PillarScore` (`0..100`) maps to one tonal UI badge: `good` (`>= 80`), `neutral` (`68–79`),
`warn` (`56–67`), or `bad` (`< 56`).

### BuildDiagnostics and Process vs. Outcome (`internal/analyzer/diagnostics.go`)

`EngineV2` populates `BuildDiagnostics` on every `LegGrade` and `SlipGrade` (see [Analyzer](../concepts/analyzer.md#build-grades-and-3-layer-progressive-disclosure) for the 3-layer UI):

- **Subdivided grade and descriptor**: `DisplayGrade` subdivides each band with `+`/`-` suffixes, and `Descriptor`
  assigns a two-word structural label (`Clean Build`, `Tight Build`, `Longshot`, `Vig Trap`, `Self-Sabotage`,
  `Wishful Build`, `Scratch-Off`) based on the dominant diagnostic driver rather than raw score alone.
- **Probability provenance and thin data**: `VegasImpliedProb` (`1 / decimalOdds`, or `1 / EstTicketDec` on a slip),
  `FairNoVigProb` (`FairRef.Prob`, `0` when unavailable), `RawModelProb` (unblended model probability, `0` when no
  model ran), `HoldPct`, `TicketHoldPct` (`1 - jointFair * EstTicketDec`, shown in the drawer as neutral "Book's cut
  on the whole ticket: ~N%" text), and `CorrTaxPct` (`1 - EstTicketDec / combinedDecimal`, the estimated same-game
  discount). When `FairRef.Source == ""`, `ThinData = true` suppresses the letter and shows a neutral "Not enough
  data to grade" pill (or "Not enough data to grade the whole ticket" on slips with any thin leg).
- **Signal Pills (`SignalPills`)**: capped at `3`, ordered by severity (`PillConflictingLegs`, `PillHeavySGPTax`,
  `PillSteepVig`, `PillLongshotVariance`, `PillPricedInNarrative`, `PillContextTrap`, `PillCorrelatedStack`,
  `PillSharpPrice`), each linking to a Layer 2 anchor (`synergy`, `book_cut`, `hit_rate`, `context`). `PillHeavySGPTax`
  appears only when the estimated same-game cut is at least `15%` (`v2HeavySGPCorrTaxPct`), so an ordinary two-leg SGP
  with the assumed `13.5%` cut does not carry it. Leg-count bloat and slip-level heavy-chalk pills are not emitted.
- **Why the line is here (`ContextRadar`)**: capped at `4` `ContextNote` items (sorted by severity then `Against` first),
  each carrying `Label`, `Explains` copy, and `Against` (which surfaces the strongest `Against` note as a `Heads up:`
  line on the glance card even on A grades, and adds a `Heads up` badge in the drawer).
- **Cleanup Nudge (`CleanupNudge`)**: optional one-line structural improvement (such as dropping heavy chalk `<= -230`
  or resolving a conflicting leg pair), omitted when a build is clean.

Post-game, `ClassifyProcessOutcome(letter, won)` and `ClassifyProcessResult(letter, result)` map pre-kickoff letter
grades (`A`–`B` vs. `C`–`F`, ignoring `+`/`-` suffixes) and settled `Won`/`Lost` outcomes onto four `ProcessOutcome`
values (`clean_hit` / `Clean Hit` / `positive`, `tough_beat` / `Tough Beat` / `neutral`, `total_bailout` /
`Total Bailout` / `warn`, `book_donation` / `Book Donation` / `bad`), returning the zero value for pushed, voided,
pending, or ungraded entries.

## v2 Grading Model (`ActiveEngine = EngineV2`)

`EngineV2` (`DefaultV2Config`) grades matched legs and slips from four components that add up exactly—`Price
efficiency`, `Script`, `Reach`, and `Cap`—emitting three display meters—`Price efficiency` (`price_vig`),
`Script Fit` (`script_fit`), and display-only `Hit Chance` (`hit_chance`)—while populating `CalibratedProb`,
`MarketProb`, `CorrMultiplier`, `Uncertain`, `Breakdown`, and backwards-compatible `Factors`. (`Stability & Tail Risk`,
`Context & Traps`, and weighted pillar rollups are removed.)

### Score, Display Meters, and Score Caps

| Context | Price efficiency | Script | Reach | Score caps |
| ------- | ---------------- | ------ | ----- | ---------- |
| Single leg | `evToPriceScore` on the edge scaled to `D = clamp(log2(decimal), 1/8, 2)` doublings | `0` | The leg's own `CalibratedProb` | `<= 72` (`C`) on `unpriced` `Danger` overlay or `Price efficiency < 45`; `<= 84` (`B`) on `unpriced` `Warn` overlay or `one_way_est` |
| Multi-leg slip | `evToPriceScore` on the ticket edge scaled by the summed leg doublings | Untaxed coherent stack `+3` (`CorrMultiplier >= 1.05` or a stack warning) | The slip's `CalibratedProb` joint | `<= 72` (`C`) on `Danger` conflict, `CorrMultiplier < 0.85`, `Price efficiency < 45`, or any `unpriced` `Danger` overlay; `<= 84` (`B`) on `Warn` conflict, any `unpriced` `Warn` overlay, or `one_way_est` |
| Leg on a 2+ leg slip | `CondProb * PayoutLift - 1` on `D = clamp(log2(PayoutLift), 1/8, 2)` doublings | `+3` for a positive pair with no conflict | The leg's marginal charge on the ticket | `<= 72` on a conflict or `unpriced` `Danger`; `<= 84` on a heads-up, `unpriced` `Warn`, or `one_way_est` |

A single-leg slip mirrors that leg's score, letter, meters, and `CalibratedProb` with `CorrMultiplier = 1.0`.

**Reach.** Reach charges the build for a chance too small to trust: `Rraw(p) = -3 * log2(0.25 / p)` below 25% and `0`
at or above it, rounded and floored at `-15`. A slip charges its calibrated joint, a standalone leg its own chance, and
a leg on a slip the marginal `Rraw(joint) - Rraw(without)` on the unfloored curve, clamped to `[-15, 0]`, so a fixed
slot on a long ticket still shows its cost. `V2Config.ReachPointsPerHalving` (`-3`), `ReachFreeProb` (`0.25`), and
`ReachFloor` (`-15`) tune it. When Reach is the largest negative row on a Long shot or Lottery ticket, the descriptor
becomes `Wishful Build` or `Scratch-Off`; it never caps or squeezes a letter.

Every grade carries `Breakdown` (`[]GradeComponent`) in key order: `price_efficiency` always, `script` when the stack
credit paid, `reach` always (a zero row included), and `cap` when a cap or the `0..100` clamp moved the score. The cap
row stores `Score - subtotal`; each row names a `Line` and an `Anchor`, and its signed drawer row scrolls there.

### Leg Fit and Roles

`EvaluateSlip` grades every graded leg in context when the slip has **two or more graded legs**. `attachLegFits`
overwrites the leg's `Letter`, `Score`, and `Breakdown` with that grade and fills `LegGrade.Fit` with context only:
`Role`, `CondProb`, `PayoutLift`, `PayoutShare`, `WithoutProb`, `TicketLine`, and `Reasons`. `ScoreLeg` still returns
the standalone grade, so board rows, the explorer, research, and eval leg bands read price; a leg on a slip shows the
one in-context letter everywhere else. Fit is leave-one-out: `CondProb` divides the leg's game-group copula joint by the
same group without the leg (cross-game legs divide by `1`), `PayoutLift` divides `EstTicketDec` by the ticket decimal
without it, and Price efficiency reads `CondProb * PayoutLift - 1` on `D = clamp(log2(PayoutLift), 1/8, 2)` doublings.
Reach charges the leg's ticket marginal, and the drawer's `TicketLine` prices the leg against the whole ticket:
`Adds 1.10× to a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not 4.8%.` `PayoutShare = 1 - 1/PayoutLift`
is the share of the payout, `WithoutProb = CalibratedProb / CondProb` is the chance without it, and the decimal reads
`about` when `CorrTaxPct > 0` because a same-game group makes it an estimate. A leg with no lift has no line, and a thin
slip has no `EstTicketDec` to quote. A cross-game leg with no warnings on a Realistic ticket equals its standalone
score; thin legs stay out of the fit ticket while the rest fit together.

Only signals that name the leg move its grade (a `Warning.LegIDs` match, its own copula pair, or unpriced findings):

| Signal on the leg | Grade effect | Reason names |
| ----------------- | ------------ | ------------ |
| Positive pair `>= 0.15`, no conflict | `+3` (`v2CoherentStackCredit`), role can be Stack piece | the partner leg and owner |
| Negative pair `<= -0.15` | Danger cap `<= 72`, Saboteur | the partner leg and owner |
| `trailing_rb`, `total_contradiction`, `book_combo_ineligible` | Danger cap `<= 72`, Saboteur | the warning message |
| `blowout_passing`, `book_combo_restricted` | Warn cap `<= 84`, Saboteur | the warning message |
| `chalk` | No cap; the payout note rides along as a reason | `"Adds 1.22× for an 18% chance to sink the ticket."` |
| Unpriced overlay `Danger` / `Warn` | `<= 72` / `<= 84`, same as standalone | the overlay detail |

Roles are assigned first match, in this order: **Saboteur** (a conflict cap applied), **Dead weight**
(`CondProb >= 0.95` or `PayoutLift < 1.10`), **Stack piece** (positive pair), **Anchor** (`CondProb >= 0.65`),
**Hail Mary** (`PayoutLift >= 2.5`), **Lone wolf**. Role copy roasts the build and the bet, never the picker: no +EV
lectures, no "bet fewer legs," no bankroll advice. `LegRole.Label()` returns the display tag.

### Prop Distributions, Shrinkage, and Calibration (`internal/modelv2`)

The embedded `v2.json.gz` artifact (`FeatureSchemaVersion = 1`) serves seven player prop markets with flat GBDT ensembles
predicting distribution parameters rather than point totals:

| Market | Distribution family | Parameters | Survival & tail risk |
| ------ | ------------------- | ---------- | -------------------- |
| `PASS_YDS`, `RUSH_YDS`, `REC_YDS` | `zero_adj_gamma` (also supports `zero_adj_lognormal`) | Zero-mass `pi0`, mean `mu`, shape `k` | `(1 - pi0) * Q(k, line * k / mu)`; exact mixture `CV` and `Skewness` |
| `RECEPTIONS`, `RUSH_ATT` | `negbin` | Mean `mu`, dispersion `r` | Log-space PMF sum (`<= 256`) or regularized incomplete beta `I` tail |
| `PASS_TDS` | `poisson` (optional `negbin` when `r` present) | Rate `lambda` | Exact Poisson–Gamma upper tail `P(floor(line)+1, lambda)` |
| `ANYTIME_TD` | `bernoulli` | Event probability `p` | Direct `p` for `YES` (or `1 - p` for `NO`), high-swing binary variance |

`RUSH_REC_YDS` has no dedicated GBDT tree in the current artifact. `EngineV2` prices it from the de-vigged market anchor,
the copula's rushing/receiving proxy nodes, and the same L5/nflverse overlays until a retrain adds a tree.

#### Offline real-line calibration and the `insufficient` state

Each `DistModelArtifact` records `RealLineStatus` (`"sufficient"` or `"insufficient"`) and `Provenance` (`data_source`,
`samples`, `seasons`, `weeks`, `books`, `cal_weeks`), while `ArtifactBundle.CalWeeks` aggregates calibration weeks across
markets:

- **With `--real-lines`**: `ml/export.py` joins archived pre-kickoff lines by `espn_id`, season, and week, splits
  chronologically by week (`60%` earliest weeks for tuning `MarketBlendWeight` in `[0.0, 1.0]` and selecting Platt vs.
  isotonic calibration; `40%` latest weeks for validation), and marks a market `"sufficient"` when it has `>= 2`
  distinct weeks, `>= 40` calibration rows (`MIN_REAL_CAL_SAMPLES`), and `>= 250` validation rows
  (`MIN_REAL_VAL_SAMPLES`).
- **`insufficient` state**: When `--real-lines` is omitted or any threshold above is unmet, `RealLineStatus` is
  `"insufficient"`, `Calibrator` is an identity Platt calibrator (`platt_a = 1.0, platt_b = 0.0`), `MarketBlendWeight`
  defaults to `0.80`, and model-vs-market gates are skipped for that market without substituting synthetic lines.
  Outcome-fit NLL against a naive EWMA-centered baseline still runs on real `nflverse` outcomes for every market.
- **Copula SGP check**: `ValidationSummary.SGPStatus` is `"sufficient"` only when `SGPCount >= 100` (`MIN_REAL_SGP_PAIRS`)
  real same-game line pairs exist; otherwise it is `"insufficient"` and the SGP log-loss gate is skipped.

Inference pipeline per prop leg:

1. **Weeks 1–5 Empirical Bayes shrinkage (`ShrinkFeatureSlice`)**: When `games_played < 5` (`ShrinkMaxGames = 5`),
   observed EWMA usage and production features shrink toward the matching `RolePrior` (`MARKET:ROLE`, falling back to
   position default then `MARKET:DEFAULT`) using `weight = n / (n + tau)` (`DefaultPriorStrength = 3.0`).
2. **Input adequacy check (`propInputsAdequate`)**: A prop leg produces a `ModelLean` only when player stats exist,
   `GamesPlayed >= 1`, and at least 75% (`nonNaN * 4 >= len(rawFeatures) * 3`) of raw features are non-NaN; otherwise
   `LegGrade.Lean` is `nil`.
3. **Post-hoc calibration**: The model's raw probability passes through the market's learned `platt` (logistic in
   logit space) or `isotonic` (monotone piecewise-linear) calibrator and clamps to `[0.01, 0.99]`.
4. **Gated market blend**: Only when `GateFile.MarketPassed(market)` is true and `GateFile.MatchesArtifact(bundle.SHA256)`
   holds does `EngineV2` blend `FairRef.Prob` with the calibrated model (`w * FairRef.Prob + (1 - w) * model`, with
   `HeightenedUncertaintyBlendBoost` `+0.15` capped at `1.0`), clamped to `FairRef.Prob ± MaxLeanShift` (`0.04`).
   Otherwise `CalibratedProb == FairRef.Prob`.

For `SPREAD` and `ML`, `nfelo` is surfaced as a `ModelLean` under `nfelo:SPREAD` and `nfelo:ML` rather than feeding the
un-gated letter probability.

### Model Lean and Real-Line Gate (`internal/modelv2/gates.go`)

`LegGrade.Lean` (`*ModelLean`) records an independent model's probability (`"v2 prop model"` for props, `"nfelo"` for
`SPREAD`/`ML`) alongside `FairRef.Prob`:

- **UI rendering**: The drawer renders the **Model lean** block (`"Our model leans <Side>: <X>% vs. market <Y>%."`)
  labeled `"Explain-only until it beats real lines"` when `CountsToward == false`, or `"Passed real-line check on <N>
  legs (<weeks>)"` when passed. The glance card renders the lean line (`ShowOnGlance`) only when `|ModelProb - FairProb| >= 4`
  percentage points (`0.04`).
- **Gate file (`internal/modelv2/artifacts/gates.json`)**: Embedded alongside `v2.json.gz` as `GateFile`:
  - `artifact_sha256` (`ArtifactSHA256`): hex SHA-256 of the decompressed `ArtifactBundle` payload; any mismatch causes
    `LoadEmbeddedGates` to return `nil` (explain-only).
  - `generated_at` (`GeneratedAt`): timestamp when the gate file was generated.
  - `markets` (`Markets`): map from market key (`"REC_YDS"`, `"nfelo:SPREAD"`, etc.) to `MarketGate` (`passed`,
    `provenance`, `log_loss_skill`, `brier_skill`, `flat_roi`).
  - `provenance` (`Provenance`): `data_source`, `samples`, `seasons`, `weeks`, `books`, `cal_weeks`.
- **Gate lifecycle & CI provenance rules (`ValidateGateProvenance`, `ValidateMarketGateProvenance`)**:
  - Ships with `markets: {}` (no passed gates; all markets explain-only).
  - Missing, malformed, or hash-mismatched `gates.json` leaves every market explain-only.
  - A `Passed` gate is valid in CI (`TestEmbeddedGates_ProvenanceRules`) only when `DataSource == "archive"`,
    `Samples >= 250` (`MinGateSamples`), `LogLossSkill > 0`, `FlatROI > 0`, `Weeks` is non-empty, and every evaluation
    week is strictly after `CalWeeks`.
  - Retraining `v2.json.gz` changes `ArtifactBundle.SHA256`, invalidating prior gates until re-evaluated on weeks after
    the new `CalWeeks`.

### Fair Reference Resolution (`resolveFairRef`)

Every `EngineV2` letter grade uses `FairRef.Prob` as its probability—never `nfelo`, `MarketScript`, the prop model, or
an assumed `÷ 1.045` retail vig fallback:

| Order | `FairSource` | Source | Notes |
| ----- | ------------ | ------ | ----- |
| 1 | `sharp` | Tier 1 (`Pinnacle`, `Circa`, `Bookmaker`) or Tier 2 (`LowVig`, `BetOnline`) | Exact line first (`Game.SharpByLine`), then `Game.Sharp` with normal line shift (`SpreadMarginStdDev = 13.45`, `GameTotalStdDev = 13.80`, `TeamTotalStdDev = 9.80`) on game lines. |
| 2 | `consensus` | Tier 3 (`>= 3` traditional books at exact line) | Exact line match required. |
| 3 | `two_way` | Tier 4 (`BuildSharpLineBenchmarks`) | Same-book Power de-vig at the leg's exact line, median across books. |
| 4 | `one_way_est` | `ANYTIME_TD` only | `ImpliedProb(odds) / (1 + AnytimeTDTypicalHold)` (`0.12`); capped at `B` (`84`) with `"Unverified Price"` descriptor. |
| 5 | `""` (none) | No reference | `ThinData = true`, `Letter == ""`, neutral `"Not enough data to grade"` pill. |

### Display Meter and Scoring Mechanics

- **`Price efficiency` (`price_vig`)**: Scores what a leg or ticket paid against the fair reference, scaled onto one
  payout doubling. `D` counts doublings, and a leg's `D = clamp(log2(decimal), 1/8, 2)`. Its edge is
  `FairEV(CalibratedProb, leg.Odds)`, rescaled as `(1 + EV)^(1/D) - 1` before it reads the curve; an even-money leg has
  `D = 1`, so it scores exactly what its raw edge always scored. A leg on a slip uses `CondProb * PayoutLift - 1` with
  `D = clamp(log2(PayoutLift), 1/8, 2)`. A multi-leg slip uses the ticket edge `jointProb * EstTicketDec - 1` and
  `D = sum(D_i) * ln(EstTicketDec) / ln(combinedDecimal)`: the leg doublings summed and shrunk by the same-game payout
  cut, so a stack that pays less also scores on less. `V2Config.PayoutDoublingMin` (`1/8`, about `-1100`) keeps a huge
  favorite from blowing up the scale, and `PayoutDoublingMax` (`2`, about `+300`) stops a long shot from collecting
  extra relief. Piecewise-linear `PriceCurveAnchors`: `+2% -> 92`, `0% -> 86`, `-4.5% -> 77`,
  `-9% -> 67`, `-15% -> 55`, `-25% -> 42`. Leg count never lowers the build letter (no `ParlayVigDragStep`, no
  slip-level chalk drag, and no leg-count-only caps or nudges). **Same-game ticket price**: `EstTicketDec` (the product
  of per-game estimated payouts) drives the slip `Price efficiency`, `TicketHoldPct`, and `VegasImpliedProb`; see
  [Estimated same-game payout](odds-math.md#estimated-same-game-payout) for the formula and hold table.
  `CorrTaxPct = 1 - EstTicketDec / combinedDecimal` is exposed on `SlipGrade` and its diagnostics. A coherent stack
  (`CorrMultiplier >= 1.05` or a `stack_shootout` / `stack_clock_drain` warning, with no conflict) earns one `+3`
  script credit; the copula joint already carries the correlation, so there is no separate `+4`/`+6` bonus. Copy always
  cites American odds and fair prices, never `"+EV %"`.
- **`Script Fit` (`script_fit`)**:
  - *Single leg*: starts at `75` and adjusts for spread/total alignment on rushing Overs/Unders (`+12` when favored
    `<= -7.0`, `+6` at `<= -3.5`, `-12` at `>= +4.5`, `-18` at `>= +7.0` for rush Overs) and passing/receiving
    Overs/Unders (`-8` on double-digit favorites `<= -10.0` or low totals `<= 39.5`; `+8` on shootouts `>= 48.0`).
    Shown as a display meter and context note without moving the leg's letter.
  - *Multi-leg slip*: maps copula `CorrMultiplier` (`>= 1.10 -> 90..98`, `1.05..1.10 -> 82..89`, `0.95..1.05 -> 75`,
    `0.85..0.95 -> 45..62`, `< 0.85 -> 15..44`), capped at `<= 44` for `Danger` script conflicts (`trailing_rb`,
    `total_contradiction`), `<= 62` for `Warn` conflicts (`blowout_passing`), and floored at `>= 86` for clean positive
    stacks with `CorrMultiplier >= 1.0`.
- **`Hit Chance` (`hit_chance`)**: Display-only neutral meter (`ToneNeutral`) showing `round(prob * 100)` against the
  Reach bar (`>= 25%` Realistic, `10-25%` Fun shot, `2-10%` Long shot, `< 2%` Lottery ticket). The meter itself never
  moves the build letter, changes the descriptor, or caps slip size. Heavy chalk (`<= -230`) appears once as a payout
  note in `Price efficiency` (e.g., `"-300 pays 1.33×"`).
- **`Reach`**: Charges the build for a chance too small to trust. `Rraw(p) = -3 * log2(0.25 / p)` below 25% and `0`
  at or above it; the component is `round(max(-15, Rraw))` (see
  [Score, Display Meters, and Score Caps](#score-display-meters-and-score-caps)). A slip charges its calibrated joint, a
  standalone leg its own calibrated chance, and a leg on a slip the marginal cost on that ticket. When Reach is the
  largest negative row, the descriptor becomes `Wishful Build` (Long shot) or `Scratch-Off` (Lottery ticket).
  `V2Config.ReachPointsPerHalving`, `ReachFreeProb`, and `ReachFloor` hold the constants. Reach never caps or squeezes
  the letter.
- **`On pace` (`analyzer.OnPaceFor`)**: Projection only, set by the web layer's `analyzerView` with the slip's target
  size (`slips.TargetLegs`: every member's `LegsPerMember` quota, or the legs already on the slip when that is larger).
  It returns `ok == false` when the slip has no `Reach`, when `target <= legsOnSlip`, or when no leg is graded. With
  `n` graded legs (non-empty `Letter`, not `ThinData`) the per-leg chance is the geometric mean
  `p = CalibratedProb^(1/n)`, and the projection is `CalibratedProb * p^(target - legsOnSlip)`. The joint's geometric
  mean already carries same-game correlation. A one-leg slip projects from that leg's own chance and keeps its
  standalone letter. The projected chance bands through the same `ReachFor` thresholds, and `OnPace.Line` reads
  `"On pace for a Lottery ticket: about 0.5% at 6 legs. Somebody grab a favorite."` (`Realistic` takes no article and
  gains `"Responsible. Boring, but responsible."`; `Long shot` gains `"Bring snacks."`). `GradeView.OnPaceChip` shows
  the short glance/tray label (`"On pace: Lottery ticket · 0.5% at 6"`) and `GradeView.OnPaceLine` the full drawer
  line. The projection never touches `Letter` or `Score`, and it disappears once the slip reaches its target or once the
  slip locks.

### Gaussian Copula Script Scoring (`CopulaArtifact.EstimateJoint`)

Multi-leg slips compute joint hit probability deterministically without random jitter:

1. Legs are grouped by `GameID`; independent games multiply (`CorrMultiplier = 1.0` across games). Each multi-leg
   game group also runs its own copula estimate so the ticket can be priced off that game's correlated joint.
2. Each same-game leg resolves to a canonical node (`TEAM_MARGIN`, `GAME_TOTAL`, `<ROLE>_<MARKET>`, or
   `OPP_<ROLE>_<MARKET>`) with direction sign `+1` (`OVER`/`YES`/team line) or `-1` (`UNDER`/`NO`).
3. Each game selects its correlation matrix from `CopulaArtifact`: `heavy_favorite` when `|HomeSpread| >= 7.0`,
   `shootout` when `GameTotal >= 48.0`, otherwise `neutral`. Same-player pairs apply `WithinPlayer` correlation
   overrides, same-node distinct players default to `0.20`, and opposite-sign legs negate pairwise correlation.
4. Cholesky factorization (`L * L^T`) with a unit-diagonal-preserving jitter fallback decomposes the submatrix, and
   `8,192` precomputed deterministic QMC (Sobol dims 1–32 + Halton primes) normal draws estimate
   `p_joint = P(forall i: (L*u)_i <= Phi^-1(p_i))` in sub-millisecond time.

### Extensible Context & Injury Overlays (`DefaultContextOverlays`)

`EvaluateOverlays` runs 11 ordered `ContextOverlay` checks on every leg without modifying or retraining `v2.json.gz`. Only `unpriced` findings cap the letter; `explains` findings contribute `0` score delta and populate **Why the line is here**:

| Overlay rule | Kind | Severity | Pillar delta | Heightened uncertainty | Trigger |
| ------------ | ---- | -------- | ------------ | ---------------------- | ------- |
| `player_injury_status` | `unpriced` | `Danger`/`Warn`/`Info` | `-20` to `0` (caps `72`/`84`) | Yes | Player listed `Out`/`IR` (`-20` Over, `-10` Under), `Doubtful` (`-15`/`-5`), or `Questionable` (`-6` Over, `0` Under) in `Game.Injuries`. |
| `teammate_out_bump` | `explains` | `Info` | `0` | Yes | Same-team, same-position (`WR`/`TE`/`RB`) teammate listed `Out` on a receiving/rushing Over or `ANYTIME_TD` `YES`. |
| `qb_drag` | `explains` | `Info` | `0` | No | Fresh nfelo QB adjustment `<= -30` Elo on favorite spread/ML or passing/receiving/team-total Over. |
| `wind` | `explains` | `Warn`/`Danger` | `0` | No | Outdoor wind `>= 15` mph / gusts `>= 25` mph or wind `>= 20` mph on passing/receiving/kicking/total Overs (`Against = true`). |
| `fake_weather` | `explains` | `Info` | `0` | No | Outdoor light rain (`0 < precip < 0.1` in/hr) and wind `< 10` mph on `TOTAL` `UNDER`. |
| `hook` | `explains` | `Warn` | `0` | No | Spread at `-3.5`, `+2.5`, `-7.5`, or `+6.5`. |
| `total_key_number` | `explains` | `Info` | `0` | No | Game `TOTAL` within `0.5` of `37`, `41`, `43`, `44`, `47`, or `51`. |
| `shrinking_role` | `explains` | `Warn` | `0` | Yes | Last-2-game `OffensePct` dropped `>= 15` pp or `TargetShare` dropped `>= 8` pp vs. season average (`Against = true` when not on the Under/No side). |
| `td_spike_risk` | `explains` | `Info` | `0` | No | `ANYTIME_TD` `YES` with `>= 3` L3 TDs on `< 15%` target share and `< 8` carries/g, or `PASS_TDS` Over with `>= 6` L3 TDs on `<= 0` avg `TotalEPA`. |
| `narrative_streak_trap` | `explains` | `Warn` | `0` | No | `OVER` cleared 5 straight games, yet fair probability `< 0.50` or line jumped materially above recent average/median with fair prob `< 0.55`. |
| `external_context_signals` | `unpriced` if `Unpriced`, else `explains` | Caller-defined | Caller-defined (`0` if `explains`) | Caller-defined | Structured `ContextSignal` items attached to `Game.ContextSignals` or `PlayerStats.ContextSignals`. |

## v1 Additive Rubric Reference (`EngineV1` / `RubricV1`)

`EngineV1` (`ScoreLegWithRubric` and `ScoreSlipWithRubric` using `RubricV1`) remains registered for side-by-side offline
and `/analyzer/results` comparison, and `GradeRubric()` continues to expose its baseline factor list on
`/analyzer/guide`.

### v1 Leg Scoring Factors

Every matched leg starts at a baseline of `75` (`B`). Adjustments are summed within three capped categories:

- **Form & Usage** (clamped to `-20` to `+15`)
- **Matchup & Environment** (clamped to `-20` to `+15`)
- **Line & Price** (clamped to `-20` to `+15`)

| Factor                 | Category              | Delta              | Trigger |
| ---------------------- | --------------------- | ------------------ | ------- |
| `hit_rate`             | Form & Usage          | `+10`              | Cleared the line in at least 4 of the last 5 games. |
| `rising_usage`         | Form & Usage          | `+5`               | Last-3-game snap share (`+8` pp) or target share (`+4` pp) trending above season average. |
| `median_trap`          | Form & Usage          | `-15` (`-5` w/ teammate Out) | Yardage `OVER` line sits above the player's last-5 game median; softened to `-5` when a same-team, same-position (`WR`/`TE`/`RB`) teammate is `Out`. |
| `teammate_out_bump`    | Form & Usage          | `+5`               | Same-team, same-position (`WR`/`TE`/`RB`) teammate is `Out` on a `REC_YDS`, `RECEPTIONS`, `RUSH_YDS`, `RUSH_REC_YDS`, or `RUSH_ATT` `OVER`, or `ANYTIME_TD` `YES` prop (ignores `Questionable`, `Doubtful`, `Injured Reserve`, and self-injuries). |
| `shrinking_role`       | Form & Usage          | `-15`              | Last-2-game snap share (`-15` pp) or target share (`-8` pp) dropped below season average. |
| `favorable_matchup`    | Matchup & Environment | `+10`              | Opposing defense ranks `#25`–`#32` in matching pass or rush EPA allowed. |
| `tough_matchup`        | Matchup & Environment | `-12`              | Opposing defense ranks `#1`–`#5` in matching pass or rush EPA allowed. |
| `wind`                 | Matchup & Environment | `-8` / `-18`       | `-8` for `Warn` wind/gusts; `-18` for `Danger` wind (`>= 20` mph) on passing/receiving/kicking/total `OVER`s. |
| `qb_drag`              | Matchup & Environment | `-8`               | nfelo marks down the team's QB by `<= -30` Elo on a favorite or passing/receiving/team-total `OVER`. |
| `fake_weather`         | Matchup & Environment | `-3`               | Light rain without wind gives a game total `UNDER` no real scoring brake. |
| `nfelo_cushion`        | Line & Price          | `+8`               | nfelo projects at least 2 points of cushion on a spread leg. |
| `hook`                 | Line & Price          | `-10` (`-4` w/ cushion) | Spread sits on `-3.5`, `+2.5`, `-7.5`, or `+6.5`; softened to `-4` with `>= +2` nfelo cushion. |
| `total_key_number`     | Line & Price          | `-5`               | Game total sits within `0.5` points of `37`, `41`, `43`, `44`, `47`, or `51`. |
| `chalk`                | Line & Price          | `-10` to `-18`     | Odds `<= -230` scale linearly from `-10` at `-230` down to `-18` at `-500` or worse. |
| `sharp_line_edge`      | Line & Price          | `+8` (`+5` consensus) | Line beats sharp bookmakers by at least `0.5` points (or `2.0` yards/attempts on `PASS_YDS`, `RUSH_YDS`, `RUSH_REC_YDS`, `REC_YDS`, `RUSH_ATT`). |
| `sharp_line_fade`      | Line & Price          | `-8` (`-5` consensus) | Line trails sharp bookmakers by at least `0.5` points (or `2.0` yards/attempts on `PASS_YDS`, `RUSH_YDS`, `RUSH_REC_YDS`, `REC_YDS`, `RUSH_ATT`). |
| `sharp_price_edge`     | Line & Price          | `+6` (`+4` consensus) | Retail odds pay at least `2.5` percentage points better than sharp de-vigged fair probability on the same line (or `ML`). |
| `sharp_price_fade`     | Line & Price          | `-6` (`-4` consensus) | Retail odds carry at least `4.5` percentage points more juice than sharp de-vigged fair probability on the same line (or `ML`). |

#### Sharp-book comparison details and copy

When `Game.Sharp` has a benchmark for a leg, `scoreLineAndPrice` checks line differences first (when both the leg and benchmark have non-nil lines that differ) and falls back to price comparison when lines match within `1e-6` (or `ML` with a nil line):

- **Line edge (`sharp_line_edge`)**: `"Getting BUF -2.5 while LowVig sits at -3.5."`
- **Line fade (`sharp_line_fade`)**: `"LowVig sits at -2.5, so -3.5 gives up a full point."`
- **Price edge (`sharp_price_edge`)**: `"Strong price at +105 vs. LowVig fair price near -108."`
- **Price fade (`sharp_price_fade`)**: `"Steep price at -135 vs. LowVig fair price near -112."`

### v1 Slip Scoring Factors

`ScoreSlipWithRubric` starts from the rounded average of its graded legs' numeric scores (returning an empty grade if no legs are gradable), then applies slip-level correlation and drag factors:

| Factor                | Delta         | Trigger |
| --------------------- | ------------- | ------- |
| `stack_shootout`      | `+8`          | Pass `OVER` + same-team receiver `OVER` + game `TOTAL` `OVER` in the same game. |
| `stack_clock_drain`   | `+8`          | Favorite spread/ML + same-team rush `OVER` + opponent `TEAM_TOTAL` `UNDER`. |
| `blowout_passing`     | `-12`         | Big favorite spread (`<= -7.0`) paired with same-team passing/receiving `OVER`. |
| `trailing_rb`         | `-20`         | Underdog spread (`>= +4.5`) or ML paired with same-team rushing `OVER`. |
| `total_contradiction` | `-20`         | Game `TOTAL` `UNDER` paired with 2+ point-scoring `OVER`s or `ANYTIME_TD`s. |
| `parlay_drag`         | `-3` / leg    | Applied for every leg beyond 3 legs. |
| `chalk_drag`          | `-5` / leg    | Applied for every heavy favorite leg (`<= -230`) beyond the first. |
