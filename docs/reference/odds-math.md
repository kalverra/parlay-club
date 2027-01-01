---
id: odds-math
title: Odds math
type: reference
summary: Formulas in internal/parlay for odds, implied probability, de-vigging, payouts, units, and protection, internal/progress for live progress and hit chance, and internal/bankroll for balance, sizing, and limits.
tags: [odds, parlay, math, payout, units, injury-protection, reference-price, implied-probability, devig, power-devig, live-progress, hit-probability, bankroll, kelly, horizon-pacing, soft-limits]
budget:
  max_lines: 700
  reason: Single reference covering odds, implied probability, de-vigging, protection, live progress, and bankroll reconciliation, sizing, and soft limits in one place.
---

# Odds math

## Summary

`internal/parlay` holds the pure odds math behind a slip. It converts between American and decimal odds, multiplies legs
into combined odds, picks a reference price, and turns odds into a payout or a unit result. `internal/progress` builds
on those pre-game implied probabilities to compute deterministic live leg and parlay progress and hit probabilities from
the game clock, score, and ESPN box score. Both packages read no database and take every input as an argument. The app
works in decimal odds and shows American odds. `internal/bankroll` holds the balance, sizing, and soft-limit math, with
a thin `Service` that reads the database for one signed-in player.

## Conversions

### American to decimal

| Price             | Decimal         |
| ----------------- | --------------- |
| `a > 0`           | `1 + a/100`     |
| `a < 0`           | `1 + 100/\|a\|` |
| `0` (not a price) | `0`             |

| American | Decimal  |
| -------- | -------- |
| `-110`   | `1.909…` |
| `+150`   | `2.5`    |
| `-200`   | `1.5`    |
| `+100`   | `2`      |
| `-100`   | `2`      |

### Decimal to American

The result is rounded to the nearest whole price.

| Decimal               | American                |
| --------------------- | ----------------------- |
| `d ≥ 2`               | `round((d − 1) × 100)`  |
| `d < 2`               | `round(−100 / (d − 1))` |
| `d ≤ 1` (not a price) | `0`                     |

| Decimal  | American |
| -------- | -------- |
| `1.909…` | `-110`   |
| `2.5`    | `+150`   |
| `1.5`    | `-200`   |
| `2`      | `+100`   |
| `1.25`   | `-400`   |

The conversions round-trip for most prices, so `DecimalToAmerican(AmericanToDecimal(-110)) == -110`. The exception is
`-100`, which maps to decimal `2` and comes back as `+100`.

## Combined odds

`CombinedOdds` multiplies the decimal odds of the legs that count. A leg counts unless its result is `PUSH` or `VOID`;
`PENDING`, `NEEDS_GRADING`, `WON`, and `LOST` all count. Pushed and voided legs drop out, so they neither shorten nor
extend the slip. With no counting legs the product is `1`, even money.

## Reference price

`ReferencePrice` takes the candidate decimal prices and the leg's own price. It returns the median of the candidates. An
odd count returns the middle price; an even count returns the mean of the middle two. With no candidates it returns the
leg's own price. It does not modify or reorder the input slice.

The candidates come from the `odds` rows with the same game, market, player, side, and exact line, from the home books
of the slip's members, counting each book once. Because the caller supplies the prices, the package stays pure.

The slip's **reference odds** are the product of the reference decimals of every leg not `PUSH` or `VOID`.

## Payout

`Payout` returns the total return, stake included, for a stake at decimal odds and a profit boost:

```text
stake + stake × (D − 1) × (1 + boost/100)
```

`boostPct` is a percentage, so `25` means a 25% profit boost. A boost of `0` leaves the payout at `stake × D`.

### Payout preview

`DefaultPreviewStake` (`10.0`) is the fallback reference stake for payout previews when no prior wager stake is on file.

`PayoutPreview(stake, decimal)` calls `Payout(stake, decimal, 0)` and returns `(profit, totalReturn, ok)` where
`profit = totalReturn - stake`. It returns `ok = false` (and `0, 0`) when `stake ≤ 0`, `decimal ≤ 1`, or either input is
non-finite.

`FormatDollars(amount)` rounds a non-negative amount to cents (`round(amount × 100)`) and drops `.00` for whole dollars
(`"$10"`, `"$26"`, `"$26.40"`). Negative or non-finite inputs return `""`.

`FormatProfitPreview(stake, decimal)` formats a concise preview such as `"$10 profits $26.40"`, returning `""` when
`PayoutPreview` reports invalid input.

## Units

`Units` gives a graded slip's profit in units:

| Result                     | Units   |
| -------------------------- | ------- |
| `WON`                      | `D − 1` |
| `LOST`                     | `−1`    |
| `PUSH`, `VOID`             | `0`     |
| `PENDING`, `NEEDS_GRADING` | `0`     |

## Injury protection

Sportsbook injury protection adds a non-refundable surcharge (`DefaultProtectionFeePct = 3.0`, i.e. 3%) on top of the
base stake. Gross `Payout` stays anchored to the base stake because books do not pay out on the surcharge.

### Protection fee, outlay, net profit, and effective odds

```text
fee            = stake × feePct / 100              (0 when stake ≤ 0, feePct ≤ 0, or non-finite)
totalOutlay    = stake + fee
netProfit      = Payout(stake, D, boost) - totalOutlay
effectiveOdds  = Payout(1, D, boost) / TotalOutlay(1, feePct)   (0 when D ≤ 1 or non-finite)
```

For example, a `$10` bet at `+400` (`5.00x`) with a `3%` fee has a `$0.30` fee, `$10.30` total outlay, `$50.00` gross
return, `$39.70` net profit, and `4.85x` (`+385`) effective odds.

### Wager P/L (`WagerPL`)

`WagerPL(result, stake, decimal, boostPct, feePct)` computes settled dollar P/L for a personal wager:

| Result                     | Dollar P/L                                                                     |
| -------------------------- | ------------------------------------------------------------------------------ |
| `WON`                      | `NetProfit(stake, decimal, boostPct, feePct)`, or `0` when `decimal <= 1`/NaN  |
| `LOST`                     | `−TotalOutlay(stake, feePct)`                                                  |
| `PUSH`, `VOID`             | `−ProtectionFee(stake, feePct)`                                                |
| `PENDING`, `NEEDS_GRADING` | `0`                                                                            |

