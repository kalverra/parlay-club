# Design: Grade legs by how they fit the parlay

## Context

All grading runs through `analyzer.GradingEngine` (`ScoreLeg`, `EvaluateSlip`), with `EngineV2` active
(`internal/analyzer/grade_v2.go`). It is pure Go with no I/O, which keeps every change table-testable.

```mermaid
flowchart LR
  subgraph analyzer["internal/analyzer"]
    SL["scoreLegInternal: price curve + unpriced caps"] --> LG["LegGrade.Letter/Score"]
    ES["EvaluateSlip"] --> SL
    ES --> Joint["estimateSlipJoint → modelv2 copula (all legs at once)"]
    Joint --> Agg["aggregateMultiLegProbs: combinedDec = Π leg decimals"]
    Agg --> SP["scoreSlipPriceVigPillar: n-th root EV + SGP tax test"]
    Agg --> Bonus["+3/+4/+6 correlation bonus"]
    SP --> SG["SlipGrade"]
    Bonus --> SG
    Warn["AnalyzeSlip warnings (chalk, combo, conflicts)"] -->|"conflict caps only"| SG
  end
  LG --> Board["board: highlights, explorer, pick rows, research (ScoreLeg)"]
  SG --> Web["internal/web analyzerView → GradeView (slip panel, tray, drawer)"]
  SG --> Eval["internal/eval: slip bands; leg bands from SlipGrade.LegGrades"]
  Web --> Realism["computeRealism: Hit-Rate Realism label (web only)"]
  Web --> OneIn["parlay.FormatOneIn / FormatImpliedReality: '~1 in 8'"]
```

Constraints and invariants that hold today and must keep holding:

- **Fair reference rules.** Every graded probability comes from `FairRef`; thin legs get no letter; the prop model moves
  nothing unless its real-line gate passes.
- **Leg-count neutrality.** Five -110 legs across games grade the same as one (`TestV2_LegCountNeutralAndTicketHold`).
- **Copula semantics.** `modelv2.Copula.EstimateJoint` treats separate games as independent and returns `JointProb`,
  `CorrMultiplier`, and sorted `PairCorrelations`. Calling it on one game's legs gives that game's joint, so a full
  slip's joint is the product of per-game joints.
- **Who reads `LegGrade.Letter`.** Highlights, the explorer, pick-board rows, research, Process vs. Outcome leg views,
  and eval leg bands (slips mode reads `SlipGrade.LegGrades[i]`, market mode calls `ScoreLeg`). Each of them means the
  standalone price grade.
- **No SGP price source.** Odds rows hold single-leg prices only. The only real ticket prices are `wagers.odds`, which
  members log after they place a bet.
- **Cost.** The full-slate highlights latency budget test (`TestEngineV2FullSlateLatencyBudget`) bounds how many copula
  calls a request may make.

## Approach

### Shape of the result

`LegGrade.Letter` and `Score` keep meaning the standalone price grade, so every `ScoreLeg` consumer and the eval leg
bands stay as they are. `EvaluateSlip` adds a `Fit` to each graded leg when the slip has two or more graded legs, and a
`Reach` to every graded slip. Surfaces that show a leg *on a slip* render `Fit` first and the standalone grade as an "On
its own" line.

```mermaid
classDiagram
  class LegGrade {
    Letter, Score  // standalone price grade (unchanged)
    Fit *LegFit     // nil outside a 2+ leg slip
  }
  class LegFit {
    Letter string
    Score int
    Role LegRole
    CondProb float64   // P(leg | rest of ticket)
    PayoutLift float64 // ticket decimal with ÷ without
    Reasons []string   // 1-3, names other legs and owners
  }
  class SlipGrade {
    Reach Reach
    EstTicketDec float64 // estimated book payout (new)
    CorrTaxPct float64   // now filled on SGPs
  }
  class Reach {
    Key string   // realistic | fun_shot | long_shot | lottery
    Label string // "Realistic", "Fun shot", "Long shot", "Lottery ticket"
    Pct float64  // fair joint hit chance
  }
  LegGrade --> LegFit
  SlipGrade --> Reach
  SlipGrade --> LegGrade
```

`LegRole` is a string enum: `odd_one_out`, `passenger`, `stack_piece`, `anchor`, `payout_kicker`, `lone_wolf`.

### Honest same-game ticket pricing

