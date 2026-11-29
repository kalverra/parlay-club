---
id: odds-math
title: Odds math
type: reference
summary: Formulas in internal/parlay for odds, implied probability, de-vigging, price edge, fair EV, payouts, units, injury protection, and the estimated same-game payout, plus internal/progress for live progress and hit probability.
tags: [odds, parlay, math, payout, units, injury-protection, same-game, sgp, reference-price, implied-probability, devig, power-devig, shin-devig, price-edge, fair-ev, live-progress, hit-probability]
---

# Odds math

## Summary

`internal/parlay` holds the pure odds math behind a slip. It converts between American and decimal odds, multiplies legs
into combined odds, picks a reference price, and turns odds into a payout or a unit result. `internal/progress` builds
on those pre-game implied probabilities to compute deterministic live leg and parlay progress and hit probabilities from
the game clock, score, and ESPN box score. Both packages read no database and take every input as an argument. The app
works in decimal odds and shows American odds.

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

## Estimated same-game payout

Books do not pay the raw product of leg decimals on a same-game parlay. `internal/analyzer` models that cut when it
prices a slip, without changing the `CombinedOdds` used by the payout calculator and slip rows. Graded legs are grouped
by game, and each group pays:

```text
hold         = 1 - (1 - holdPerLeg) ^ k
groupDecimal = min(product, (1 - hold) / fairJoint)
```

`product` is the product of the group's leg decimals, `fairJoint` is the copula joint probability for those legs, and
`k` is the group size. `holdPerLeg` defaults to `0.07` (`V2Config.SGPHoldPerLeg`). A one-leg group pays its decimal.
The `min` means the estimate never pays more than the independent product, even when the legs are negatively correlated.

| Same-game legs | Assumed group hold |
| -------------- | ------------------ |
| `1`            | `0%`               |
| `2`            | `13.5%`            |
| `3`            | `19.6%`            |
| `4`            | `25.2%`            |

`EstTicketDec` is the product of the group decimals across the ticket, so independent games still multiply. The slip
grade uses it in place of the raw product for `Price & Vig`, `TicketHoldPct`, and `VegasImpliedProb`. `CorrTaxPct` is
`1 - EstTicketDec / CombinedOdds`, the share of the independent payout the estimate assumes the book keeps.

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

| Result                     | Dollar P/L                                  |
| -------------------------- | ------------------------------------------- |
| `WON`                      | `NetProfit(stake, decimal, boostPct, feePct)` |
| `LOST`                     | `−TotalOutlay(stake, feePct)`               |
| `PUSH`, `VOID`             | `−ProtectionFee(stake, feePct)`             |
| `PENDING`, `NEEDS_GRADING` | `0`                                         |

On `PUSH` or `VOID`, the base stake returns while the non-refundable protection fee remains spent.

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

`internal/web` formats raw implied probabilities in two ways depending on the surface:

- **Human-first (`formatImpliedHuman`):** Leads with the implied percentage and plain-English frequency via
  `parlay.FormatOneIn` (`"%s implied · %s"`, e.g. `"52% implied · ~1 in 2"` or `"13% implied · ~1 in 8"`) ahead of
  secondary American odds on slip leg rows, pick board options, highlights, and research cards. In the Build Grade
  drawer's Market Reality box, `parlay.FormatImpliedReality` formats the full sentence (`"13% implied (hits ~1 in 8 times)"`,
  `"<1% implied (hits ...)"`, or `">99% implied (hits almost every time)"`).
- **Compact percentage (`formatImpliedChance`):** Formats percentages for tight numeric chips and as the prefix inside
  `formatImpliedHuman`:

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
by median across books, never mixing sides from different books.

#### Shin (`DevigTwoWayShin`)

`DevigTwoWayShin(priceA, priceB)` models bookmaker vig using Shin's insider-trading fraction `z ∈ (0, 1)` and solves
`probA(z) + probB(z) = 1`:

```text
prob_i(z) = (sqrt(z^2 + 4 × (1 − z) × (p_i^2 / overround)) − z) / (2 × (1 − z))
vig       = overround - 1
```

It returns `(pA, pB, 0, true)` when `|vig| ≤ 1e-13`, and falls back to multiplicative normalization when `vig < 0`
(since `z ∈ (0, 1)` requires a positive overround). For positive overround, it solves for `z` via 80-step bisection on
`[0, 1 − 1e-12]` until `|probA + probB − 1| ≤ 1e-13`. Like Power, Shin assigns a higher fair probability to the favorite
and a lower fair probability to the longshot than multiplicative normalization on asymmetric lines.

### Price edge and fair EV

`PriceEdge(retailAmerican, fairProb)` measures probability-point difference between a sharp fair probability and a
retail American price:

```text
edge = fairProb - ImpliedProb(retailAmerican)
```