On `WON` with an unknown price (`odds = 0`, so `decimal = 0`), `WagerPL` returns `0` so an unpriced win never scores as
a full loss or invents profit; losses still subtract the full outlay. On `PUSH` or `VOID`, the base stake returns while
the non-refundable protection fee remains spent.

### Protection advice (`EvaluateProtection`)

`EvaluateProtection(legs, feePct)` estimates whether paying a flat protection surcharge is worthwhile for the counting
legs (`Result.Counts() == true`, excluding `PUSH` and `VOID`). Negative or non-finite `feePct` is treated as `0`.

Each eligible counting leg (`ProtectionLeg.Eligible == true`) contributes an uncashed paid-window exit probability `q_i`
by `Position` (case-insensitive, trimmed):

| Position | `q_i`   |
| -------- | ------- |
| `RB`     | `0.018` |
| `TE`     | `0.016` |
| `WR`     | `0.015` |
| `QB`     | `0.008` |
| `K`      | `0.004` |
| Other / empty | `0.014` |

With `N = TotalCount` counting legs and `vigPerLeg = 0.95`:

```text
E_0        = clamp(0.95^N, 0.40, 0.98)
EstGainPct = 100 × E_0 × Σ(q_i / 0.95)   (summed over eligible counting legs)
```

Verdict thresholds against `feePct`:

| Condition                     | `Verdict`              | Meaning                                     |
| ----------------------------- | ---------------------- | ------------------------------------------- |
| `EligibleCount == 0`          | `ProtectionNone` (`"none"`) | No eligible props; callout omitted.    |
| `EstGainPct >= feePct + 0.5`  | `ProtectionTake` (`"take"`) | `"Consider {fee}% protection"`.        |
| `EstGainPct >= feePct - 0.5`  | `ProtectionBorderline` (`"borderline"`) | `"Close call on {fee}% protection"`. |
| Otherwise                     | `ProtectionSkip` (`"skip"`) | `"Skip {fee}% protection"`.            |

## SGP haircut

`EvaluateSGPHaircut(enteredDec, straightDec, boostPct)` measures how much a sportsbook trimmed a same-game parlay
relative to the straight combined decimal odds of its counting legs. Inputs must be finite with `enteredDec > 1`,
`straightDec > 1`, and `enteredDec < straightDec`.

```text
cutPct     = (1 - enteredDec / straightDec) × 100
show       = cutPct >= 2.0
boostedDec = 1 + (enteredDec - 1) × (1 + boostPct / 100)   (when boostPct > 0)
covered    = boostedDec >= straightDec
```

Cuts smaller than `2.0%` return `Show = false` so minor rounding differences between books do not trigger a receipt.
When `boostPct > 0`, `BoostedAmerican` converts `boostedDec` via `DecimalToAmerican` and `BoostCovered` reports whether
the boost brings the effective return back to or above straight math.