The engine stops treating `Π leg decimals` as the ticket price. Legs are grouped by game. A one-leg group pays its
decimal. A group of `k ≥ 2` same-game legs pays the shorter of the product and the correlated fair price less an assumed
book cut:

```go
// estGroupDec is the payout we assume a book offers for k same-game legs.
func estGroupDec(product, fairJoint float64, k int, holdPerLeg float64) float64 {
	hold := 1 - math.Pow(1-holdPerLeg, float64(k)) // 0.07 → 13.5% for 2 legs, 19.6% for 3
	return min(product, (1-hold)/fairJoint)
}
```

`EstTicketDec` is the product of group payouts. It replaces `combinedDec` in the slip Price & Vig pillar, the slip
`TicketHoldPct`, and the slip `VegasImpliedProb`. `CorrTaxPct = 1 − EstTicketDec / Π leg decimals`. `V2Config` gains
`SGPHoldPerLeg` (default `0.07`). The old `SGPCorrTaxMinMult` / `SGPCorrTaxPenalty` test goes away, because the tax is
now in the price itself. The correlation bonus shrinks to a single `+3` script credit for a coherent stack
(`corrMult ≥ 1.05` or a stack rule, with no conflict). The value of the correlation is already in the joint, so the old
`+4`/`+6` counted it twice.

The 0.07 starting value is checked offline. The eval suite compares `EstTicketDec` with `wagers.odds` on settled slips
that have a logged wager, and reports the median gap by same-game leg count. Retuning is a config change.

### Leg fit by leave-one-out

```mermaid
flowchart TD
  ES["EvaluateSlip (≥2 graded legs)"] --> Groups["group graded legs by game"]
  Groups --> GJ["per-game joint + estGroupDec (1 copula call per multi-leg game)"]
  GJ --> Full["full ticket: joint, EstTicketDec"]
  Groups --> LOO["for each leg i: recompute only i's game group without i"]
  LOO --> Cond["CondProb = joint_full / joint_without"]
  LOO --> Lift["PayoutLift = EstTicketDec_full / EstTicketDec_without"]
  Cond --> MEV["marginal EV = CondProb × PayoutLift − 1"]
  Lift --> MEV
  MEV --> Curve["evToPriceScore (same curve as price)"]
  Curve --> Adj["script credit / caps from pairs + warnings naming leg i"]
  Adj --> Fit["LegFit: Letter, Score, Role, Reasons"]
```

The marginal EV is the leg's price *given the rest of the ticket*. On a cross-game leg with no warnings, `CondProb` is
the leg's fair chance and `PayoutLift` is its decimal, so its fit score equals its standalone price score. A property
test holds this invariant. It changes only when the leg interacts with the ticket:

| Signal on leg *i*                                                         | Effect on fit                   | Reason copy (sketch)                                       |
| ------------------------------------------------------------------------- | ------------------------------- | ---------------------------------------------------------- |
| Pair correlation ≥ 0.15 with another leg, no conflict                     | `+3`                            | "Pairs with Mike's Allen over: a shootout cashes both."    |
| Pair correlation ≤ −0.15, or named in `trailing_rb` / `total_contradiction` | cap `72` (Danger) / `84` (Warn) | "Pulls against Sam's Under 49.5."                          |
| Named in `book_combo_ineligible` / `book_combo_restricted`                | cap `72` / `84`                 | "DraftKings and FanDuel usually won't combine this with…"  |
| `chalk` warning on this leg                                               | cap `84`                        | "Adds 1.22× for an 18% chance to sink the ticket."         |
| Unpriced Danger / Warn on the leg itself                                  | same caps as standalone         | existing overlay copy                                      |

Caps reuse `v2CapDangerMax` and `v2CapWarnMax`. Only warnings whose `LegIDs` include leg *i* touch its fit, so the pick
that causes a problem carries it.

Roles are assigned in order, and the first match wins. Role copy is descriptive and never blames:

```mermaid
flowchart TD
  A{"conflict cap applied?"} -->|yes| OO["Odd one out"]
  A -->|no| B{"CondProb ≥ 0.95 or PayoutLift < 1.10?"}
  B -->|yes| P["Passenger"]
  B -->|no| C{"positive pair ≥ 0.15?"}
  C -->|yes| SP["Stack piece"]
  C -->|no| D{"CondProb ≥ 0.65?"}
  D -->|yes| AN["Anchor"]
  D -->|no| E{"PayoutLift ≥ 2.5?"}
  E -->|yes| PK["Payout kicker"]
  E -->|no| LW["Lone wolf"]
```