Positive values mean the retail price pays better than the sharp fair probability; negative values mean extra juice or
shading. Invalid inputs (`retailAmerican == 0` or `fairProb` outside `(0, 1)`) return `0`.

`FairEV(fairProb, retailAmerican)` computes expected value per unit staked as a decimal fraction (used as an internal
scoring signal rather than user-facing `"+EV %"` copy):

```text
ev = fairProb × AmericanToDecimal(retailAmerican) - 1
```

It returns `0` when `fairProb` is not strictly inside `(0, 1)` (including `NaN`, `Inf`, `≤ 0`, or `≥ 1`) or when
`retailAmerican == 0` (`AmericanToDecimal(retailAmerican) ≤ 1`).

## Live progress and hit probability

`internal/progress` evaluates live leg and parlay progress deterministically without network calls or live odds feeds.
Every live market anchors to the leg's pre-game implied probability `preProb = parlay.ImpliedProb(leg.Odds)`, clamped to
`p0 ∈ [0.02, 0.98]` (defaulting to `0.50` when odds are missing or invalid). As remaining game time approaches `0`, live
probability converges toward `0` or `1`, clamped to `[0.01, 0.99]` while a leg is still `LIVE`.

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

Let `Φ` be the standard normal CDF and `Φ⁻¹` its inverse (Acklam's rational approximation). With
`σ_rem = σ_full × √remFrac`:

**`SPREAD` and `ML`** (`line = 0` for `ML`, `σ_full = 13.5` points):

```text
μ_full   = -line + σ_full × Φ⁻¹(p0)
μ_rem    = μ_full × remFrac
cur      = (teamScore - oppScore) + line
liveProb = clamp(Φ((cur + μ_rem) / σ_rem), 0.01, 0.99)
pct      = liveProb × 100
```

**`TOTAL`, `TEAM_TOTAL`, and yardage/volume player props** use `σ_full`:

| Market | `σ_full` | Monotonic |
| ------ | -------- | --------- |
| `TOTAL` | `13.5` pts | Yes |
| `TEAM_TOTAL` | `9.5` pts | Yes |
| `PASS_YDS` | `0.30 × max(line, 1)` | No |
| `RUSH_YDS` | `0.45 × max(line, 1)` | No |
| `RUSH_REC_YDS` | `0.40 × max(line, 1)` | No |
| `REC_YDS` | `0.50 × max(line, 1)` | No |
| `RUSH_ATT` | `0.30 × max(line, 1)` | Yes |
| `RECEPTIONS` | `0.40 × max(line, 1)` | Yes |
| `KICKER_PTS` | `0.45 × max(line, 1)` | Yes |

For monotonic markets, `cur > line` while `LIVE` settles early: `OVER` becomes `CASHED` (`1.0`, `100%`) and `UNDER`
becomes `BUSTED` (`0.0`, `0%`). Yardage markets can lose yards on negative plays, so they stay `LIVE` until `FINAL`.
Otherwise:

```text
OVER:
  μ_full   = line + σ_full × Φ⁻¹(p0)
  liveProb = clamp(Φ((cur + μ_full×remFrac - line) / σ_rem), 0.01, 0.99)
  pct      = clamp(cur / line × 100, 0, 100)
UNDER:
  μ_full   = line - σ_full × Φ⁻¹(p0)
  liveProb = clamp(Φ((line - cur - μ_full×remFrac) / σ_rem), 0.01, 0.99)
  pct      = clamp((line - cur) / line × 100, 0, 100)
```

### Poisson touchdown models

- **`ANYTIME_TD`** (`YES` or `NO`, defaulting to `YES` if side is empty): if `curTDs ≥ 1` while `LIVE`, `YES` becomes
  `CASHED` and `NO` becomes `BUSTED`. While `curTDs == 0`, with `p0_yes = p0` (or `1 - p0` for `NO`):
  `λ_full = -ln(1 - p0_yes)` and `p_yes = 1 - exp(-λ_full × remFrac)`. `YES` gets `liveProb = clamp(p_yes, 0.01, 0.99)`
  and `0%` fill; `NO` gets `clamp(1 - p_yes, 0.01, 0.99)` and `100%` fill.
- **`PASS_TDS`** (`OVER` or `UNDER`): if `cur > line` while `LIVE`, `OVER` becomes `CASHED` and `UNDER` becomes
  `BUSTED`. Otherwise `solvePoissonLambda` solves `P(Poisson(λ_full) ≥ k_full) = target` over `[0, 20]` via 20-step
  binary search (`k_full = max(floor(line) + 1, 1)` with `target = p0` for `OVER`; `k_full = max(ceil(line), 1)` with
  `target = 1 - p0` for `UNDER`), then evaluates the remaining Poisson tail at `λ_rem = λ_full × remFrac` for
  `needed = floor(line - cur) + 1` (`OVER`) or `1 - P(X_rem ≥ ceil(line - cur))` (`UNDER`).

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

## Where it shows up

The Slip tab uses reference odds and `Payout` for its payout calculator, and displays `formatImpliedHuman` (via
`ImpliedProb`, `DecimalImpliedProb`, and `parlay.FormatOneIn`) on leg rows, payout combined/reference odds, and
cleanest-build highlights, with `parlay.FormatImpliedReality` in the Build Grade drawer's Market Reality box. Quick-add
pills prefill the user's home-book price, or the median across all books when the user has no home book or no price
there. The record book uses the same profit term, `stake × (D − 1) × (1 + boost/100)`, for dollar P/L on slips where a
person logged a wager.

## API

### `internal/parlay`

| Function                                                    | Returns                                                         |
| ----------------------------------------------------------- | --------------------------------------------------------------- |
| `AmericanToDecimal(american int) float64`                   | Decimal price, or `0` for an invalid price.                     |
| `DecimalToAmerican(decimal float64) int`                    | Rounded American price, or `0` for `d ≤ 1`.                     |
| `DecimalImpliedProb(decimal float64) float64`               | Raw implied probability in `(0, 1)`, or `0` for `d ≤ 1`, `NaN`, or `Inf`. |
| `ImpliedProb(american int) float64`                         | Raw implied probability in `(0, 1)`, or `0` for `0`.            |
| `FormatOneIn(prob float64) string`                          | Human-friendly frequency ratio (`"~1 in 8"`, `"~2 in 3"`, `"almost every time"`), or `""`. |
| `FormatImpliedReality(prob float64) string`                 | Plain-English implied reality (`"13% implied (hits ~1 in 8 times)"`), or `""`. |
| `DevigTwoWay(priceA, priceB int) (float64, float64, bool)` | Multiplicative fair probabilities `(probA, probB)` and `ok`. |
| `DevigTwoWayPower(priceA, priceB int) (float64, float64, float64, bool)` | Power-method fair probabilities `(probA, probB, vig, ok)`. |
| `DevigTwoWayShin(priceA, priceB int) (float64, float64, float64, bool)` | Shin-model fair probabilities `(probA, probB, vig, ok)`. |
| `VigPct(priceA, priceB int) (float64, bool)` | Two-way overround vig (`overround - 1`) and `ok`. |
| `PriceEdge(retailAmerican int, fairProb float64) float64` | `fairProb - ImpliedProb(retailAmerican)`, or `0`. |
| `FairEV(fairProb float64, retailAmerican int) float64` | `fairProb * AmericanToDecimal(retailAmerican) - 1`, or `0`. |
| `CombinedOdds(legs []Leg) float64`                          | Product of counting leg decimals, or `1`.               |
| `ReferencePrice(candidates []float64, own float64) float64` | Candidate median, or `own` when empty.                  |
| `Payout(stake, decimal, boostPct float64) float64`          | Total return including the stake.                       |
| `ProtectionFee(stake, feePct float64) float64`              | Non-refundable protection surcharge, or `0` for invalid inputs. |
| `TotalOutlay(stake, feePct float64) float64`                | Base stake plus `ProtectionFee`.                        |
| `NetProfit(stake, decimal, boostPct, feePct float64) float64` | Net winning profit (`Payout - TotalOutlay`).          |
| `EffectiveOdds(decimal, boostPct, feePct float64) float64`  | True return multiple per dollar risked, or `0` for `d ≤ 1`. |
| `WagerPL(result Result, stake, decimal, boostPct, feePct float64) float64` | Settled personal wager dollar P/L after protection fee. |
| `EvaluateProtection(legs []ProtectionLeg, feePct float64) ProtectionAdvice` | Deterministic protection recommendation (`take`, `borderline`, `skip`, or `none`). |
| `Units(result Result, decimal float64) float64`             | Profit in units for a graded slip.                      |
| `Result.Counts() bool`                                      | False for `PUSH` and `VOID`.                            |

### `internal/progress`

| Function                                                                  | Returns                                                                 |
| ------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `RemainingFraction(status db.GameStatus, period *int, clock *string) float64` | Fraction of regulation remaining in `[0, 1]` (up to `0.167` in OT). |
| `ClockLabel(status db.GameStatus, period *int, clock *string) string`     | Compact clock display (`"Q3 8:42"`, `"Halftime"`, `"Final"`, etc.).     |
| `EvaluateLeg(leg db.Leg, game *db.Game, box *espn.BoxScore) LegProgress`  | Live or settled progress, `GameProgressPct`, tone, stat/clock labels, hit probability, and `ProbDelta`/`ProbTrend`. |
| `EvaluateSlip(legs []LegProgress) SlipProgress`                           | Combined parlay progress, summary, `ScheduledCount`, hit probability, and `ProbDelta`/`ProbTrend`. |