In **My wager** (`slip-wager`), the receipt appears only when `price_source = 'book'`, a frozen `straight_decimal`
baseline was captured at save time, the stored `straight_key` matches the current ticket key (normalized book plus
each leg's ID and line in ID order, including voided legs), and the slip still has at least 2 counting legs in the same
game. `straightTicket` captures the baseline only when the wager's book quotes every counting leg at that leg's exact
line (`db.SameLine`); saving again with the same key preserves the original baseline even after quotes move or are
pruned. Legacy and unknown-price wagers make no haircut claim.

## Implied probability and de-vigging

### Implied probability

`DecimalImpliedProb(decimal float64)` returns the raw implied probability (`1 / decimal`) for decimal odds greater than
`1`, or `0` for non-betting values (`decimal <= 1`, `NaN`, or `Inf`). `ImpliedProb(american int)` delegates to
`DecimalImpliedProb(AmericanToDecimal(american))`, returning `0` for an invalid price of `0`.

| American | Implied probability |
| -------- | ------------------- |
| `-110`   | `0.5238…` (`110/210`) |
| `+100`   | `0.5000`            |
| `+150`   | `0.4000`            |
| `-200`   | `0.6667…` (`2/3`)   |

For parlays, `DecimalImpliedProb(CombinedOdds(legs))` yields `1 / combined` (the product of counting legs' raw implied
probabilities) and returns `0` when no legs count (`CombinedOdds` returns `1`).

### Implied chance display

A visible price shows its chance through the shared `price-chance` partial, which prints the analyzer's `HitChance`
first and labels it `implied` only when that chance fell back to the raw price. Prose copy (drift notes, wager labels,
SGP haircut copy, and lint messages) adds the same labeled percentage beside the price through
`analyzer.FormatOddsWithImplied`, such as `+145 (41% implied)`; export copy text and boost rule thresholds intentionally
print bare odds. A single book's break-even chance comes from `analyzer.HitChanceFromPrice`. `parlay.FormatChance` stays
for compact percentages in live progress, the chance breakdown, and de-vig copy:

| Condition (`pct = prob × 100`)     | Output    | Examples                          |
| ---------------------------------- | --------- | --------------------------------- |
| `prob <= 0`, `>= 1`, `NaN`, `Inf`  | `""`      | Empty or all-voided slip (omitted) |
| `pct < 0.1`                        | `"<0.1%"` | `+200000` long-shot parlay        |
| `round(pct × 10) < 100`            | `"%.1f%"` | `+1200` → `"7.7%"` (`9.96%` → `"10%"`) |
| `round(pct) >= 100`                | `">99%"`  | `-50000` extreme heavy favorite   |
| Otherwise (`10` to `99`)           | `"%.0f%"` | `-110` → `"52%"`, `+150` → `"40%"` |

### Two-way de-vigging

All two-way de-vigging helpers share the same input guardrails:

```text
pA = ImpliedProb(priceA)
pB = ImpliedProb(priceB)
overround = pA + pB
```

If either price is invalid (`0`) or `overround` falls outside `[0.95, 1.25]`, every two-way helper returns `ok = false`
(and `0` for all numeric outputs) to guard against corrupt or mispaired quotes.

`VigPct(priceA, priceB)` returns the overround vig as a decimal fraction:

```text
vig = overround - 1
```

#### Multiplicative (`DevigTwoWay`)

`DevigTwoWay(priceA, priceB)` normalizes both raw implied probabilities proportionally so they sum to `1`:

```text
probA = pA / overround
probB = pB / overround
```

#### Power (`DevigTwoWayPower`)

Multiplicative normalization under-corrects favorite-longshot bias in retail prop and touchdown markets.
`DevigTwoWayPower(priceA, priceB)` solves for the exponent `k > 0` such that the powered implied probabilities sum to
`1`:

```text
pA^k + pB^k = 1
probA = pA^k
probB = pB^k
vig   = overround - 1
```

When `|vig| ≤ 1e-13`, it returns `(pA, pB, 0, true)` directly. Otherwise it finds `k` via 80-step bisection starting on
`[0.05, 20]` (doubling the upper bound up to `1e6` if needed) until `|pA^k + pB^k − 1| ≤ 1e-13`. For positive vig
(`k > 1`), raising probabilities to `k` shrinks the smaller probability faster in relative terms, allocating more vig to
the longshot than multiplicative normalization.

In `internal/analyzer/sharp.go`, `BuildSharpLineBenchmarks` keys candidates by `SharpLineKey` (selection + exact line)
and uses `DevigTwoWayPower` across four tiers: Tier 1/2 sharp books, Tier 3 multi-book consensus (`>= 3` traditional
books at the exact line), and **Tier 4 same-book two-way de-vigging** (`two_way`) when fewer than 3 traditional books
quote that exact line. Each book posting both sides at the leg's exact line is Power-devigged independently and combined
by median across books, never mixing sides from different books. `BuildMarketQuotes` reads the same grouped rows and
keeps the median implied price and the median two-way hold instead of the fair probability.

Only `internal/analyzer` turns a price into a chance; [Analyzer rules](analyzer-rules.md) holds the fair-reference tiers
and fallback, and [Analyzer](../concepts/analyzer.md) covers how each surface shows a chance. `CombineHitChances`
multiplies leg chances with `NoVig` true only when every leg is no-vig. A guard test fails when another package calls
the raw implied-probability or de-vig helpers outside its reasoned allowlist.

## Live progress and hit probability

`internal/progress` evaluates live leg and parlay progress deterministically without network calls or live odds feeds.
Every live market anchors to the leg's pre-game probability `preProb`—either `EvalOptions.FairProb` when strictly in
`(0, 1)` (passed via `EvaluateLegWithOptions` from the analyzer's de-vigged fair reference) or
`parlay.ImpliedProb(leg.Odds)` as a fallback—clamped to `p0 ∈ [0.02, 0.98]` (defaulting to `0.50` when odds are missing
or invalid). As remaining game time approaches `0`, live probability converges toward `0` or `1`, clamped to
`[0.01, 0.99]` while a leg is still `LIVE`.

### Time remaining

Regulation is `3600` seconds (four `900`-second quarters). `RemainingFraction(status, period, clock)` returns `remFrac`
in `[0, 1]`:

| Game state | `remFrac` |
| ---------- | --------- |
| `SCHEDULED` (or unknown status) | `1.0` |
| `FINAL` | `0.0` |
| `LIVE` — `"Halftime"` or `"Half"` | `0.50` |
| `LIVE` — `"End of ..."` (`period` `1..4`) | `clamp((4 - period) × 900 / 3600, 0.005, 1.0)` (or `0.75`/`0.50`/`0.25`/`0.005` by label) |
| `LIVE` — regulation `MM:SS` (`period` `1..4`) | `clamp(((4 - period) × 900 + min(clockSec, 900)) / 3600, 0.005, 1.0)` |
| `LIVE` — overtime (`period ≥ 5`) | `clamp(clockSec / 3600, 0.005, 0.167)` |
| `LIVE` — missing or unparseable clock/period | `0.50` |

`ClockLabel` formats `"Final"`, `""` (scheduled), `"Halftime"`, `"End of ..."`, `"Q1 8:42"`, `"OT 4:15"`, `"2OT 4:15"`,
or `"Live"` when both period and clock are absent.

### Leg states and fallbacks

- **Settled results** (`leg.Result != PENDING`) take precedence over game status: `WON` → `CASHED` (`LiveProb = 1.0`,
  `ProgressPct = 100`), `LOST` → `BUSTED` (`0.0`, `0`), `PUSH` → `PUSH` (`Counts = false`), `VOID` → `VOID`
  (`Counts = false`).
- **Scheduled or unlinked games** (`game == nil` or `SCHEDULED`) return `SCHEDULED` with `LiveProb = preProb`,
  `HasLive = false`, and `Counts = true`.
- **Unsupported or incomplete inputs** (`OTHER`, unknown market/side/team, missing line, or missing player ID and name)
  return `UNAVAILABLE` with `LiveProb = preProb`, `HasLive = false`, and `Counts = true`.
- **Pending live box scores** (`box == nil || !box.HasStats`) return `LIVE` with `StatLabel = "Live · stats pending"`,
  `ProgressPct = 0`, `Tone = "neutral"`, and `LiveProb = preProb`.
- **Absent players in a populated live box score** (`box.HasStats == true`) evaluate with `0` stats rather than voiding
  before the game is `FINAL`.
- **Game progress and probability delta:** Every returned `LegProgress` sets
  `GameProgressPct = clamp((1 - remFrac) × 100, 0, 100)` (`0` when `game == nil` or `SCHEDULED`, `100` when `FINAL`),
  `ProbDelta = LiveProb - PreGameProb` (`0` when `Counts == false`), and `ProbTrend` (`"up"` for `ProbDelta > 0.005`,
  `"down"` for `ProbDelta < -0.005`, `"flat"` within the `0.005` deadband and for `PUSH`/`VOID`).

### Normal-model markets

Let `Φ` be the standard normal CDF and `Φ⁻¹` its inverse (Acklam's rational approximation). With `rem_eff` from
`effectiveRemainingFraction` and `σ_rem = σ_full × √rem_eff`:

**`SPREAD` and `ML`** (`line = 0` for `ML`, `σ_full = 13.5` points):

```text
μ_full   = -line + σ_full × Φ⁻¹(p0)
μ_rem    = μ_full × rem_eff
cur      = (teamScore - oppScore) + line
liveProb = clamp(Φ((cur + μ_rem + ep_offset) / σ_rem), 0.01, 0.99)
pct      = liveProb × 100
```

**`TOTAL`, `TEAM_TOTAL`, and yardage/volume player props** use `σ_full`:

| Market | `σ_full` | Monotonic |
| ------ | -------- | --------- |
| `TOTAL` | `13.5` pts | Yes |
| `TEAM_TOTAL` | `9.5` pts | Yes |
| `PASS_YDS` | `0.30 × max(line, 1)` | No |
| `PASS_COMP` | `0.25 × max(line, 1)` | Yes |
| `PASS_ATT` | `0.22 × max(line, 1)` | Yes |
| `PASS_RUSH_YDS` | `0.28 × max(line, 1)` | No |
| `RUSH_YDS` | `0.45 × max(line, 1)` | No |
| `RUSH_REC_YDS` | `0.40 × max(line, 1)` | No |
| `REC_YDS` | `0.50 × max(line, 1)` | No |
| `RUSH_ATT` | `0.30 × max(line, 1)` | Yes |
| `LONGEST_RUSH` | `0.55 × max(line, 1)` | Yes |
| `RECEPTIONS` | `0.40 × max(line, 1)` | Yes |
| `TARGETS` | `0.35 × max(line, 1)` | Yes |
| `LONGEST_REC` | `0.50 × max(line, 1)` | Yes |
| `KICKER_PTS` | `0.45 × max(line, 1)` | Yes |
| `SACKS` | `0.70 × max(line, 1)` | Yes |
| `SOLO_TACKLES` | `0.40 × max(line, 1)` | Yes |
| `TACKLES_ASSISTS` | `0.35 × max(line, 1)` | Yes |

For monotonic markets, `cur > line` while `LIVE` settles early: `OVER` becomes `CASHED` (`1.0`, `100%`) and `UNDER`
becomes `BUSTED` (`0.0`, `0%`). Yardage markets can lose yards on negative plays, so they stay `LIVE` until `FINAL`;
once `cur > line`, `σ_rem` is capped at `5.0 × √remFrac` so the symmetric normal tail does not overstate the chance of
losing double-digit net yards over the rest of the game. Otherwise, with `elapsed = 1 - remFrac`, `script_mult = 1.0`
for game totals, and `μ_delta` from `ep_delta` (`TOTAL`/`TEAM_TOTAL`) or `scoringPropBoost` (`KICKER_PTS`),
`blendObservedPace` blends up to `20%` of the observed pace into `μ_full` after Q1 (`elapsed ≥ 0.25`, ramping linearly
to `20%` at `elapsed = 0.75`, with observed pace clamped to `[0.4 × μ_full, 1.8 × μ_full]`):

```text
pace(μ_full):
  if elapsed < 0.25 or μ_full ≤ 0: μ_eff = μ_full
  else:
    obs_full = clamp(cur / elapsed, 0.4 × μ_full, 1.8 × μ_full)
    w        = 0.20 × clamp((elapsed - 0.25) / 0.50, 0, 1)
    μ_eff    = (1 - w) × μ_full + w × obs_full

OVER:
  μ_full   = line + σ_full × Φ⁻¹(p0)
  μ_rem    = pace(μ_full) × rem_eff × script_mult + μ_delta
  liveProb = clamp(Φ((cur + μ_rem - line) / σ_rem), 0.01, 0.99)
  pct      = clamp(cur / line × 100, 0, 100)
UNDER:
  μ_full   = line - σ_full × Φ⁻¹(p0)
  μ_rem    = pace(μ_full) × rem_eff × script_mult + μ_delta
  liveProb = clamp(Φ((line - cur - μ_rem) / σ_rem), 0.01, 0.99)
  pct      = clamp((line - cur) / line × 100, 0, 100)
```

### Poisson touchdown and discrete count models

- **`ANYTIME_TD`** (`YES` or `NO`, defaulting to `YES` if side is empty) evaluates non-passing touchdowns (`curTDs`)
  against `target = db.TDTarget(leg.Line)` (`1` for `nil` or `< 1.5`, `2` for `1.5`, `3` for `2.5`):
  - If `curTDs ≥ target` while `LIVE`, `YES` becomes `CASHED` and `NO` becomes `BUSTED` (`target` filled segments).
  - For `target == 1` (`Anytime TD`) while `curTDs == 0`, with `p0_yes = p0` (or `1 - p0` for `NO`):
    `λ_full = -ln(1 - p0_yes)`, `λ_rem = λ_full × rem_eff × script_mult + rz_share × λ_full`, and
    `p_yes = 1 - exp(-λ_rem)`. `YES` gets `liveProb = clamp(p_yes, 0.01, 0.99)` and `0%` fill; `NO` gets
    `clamp(1 - p_yes, 0.01, 0.99)` and `100%` fill (`1` segment).
  - For `target ≥ 2` (`2+ TDs`, `3+ TDs`) while `curTDs < target`, `StatLabel` formats `"{curTDs} / {target} TD"` and
    `Segments` renders `target` unit segments. `solvePoissonLambda` solves `P(Poisson(λ_full) ≥ target) = p0_yes`, then
    evaluates `p_yes = P(Poisson(λ_rem) ≥ target - curTDs)` at
    `λ_rem = λ_full × rem_eff × script_mult + rz_share × λ_full` with
    `ProgressPct = clamp(curTDs / target × 100, 0, 100)` (`YES`).
- **Discrete count props** (`PASS_TDS`, `RUSH_TDS`, `REC_TDS`, `PASS_INT`, `FG_MADE`, `XP_MADE`; `OVER` or `UNDER`): if
  `cur > line` while `LIVE`, `OVER` becomes `CASHED` and `UNDER` becomes `BUSTED`. Otherwise `solvePoissonLambda` solves
  `P(Poisson(λ_full) ≥ k_full) = target` over `[0, 20]` via 20-step binary search (`k_full = max(floor(line) + 1, 1)`
  with `target = p0` for `OVER`; `k_full = max(ceil(line), 1)` with `target = 1 - p0` for `UNDER`), then evaluates the
  remaining Poisson tail at `λ_rem = λ_full × rem_eff × script_mult + rz_share × λ_full` for
  `needed = floor(line - cur) + 1` (`OVER`) or `1 - P(X_rem ≥ ceil(line - cur))` (`UNDER`). Only `PASS_TDS` receives a
  non-zero `rz_share` boost.

### Situational adjustments

`internal/progress/situation.go` layers live field-position, Q4 clock-bleed, and game-script adjustments onto the
baseline models above without changing `RemainingFraction` or `GameProgressPct` linearity. At kickoff (`period == 1`,
`remFrac ≥ 0.999`, `0–0`), all EP offsets, script multipliers, and scoring boosts are neutralized so `LiveProb` equals
`PreGameProb` (clamped to `[0.02, 0.98]`).

- **Situation parsing:** `parseSituation` parses `games.situation` (`"<TEAM> · <down> & <dist> at <SIDE> <YARD>"`,
  midfield `"50"`, `"& Goal"`, `"& Inches"`, or spot-only `"<TEAM> at <SIDE> <YARD>"`), normalizing ESPN team aliases
  (`HST`→`HOU`, `WSH`→`WAS`, `LAR`→`LA`, `JAC`→`JAX`, `BLT`→`BAL`, `CLV`→`CLE`, `ARZ`→`ARI`). Missing, empty, or
  unrecognized strings fail closed and fall back to the baseline model.
- **Expected points (`expectedPoints`):** Piecewise linear 1st-down EP by `yardsToGoal` (`-1.2` at `99` up to `+6.2` at
  `1`), penalized on 2nd and 3rd down by distance, floored at expected FG value (`~1.8` to `+2.8`) on 4th down inside
  `yardsToGoal ≤ 35`, and clamped to `[-2.5, +6.5]`.
  - `SPREAD` and `ML`: zero-sum `ep_offset` (`+ep` when the leg's team has possession, `-ep` otherwise).
  - `TOTAL`: zero-centered `ep_delta = clamp(ep - 1.0, -2.0, +4.5)` applied equally to `OVER` and `UNDER`.
  - `TEAM_TOTAL`: `ep_delta = clamp(ep - 1.0, -1.5, +4.5)` when the leg's team has possession, `0` otherwise.
- **Q4 clock bleed (`effectiveRemainingFraction`):** Active only in regulation Q4 with `clockSec ≤ 180` and a non-zero
  score margin (disabled in Q1–Q3 and OT). Multi-score leads (`|margin| ≥ 9`) ramp `bleedFactor` from `1.0` at `180s`
  down to `0.35` at `≤ 90s` (`0.25` with leader possession); one-score leads (`1..8`) with leader possession ramp down
  to `0.30` using the trailing defense's remaining timeouts (`120s → 95s` with `0` timeouts, `95s → 65s` with `1`, or
  `75s → 40s` with `2+` or unknown). `rem_eff = clamp(remFrac × bleedFactor, 0.005, 1.0)`.
- **Player-prop game script (`scriptMultiplier`):** Resolves the player's team from `leg.Team`, `player.TeamAbbrev`, or
  `db.StripPlayerTag(leg.PlayerName)` (neutral `1.0` if unresolved or in OT). Scales remaining rates within
  `[0.75, 1.25]` using `m = clamp(teamMargin / 14, -1, 1)` and regulation stage weights (`0` in Q1, `0.35` in Q2, `0.75`
  in Q3, `1.0` in Q4), then applies `blowoutDampener` in Q4 when `|teamMargin| ≥ 21`:
  - `PASS_YDS`, `PASS_TDS`, `PASS_COMP`, `PASS_ATT`, `PASS_INT`, `REC_YDS`, `RECEPTIONS`, `TARGETS`, `LONGEST_REC`:
    `1.0 - 0.22 × stageWeight × m` (up when trailing, down when leading).
  - `RUSH_YDS`, `RUSH_ATT`, `LONGEST_RUSH`: `1.0 + 0.22 × stageWeight × m` (up when leading, down when trailing).
  - `RUSH_REC_YDS`, `PASS_RUSH_YDS`, `SACKS`, `SOLO_TACKLES`, `TACKLES_ASSISTS`: `1.0` (neutral base script).
  - `ANYTIME_TD`, `RUSH_TDS`, `REC_TDS`: `0.85` when leading by `≥ 14` in Q4; `KICKER_PTS`, `FG_MADE`, `XP_MADE`: `0.75`
    when trailing by `≥ 10` in Q4 and `1.10` when leading `1..13` in Q4.
  - **Q4 blowout starter-pull dampener (`blowoutDampener`):** In regulation Q4, leads of `21..27` multiply by `0.40` and
    leads of `28+` multiply by `0.25` for passing, receiving, kicking, and scoring props (`PASS_YDS`, `PASS_TDS`,
    `PASS_COMP`, `PASS_ATT`, `PASS_INT`, `REC_YDS`, `RECEPTIONS`, `TARGETS`, `LONGEST_REC`, `ANYTIME_TD`, `RUSH_TDS`,
    `REC_TDS`, `KICKER_PTS`, `FG_MADE`, `XP_MADE`); leads of `21+` multiply by `0.60` for rushing/combined props
    (`RUSH_YDS`, `RUSH_ATT`, `RUSH_REC_YDS`, `PASS_RUSH_YDS`, `LONGEST_RUSH`); defensive props stay `1.0` when leading;
    deficits of `24+` multiply all markets by `0.65`. Q1–Q3 and OT stay `1.0`.
- **Red-zone and FG-range boosts (`scoringPropBoost`):** Active only when the player's team has possession outside
  kickoff:
  - `ANYTIME_TD`: inside opponent 20 on downs 1–3 (or 4th & `≤ 2`), adds proportional `rz_share ∈ [0.08, 0.24]` (halved
    on 3rd down).
  - `PASS_TDS`: inside opponent 20 on downs 1–3 (or 4th & `≤ 3`), adds proportional `rz_share ∈ [0.06, 0.18]` (halved on
    3rd down).
  - `KICKER_PTS`: inside opponent 35, adds `1.8..2.5` pts on 4th down (`dist ≥ 2` or `yardsToGoal > 5`) and `0.6..1.3`
    pts on downs 1–3.

### Combined parlay aggregation

`EvaluateSlip(legs)` aggregates counting legs (`Counts == true`, excluding `PUSH` and `VOID`):

- `PreGameProb` multiplies `leg.PreGameProb` across counting legs; `LiveProb` multiplies `leg.LiveProb` (`0` if any
  counting leg is `BUSTED`, `1.0` if all counting legs are `CASHED`).
- `ProgressPct` averages counting leg progress (`CASHED = 100`, `LIVE = clamp(leg.ProgressPct, 0, 100)`, `BUSTED` /
  `SCHEDULED` / `UNAVAILABLE = 0`), or `100` when all counting legs are `CASHED`.
- `ScheduledCount` counts counting legs that are neither `CASHED`, `BUSTED`, nor `LIVE` (`SCHEDULED` or `UNAVAILABLE`).
  When `Show` is `true` and the slip is `LIVE`, `Summary` joins `"{HitCount}/{TotalCount} hit"` with
  `"{LiveCount} live"` (if `> 0`) and `"{ScheduledCount} upcoming"` (if `> 0`) using `" · "`.
- `Show` is `true` if any leg (including `PUSH`/`VOID`) has `HasLive == true`. If all legs are `PUSH`/`VOID` on a
  non-empty slip, `State` is `PUSH`.
- `ProbDelta` (`LiveProb - PreGameProb`) and `ProbTrend` (`"up"`, `"down"`, `"flat"` with the `0.005` deadband) are
  computed for the slip (`0` and `"flat"` when empty or all `PUSH`/`VOID`).
- `Tone` is `"lost"` if any leg busted, `"won"` if all counting legs cashed, `"on_track"` when `LiveProb ≥ PreGameProb`,
  and `"trailing"` otherwise.

### Hit-chance charts and sparklines

The live snapshot recorder in `internal/refresh` evaluates slips through `progress.Week`—the same evaluator used by the
slip page, group overview, and Live page—so recorded points match the displayed hit chance and pre-game fair reference.

`internal/progress/chart.go` computes pure SVG geometry (`BuildSlipChart` and `BuildLegSparkline`) from recorded
probability snapshots without touching the database:

- **Minimum threshold:** `BuildSlipChart` returns `Show = false` when the slip has fewer than 2 points;
  `BuildLegSparkline` returns `Show = false` when a leg has fewer than 2 points.
- **Compressed multi-window X-axis:** `BuildSlipChart` sorts the union of timestamps across the slip and all included
  counting legs (`State != PUSH, VOID` with `≥ 2` points) and normalizes X into `[8, 312]` inside
  `viewBox="0 0 320 112"`. Consecutive intervals `dt ≤ 20m` advance proportionally to `dt`; intervals `dt > 20m`
  compress to a fixed virtual span (`min(K × 0.06, 0.40) / K` of total span when active play exists, or equal spacing
  otherwise) and emit a `ChartBreak` at the gap midpoint with a compact `Label` (such as `1p→4p`).
- **Dual Y-scales (`[8, 104]`) and annotations:** Slip-only mode (`SlipPathAuto`, `SlipAreaAuto`) picks the smallest
  `AutoMaxPct` in `{25, 50, 75, 100}` that is `≥ max(maxSlipProb, preGameProb) × 100 × 1.15` (capping at `100`),
  emitting a midpoint gridline/label (`MidAutoY`, `MidAutoLabel`) and an inline `PreGameLabel` (`Pre XX%`) anchored to
  the pre-game baseline. Overlay mode (`SlipPathFull` and each `LegOverlay.PathFull`) uses a shared `0–100%` axis so
  slip and leg curves compare directly.
- **Clamped monotone cubic `<path>` curves:** `BuildSlipChart` and `BuildLegSparkline` compute Fritsch–Carlson monotone
  cubic Bézier `<path>` `d` strings for 3+ points (straight segments for 2 points) and clamp control points to
  `[minY, maxY]` so curves never overshoot local extrema or chart bounds.
- **Markers and scrub metadata:** `ChartMarker` emits all leg-settlement points (`Kind: "settled"`) and major swing
  points (`Kind: "swing"` when `|Δprob| ≥ 0.05` and `EventNote != ""`), throttled to `≥ 18px` horizontal spacing and
  capped at 6 markers. `ChartScrubPoint` (`ScrubPoints` on `SlipChart` and `LegOverlay`) provides `X`, `AutoY`, `FullY`,
  `ProbPct`, `DeltaPct`, `ClockLabel`, `TimeLabel`, and `EventNote` for pointer/touch scrubbing.
- **Per-leg sparklines (`BuildLegSparkline`):** Maps points linearly in time across `[2, 54]` and `0–100%` probability
  across `[2, 16]` inside `viewBox="0 0 56 18"` as a clamped monotone cubic `<path>` `d` string, with `BaseY` at
  `PreGameProb`.

## Bankroll math

`internal/bankroll` holds deterministic bankroll math and a thin `Service` that reads `db.Store` for one signed-in user;
`math.go` reconciles balances, `sizing.go` suggests stakes, and `limits.go` evaluates soft limits. Nothing blocks a pick
or wager. Defaults and bounds: `baseUnitPct` defaults to `5%` (range `1%`–`25%`), `betsPerWeek` to `2` (`1`–`20`).

### Balance reconciliation

Only wagers tracked since `bankroll_settings.tracked_since` affect the bankroll: a wager counts when its `created_at` is
non-empty and at or after `tracked_since`. Editing an old wager preserves its original `created_at`, so pre-tracking
history never slips into current balances or limit windows.

| Term             | Formula                                                                                                        |
| ---------------- | -------------------------------------------------------------------------------------------------------------- |
| `ManualTotal`    | `SUM(bankroll_entries.amount)` (`deposit > 0`, `withdrawal < 0`, `adjustment != 0`)                            |
| `SettledWagerPL` | `SUM(parlay.WagerPL(personalResult, stake, decimal, boostPct, feePct))` over tracked wagers on `GRADED` slips |
| `InPlay`         | `SUM(parlay.TotalOutlay(stake, feePct))` over tracked wagers on `OPEN` or `LOCKED` slips                       |
| `TotalBalance`   | `ManualTotal + SettledWagerPL`                                                                                 |
| `Available`      | `TotalBalance - InPlay`                                                                                        |

`personalResult` is `slips.result` on Co-Op slips. On Versus slips it comes from the user's own legs: any `LOST` leg
loses, all counting legs `WON` wins, all `PUSH`/`VOID` legs pushes, and zero legs or pending legs are ignored. A direct
balance edit inserts one `adjustment` entry for `round((targetAvailable - currentAvailable) × 100) / 100` when
`|delta| >= 0.005`, defaulting the note to `"Balance edit"`.

### Kelly-inspired variance scaling

`SuggestKelly` shrinks the player's base unit smoothly as the hit chance falls, without assuming mispricing or
suggesting `$0` on a normal vigged parlay. `baseUnitPct` defaults to `5%` and accepts `1%`–`25%`.

```text
baseUnit = available × baseUnitPct / 100
p        = fairProb when in (0, 1), else DecimalImpliedProb(decimalOdds)
qOverP   = (1 - p) / p
scale    = clamp(1 / sqrt(max(qOverP, 1)), 0.15, 1.0)
if boostPct > 0:
  scale  = min(scale × (1 + min(boostPct, 100) / 250), 1.25)
amount   = roundFriendly(min(baseUnit × scale, available))
units    = amount / baseUnit
```

`roundFriendly` rounds to `$0.50` below `$5`, `$1` from `$5` through `$50`, and `$5` above `$50`. With a positive
available balance it is at least `min($1, available)` and never exceeds `available`; a non-positive available balance
returns `0`.

On a `$200` balance at the default `5%` base unit (`$10`), fallback implied probability gives:

| Odds            | Hit chance | Stake   | Units   |
| --------------- | ---------- | ------- | ------- |
| `-110`          | `52.4%`    | `$10`   | `1.0u`  |
| `+264` (2 legs) | `27.5%`    | `$6`    | `0.6u`  |
| `+600` (3 legs) | `14.3%`    | `$4`    | `0.4u`  |
| `+1200` (4 legs) | `7.7%`    | `$3`    | `0.3u`  |
| `+4500` (6 legs) | `2.2%`    | `$1.50` | `0.15u` |
| `+264` + `50%` boost | `27.5%` | `$7`   | `0.7u`  |

### Pick conviction nudge

Counting legs with estimates owned by the player multiply each rated leg's `est_hit_pct / 100` by market chance for
unrated and teammates' legs into `playerCombinedProb`. `SuggestKelly` blends 75/25 toward market and clamps
`kellyScale(pBlended, boostPct) / marketScale` to `[0.75, 1.25]`, with
`pBlended = clamp(0.75 × pMarket + 0.25 × playerCombinedProb, 0.01, 0.99)`. Pure vibes uses
`max(marketScale × 0.75, 0.15)`; changed stakes name both amounts (`"$7 · market $6, nudged for your read"`), vibes adds
`"Vibes pick — kept light at $X (market-scaled $Y)."`, and `SuggestHorizon` never raises high-conviction stakes but
trims pure-vibes per-bet stakes to 0.75x. Unrated tickets keep the formulas above.

### Horizon pacing

`SuggestHorizon` spreads available bankroll over remaining weeks and bets. `betsPerWeek` defaults to `2` and accepts
`1`–`20`.

```text
weeksLeft:
  week   = 1
  month  = clamp(ceil(daysRemainingInETMonth / 7), 1, 5)
  season = regular:    max(18 - weekNum + 1, 1)
           postseason: max(4 - weekNum + 1, 1)
           empty or other season type: 18
remainingBets = max((weeksLeft - 1) × betsPerWeek + max(betsPerWeek - betsPlacedThisWeek, 1), 1)
weeklyBudget  = available / weeksLeft
amount        = roundFriendly(min(available / remainingBets, available), available)
```

The season horizon uses the latest known NFL week. Its headline reads like `"$10/bet · $20/wk to last 10 wks"`.

### Soft spend and loss limits

Limits are soft: `EvaluateLimit` returns `ok` below 80%, `near` from 80% through 100%, and `over` above 100%, plus
friendly heads-up copy. Callers never reject a save.

| Period   | Window in `America/New_York`                                                                                       |
| -------- | ----------------------------------------------------------------------------------------------------------------- |
| `week`   | NFL game week: Tuesday 00:00 ET through the next Tuesday 00:00 ET                                                 |
| `month`  | ET calendar month                                                                                                 |
| `season` | March 1 ET of the latest known `weeks.season` through March 1 ET of the next year; ET calendar year when no weeks |

Usage comes from tracked wagers created inside the window, optionally excluding one slip when previewing an edit:

```text
spend     = SUM(TotalOutlay(stake, feePct))
loss      = max(0, -SUM(settled WagerPL) + SUM(in-play TotalOutlay))
projected = usage + candidateOutlay
```

### `internal/bankroll` API

| Function / method                                                                    | Returns                                                                      |
| ------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------- |
| `ComputeBalance(wagers, entries, trackedSince) Balance`                              | `ManualTotal`, `SettledWagerPL`, `InPlay`, `TotalBalance`, and `Available`.  |
| `PersonalResult(wager) (parlay.Result, bool)`                                        | Co-Op slip result or Versus result from the user's own legs; ignored when false. |
| `IsTracked(wager, trackedSince) bool`                                                | True when `CreatedAt` is non-zero and at or after `trackedSince`.            |
| `RoundFriendly(amount, available) float64`                                           | Friendly stake increment floored at `min($1, available)` and capped at `available`. |
| `FormatDollars(amount) string`                                                       | Signed compact dollar string (`"$10"`, `"-$12"`, `"$26.40"`), or `""`.       |
| `SuggestKelly(KellyInput) Suggestion`                                                | Scaled stake, units, scale, and display label.                               |
| `SuggestHorizon(HorizonInput) Suggestion`                                            | Paced per-bet stake, weekly budget, weeks left, remaining bets, and label.   |
| `PlacedThisWeek(wagers, trackedSince, now) int`                                      | Tracked wagers created in the NFL game week containing now.                  |
| `HorizonWeeksLeft(period, now, weeks) int`                                           | Weeks in the current week, ET month, or latest NFL season.                   |
| `EvaluateLimit(settings, usage, candidateOutlay) LimitState`                         | `ok`/`near`/`over` status, projection, remaining headroom, and friendly copy. |
| `ComputeLimitUsage(wagers, kind, start, end, trackedSince, excludeSlipID) float64`   | Spend or floored loss usage in a window.                                     |
| `LimitWindow(period, now, weeks) (time.Time, time.Time)`                             | Half-open ET window; `WeekWindow`, `MonthWindow`, and `SeasonWindow` expose the pieces. |
| `(*Service).Summary(ctx, userID, now) (Summary, error)`                              | Loaded settings, entries, wagers, and reconciled balance.                    |
| `(*Service).SetBalance(ctx, userID, target, note, now) (db.BankrollEntry, bool, error)` | Adjustment entry for the signed delta, and whether one was needed.        |
| `(*Service).Suggest(summary, decimalOdds, fairProb, boostPct, conviction) Suggestion` | Suggestion from the saved sizing mode, available balance, and conviction.  |
| `(*Service).LimitState(summary, candidateOutlay, excludeSlipID) LimitState`          | Soft limit evaluation using current window usage.                            |

## Where it shows up

The Slip tab displays combined odds through the shared `price-chance` pair (the analyzer's combined Hit chance, labeled
`implied` only on fallback) in the slip header or locked summary strip, and shows each leg's Hit chance beside its price
on leg rows, pick options, highlights, research cards, the dock, and the tray. `parlay.FormatChance` powers compact
percentages in live progress and the chance breakdown. `PayoutPreview`, `FormatDollars`, and `FormatProfitPreview` power
the live dollar profit previews in the pick dock, pick tray (with instant `$5`/`$10`/`$25`/`$50` stake chips), open and
pre-kickoff locked slip headers (including open Versus ticket headers, using the viewer's most recent positive wager
stake or `$10`), public share pages (fixed to `$10`), and combo highlight cards (fixed to `$10`); settled and live slip
headers omit the dollar preview so actual wagers and live hit chance stay in focus. `Payout` is used by the **My wager**
modal (`slip-wager`). Quick-add pills prefill the user's home-book price, or the median across all books when the user
has no home book or no price there. The record book uses the same profit term, `stake × (D − 1) × (1 + boost/100)`, for
dollar P/L on slips where a person logged a wager.

## API

### `internal/parlay`

| Function                                                    | Returns                                                         |
| ----------------------------------------------------------- | --------------------------------------------------------------- |
| `AmericanToDecimal(american int) float64`                   | Decimal price, or `0` for an invalid price.                     |
| `DecimalToAmerican(decimal float64) int`                    | Rounded American price, or `0` for `d ≤ 1`.                     |
| `DecimalImpliedProb(decimal float64) float64`               | Raw implied probability in `(0, 1)`, or `0` for `d ≤ 1`, `NaN`, or `Inf`. |
| `ImpliedProb(american int) float64`                         | Raw implied probability in `(0, 1)`, or `0` for `0`.            |
| `FormatChance(prob float64) string`                         | Compact percentage (`"52%"`, `"7.7%"`, `"<0.1%"`, `">99%"`), or `""`. |
| `DevigTwoWay(priceA, priceB int) (float64, float64, bool)` | Multiplicative fair probabilities `(probA, probB)` and `ok`. |
| `DevigTwoWayPower(priceA, priceB int) (float64, float64, float64, bool)` | Power-method fair probabilities `(probA, probB, vig, ok)`. |
| `VigPct(priceA, priceB int) (float64, bool)` | Two-way overround vig (`overround - 1`) and `ok`. |
| `CombinedOdds(legs []Leg) float64`                          | Product of counting leg decimals, or `1`.               |
| `ReferencePrice(candidates []float64, own float64) float64` | Candidate median, or `own` when empty.                  |
| `Payout(stake, decimal, boostPct float64) float64`          | Total return including the stake.                       |
| `PayoutPreview(stake, decimal float64) (float64, float64, bool)` | Net profit, total return, and `ok` at straight decimal odds (`DefaultPreviewStake = 10.0`). |
| `FormatDollars(amount float64) string`                      | Compact dollar string (`"$10"`, `"$26.40"`), or `""` for negative or non-finite values. |
| `FormatProfitPreview(stake, decimal float64) string`        | Concise preview (`"$10 profits $26.40"`), or `""` when invalid. |
| `ProtectionFee(stake, feePct float64) float64`              | Non-refundable protection surcharge, or `0` for invalid inputs. |
| `TotalOutlay(stake, feePct float64) float64`                | Base stake plus `ProtectionFee`.                        |
| `NetProfit(stake, decimal, boostPct, feePct float64) float64` | Net winning profit (`Payout - TotalOutlay`).          |
| `EffectiveOdds(decimal, boostPct, feePct float64) float64`  | True return multiple per dollar risked, or `0` for `d ≤ 1`. |
| `WagerPL(result Result, stake, decimal, boostPct, feePct float64) float64` | Settled personal wager dollar P/L after protection fee. |
| `EvaluateProtection(legs []ProtectionLeg, feePct float64) ProtectionAdvice` | Deterministic protection recommendation (`take`, `borderline`, `skip`, or `none`). |
| `EvaluateSGPHaircut(enteredDec, straightDec, boostPct float64) SGPHaircut` | SGP payout cut percentage vs. straight math and profit-boost coverage receipt. |
| `Units(result Result, decimal float64) float64`             | Profit in units for a graded slip.                      |
| `Result.Counts() bool`                                      | False for `PUSH` and `VOID`.                            |

### `internal/progress`

| Function                                                                  | Returns                                                                 |
| ------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `NewWeek(games []db.Game, odds []db.Odds) *Week`                          | One-pass evaluator indexing a week's games, decoded box scores, and lazy per-game fair references (`nil` odds fall back to implied chance). |
| `(*Week).Evaluate(legs []db.Leg) SlipEvaluation`                          | Per-leg `LegProgress` map, combined `SlipProgress`, and `EarliestLiveKickoff`. |
| `(*Week).Game(gameID string) (*db.Game, *espn.BoxScore)`                  | Indexed game and decoded box score for `gameID`, if present.            |
| `RemainingFraction(status db.GameStatus, period *int, clock *string) float64` | Fraction of regulation remaining in `[0, 1]` (up to `0.167` in OT). |
| `ClockLabel(status db.GameStatus, period *int, clock *string) string`     | Compact clock display (`"Q3 8:42"`, `"Halftime"`, `"Final"`, etc.).     |
| `EvaluateLeg(leg db.Leg, game *db.Game, box *espn.BoxScore) LegProgress`  | Live or settled progress, `GameProgressPct`, tone, stat/clock labels, hit probability, and `ProbDelta`/`ProbTrend`. |
| `EvaluateLegWithOptions(leg db.Leg, game *db.Game, box *espn.BoxScore, opts EvalOptions) LegProgress` | Same as `EvaluateLeg`, with `EvalOptions.FairProb` override for pre-game anchor. |
| `EvaluateSlip(legs []LegProgress) SlipProgress`                           | Combined parlay progress, summary, `ScheduledCount`, hit probability, and `ProbDelta`/`ProbTrend`. |
| `BuildSlipChart(preGameProb float64, slipPoints []ProbPoint, legs []LegChartInput) SlipChart` | Pure `320×112` clamped monotone cubic `<path>` geometry, annotations, settlement/swing markers, scrub points, compressed window breaks, and `0–100%` leg overlays. |
| `BuildLegSparkline(preGameProb float64, tone string, points []ProbPoint) LegSparkline` | Pure `56×18` clamped monotone cubic `<path>` `d` string and pre-game baseline on a `0–100%` axis for one leg. |