Thin legs are left out of the fit ticket and get no `Fit`. The slip still shows "Not enough data to grade the whole
ticket", but gradable legs get fit against the other gradable legs, and their reasons note that a leg was left out. A
one-leg slip has no fit. The leg's standalone grade is its grade.

Cost: one copula call per multi-leg game for the full ticket, plus one per leg in a multi-leg game for leave-one-out.
Cross-game legs need no extra calls. A 10-leg slip with one 3-leg stack makes 4 calls.

### Reach

`Reach` is computed in the analyzer from the slip's fair joint (`CalibratedProb`), so the web layer stops owning
`computeRealism`:

| Fair joint hit chance | Key         | Label          |
| --------------------- | ----------- | -------------- |
| ≥ 25%                 | `realistic` | Realistic      |
| 10–25%                | `fun_shot`  | Fun shot       |
| 2–10%                 | `long_shot` | Long shot      |
| < 2%                  | `lottery`   | Lottery ticket |

Reach never moves the letter or the descriptor, and no slip size is capped. This answers the proposal's open question:
the letter grades the build, and reach states the shot. The glance card shows it as its own chip: `B · Solid Build` then
`Lottery ticket · 0.4% to hit`.

### Percentages only

Every probability shows as a percentage. `parlay.FormatOneIn` is deleted, and `FormatImpliedReality` becomes
`"13% implied"` (`"<1% implied"`, `">99% implied"`; one decimal under 1%, e.g. `"0.4%"`). `GradeView.VegasImplied` and
`FairNoVig` drop the `· ~1 in N` suffix, and the payout calculator and slip rows follow. Sub-1% values show one decimal,
so an eight-leg ticket reads `0.4%`, not `<1%`.

### Surfaces

```mermaid
flowchart LR
  ES["EvaluateSlip"] --> AV["web.analyzerView"]
  AV -->|"LegGrade.Fit != nil"| FitPill["leg pill: fit letter + role chip"]
  AV -->|"always"| Own["drawer: 'On its own: B · Solid Build'"]
  AV --> ReachChip["slip glance: Reach chip"]
  Tray["pick tray (pick.go)"] -->|"whole slip, all members"| ES
  HL["board.SelectHighlights(opts.SlipLegs)"] -->|"candidate + slip legs"| ES
  HL --> Strip["'Best fits for this slip'"]
```

- **Slip panel and tray.** A leg pill shows the fit letter and role. The drawer leads with fit reasons and keeps the
  standalone grade as one "On its own" line. The tray computes fit against the whole slip, every member's legs, because
  the ticket is shared. This settles the third open question.
- **Highlights.** `HighlightOptions` gains `SlipLegs []analyzer.Leg`. When it is set, candidates are prefiltered by
  standalone grade ≥ B (cheap `ScoreLeg`), capped at 24 per pool, then scored by evaluating `SlipLegs + candidate` and
  reading the candidate's `Fit`. The strip keeps A fits ranked by fit score and titles itself "Best fits for this slip".
  With no slip legs, today's standalone path runs as-is. Combos keep scoring through `EvaluateSlip`, and they now price
  honestly. Because a same-game group pays the assumed SGP hold, a same-game candidate's fit usually falls below A, so
  the strip mostly suggests cross-game legs and hides a same-game add that would cost more than it adds.
- **Board rows, explorer, research.** No change. They show the standalone grade.

### Rejected options

- **Make `LegGrade.Letter` the fit letter.** Every board, eval, and Process vs. Outcome consumer would silently change
  meaning, and eval leg bands would mix price and fit calibration.
- **Fit as a weighted blend of price, script, and payout pillars.** Weights are tuning knobs with no ground truth. The
  marginal-EV form reduces to the standalone price on independent legs and needs one curve, not new weights.
- **Shapley-style attribution over all leg subsets.** It is exponential in legs and buys nothing over leave-one-out for
  explaining a single pick.
- **Reach caps the letter.** That would bring back a leg-count penalty, which `adr-market-grounded-grades` removed on
  purpose.

## Verification

Standard checks: `mise run test`, `mise run lint`, `good-vibes docs lint`.

Behavioral table tests in `internal/analyzer` turn the proposal's audit into regressions:

| Slip                                          | Must hold                                                                                                                  |
| --------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| 8 × -110 spreads, separate games              | every leg fit `B`, role Lone wolf, fit score == standalone score; slip `B`; Reach Lottery ticket, `Pct ≈ 0.004`             |
| Team -3 + same team ML                        | slip no longer `A`; ML fit ≤ `C`, role Odd one out or Passenger, reason names the spread; standalone ML letter unchanged |
| Allen pass O + Shakir rec O + game Over       | `CorrTaxPct > 0`, `TicketHoldPct > 0`, slip below `A 98`; each leg role Stack piece                                        |
| Allen pass O + game Under                     | both legs role Odd one out, fit ≤ `C`, each reason names the other leg                                                     |
| -455 favorite + two -110 legs, separate games | favorite fit ≤ `84` with chalk reason; standalone favorite still `A`                                                        |
| One leg                                       | `Fit == nil`; Reach present                                                                                                |
| One thin leg + two gradable                   | slip thin; gradable legs have `Fit`; thin leg `Fit == nil`                                                                 |

Property and invariant tests:

- For random cross-game slips with no warnings, every leg's fit score equals its standalone price score.
- Adding a fair-priced cross-game leg never lowers the slip letter (existing test keeps passing).
- `EvaluateSlip` output is deterministic across runs and leg order (fit keyed by `LegID`).
- `estGroupDec ≤ product` always, and equality holds for single-leg groups.
- Fit reasons and role copy pass `assertFriendlyV2Tone`.

Integration:

- `board` tests: with `SlipLegs` holding an Allen pass over, a Shakir rec over scores a higher fit than an equally
  priced same-game non-partner, while the assumed SGP hold keeps both below A; a cross-game A leg fills the strip, legs
  already on the slip never appear, and the no-slip path stays unchanged. The full-slate latency budget test still
  passes with `SlipLegs` set.
- `internal/web` tests: the slip panel and tray render the fit letter, the role chip, the "On its own" line, and the
  Reach chip. No rendered page or partial contains `1 in` (a template-wide assertion over the golden render tests).
- `internal/eval`: `benchmark_dataset.json` leg band numbers are unchanged, since leg bands still read the standalone
  letter. Slip band shifts are reviewed by hand. The new ticket price check reports a median gap per same-game leg
  count.

Manual: run the sandbox (`run` skill) at 375px. Open a slip with a stack and a conflict, the tray, the drawer, and the
highlights strip. Confirm that roles read friendly and that the Reach chip and pills fit on one line.

## Risks

- **Assumed SGP hold is wrong.** Too high, and correlated stacks read as overpriced; too low, and the old free-value bug
  half-returns. We'd notice in the eval ticket price check against logged wagers. It is one config value to retune.
- **Fit and standalone letters confuse people.** The same pick shows `A` on the board and `C` on a slip. The drawer's
  "On its own" line and the reason copy carry the explanation, and the manual check reviews the copy.
- **Highlights get slower.** Fit scoring calls `EvaluateSlip` per candidate. The prefilter, the 24-candidate cap, and
  the existing latency budget test bound it. A failing budget test blocks the phase.
- **Role copy reads as blame in a group setting.** "Odd one out" on a friend's pick could sting. Copy is tone-tested,
  names the interaction rather than the person, and gets the manual review.
- **Eval drift.** Slip band history shifts once honest pricing lands, so the Process vs. Outcome labels on past slips
  may flip. That is expected because grades are not persisted; the closeout notes it.
- **Same-game combos leave the A-grade highlight strip.** The assumed SGP hold caps any same-game group near the hold
  EV, so `board.SelectHighlights` keeps only cross-game combos and, on the fit path, mostly cross-game single legs.
  Phase 1 tests expect single-leg A highlights from a same-game fixture; Phase 5 keeps those when no slip legs exist and
  hides a same-game add on an open slip when its fit stays below A.
- **`FormatOneIn` removal misses a template.** The template-wide `1 in` assertion catches it.

## TODO

### Phase 1: Price same-game tickets the way books do

Complexity: high (changes slip pricing invariants shared by the copula, SGP tax, hold, and highlights combos; an easy
patch could leave the double-counted bonus in place)

Risk: medium (every multi-leg slip letter can shift, but pure Go table tests and the existing SGP tests cover it)

- [x] Group graded legs by game, compute per-game joints and `estGroupDec` with `V2Config.SGPHoldPerLeg = 0.07`, add
      `SlipGrade.EstTicketDec`, and use it for the slip Price & Vig pillar, `TicketHoldPct`, `VegasImpliedProb`, and
      `CorrTaxPct`. Replace the SGP tax test and the `+4`/`+6` bonus with a single `+3` coherent-stack credit, and add
      the regression rows for the shootout stack and the spread + ML combo. Update `docs/concepts/analyzer.md`,
      `docs/reference/analyzer-rules.md` (score caps and SGP pricing), and `docs/reference/odds-math.md` (estimated
      same-game payout).
- [x] Add the eval ticket price check that compares `EstTicketDec` with logged `wagers.odds` on settled slips, reported
      per same-game leg count in `cmd/eval` output and Grading Results, and document it in `docs/concepts/analyzer.md`
      under offline evals.

### Phase 2: Leg fit and roles

Complexity: high (leave-one-out over per-game copula groups must stay consistent with the slip joint, and caps must key
on the warnings that name each leg)

Risk: low (analyzer-only, `LegGrade.Letter` is untouched so no consumer changes, and table and property tests cover the
math)

- [x] Add `LegFit` and `LegRole`, compute leave-one-out `CondProb`, `PayoutLift`, and marginal EV through
      `evToPriceScore` in `EvaluateSlip`, apply the pair, conflict, combo, chalk, and unpriced caps from warnings naming
      the leg, assign roles in order, and write owner-naming reasons. Cover the proposal's audit rows, the cross-game
      fit == standalone property test, thin and single-leg cases, and tone. Document fit in `docs/concepts/analyzer.md`
      and its caps and role rules in `docs/reference/analyzer-rules.md`.
- [x] Amend `GLOSSARY.md`: redefine **Build grade** so that a leg's grade on a multi-leg slip is its fit with that slip
      and its standalone grade is its price, and add **Leg fit** and **Leg role**.

### Phase 3: Reach and percentages only

Complexity: medium (moves realism labeling from web into the analyzer and changes shared formatting helpers used by
several views)

Risk: medium (copy changes across many templates where only golden render tests catch drift)

- [x] Add `SlipGrade.Reach` from the fair joint with the four bands, replace `computeRealism` with it, and add the
      **Reach** term to `GLOSSARY.md`. Document it in `docs/concepts/analyzer.md`.
- [x] Delete `parlay.FormatOneIn`, make `FormatImpliedReality` and the `GradeView` and payout copy percent-only with one
      decimal under 1%, and add the template-wide `1 in` assertion. Update `docs/reference/odds-math.md`,
      `docs/concepts/slips.md`, and `docs/concepts/analyzer.md` where they quote `1 in X`.

### Phase 4: Show fit, roles, and reach on the slip and tray

Complexity: medium (threads new fields through `analyzerView`, `GradeView`, the tray filter, and several partials
without breaking the standalone pill paths)

Risk: medium (phone-width layout and tone are only partly covered by render tests)

- [x] Render the fit letter and role chip on slip panel and tray leg pills, lead the leg drawer with fit reasons plus an
      "On its own" standalone line, and add the Reach chip to the slip glance card. Compute the tray's fit against the
      whole slip, cover it with `internal/web` render tests, check it at 375px in the sandbox, and update
      `docs/concepts/analyzer.md` (layers 1 and 2) and `docs/concepts/slips.md` (tray and leg rows).

### Phase 5: Best fits for this slip

Complexity: medium (highlights gain a slip-aware path that must stay inside the latency budget and keep the no-slip path
identical)

Risk: medium (hub and pick-detail strips change for every open slip; ranking quality is checked by unit tests, not real
use)

- [x] Add `HighlightOptions.SlipLegs`, prefilter candidates by standalone grade ≥ B with a 24-candidate cap, rank by the
      candidate's `Fit`, title the strip "Best fits for this slip", and pass the open slip's legs from the hub and pick
      detail handlers. Cover stack-partner ranking, exclusion of picked legs, the unchanged no-slip path, and the
      latency budget, and update the Cleanest Builds section of `docs/concepts/analyzer.md` and
      `docs/concepts/slips.md`.

## Reviews

- [x] Final review: claude@claude-opus-5-5
