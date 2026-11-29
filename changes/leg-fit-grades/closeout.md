# Close-out

## Overview

Grading now runs one pass over the slip. Legs are grouped by game, each group is priced through its own copula joint
with an assumed book cut, and that one set of groups feeds the ticket price, each leg's leave-one-out fit, and the
slip's Reach band.

```mermaid
flowchart LR
  Legs["Graded legs"] --> Groups["Group by game"]
  Groups --> Joint["Per-game copula joint"]
  Joint --> Est["EstTicketDec = min(product, (1 - hold) / fairJoint)"]
  Est --> Slip["Slip letter: Price & Vig, hold, Vegas implied, CorrTaxPct"]
  Est --> Fit["Leg fit: CondProb x PayoutLift - 1, scored on evToPriceScore"]
  Joint --> Fit
  Warn["Warnings naming the leg"] --> Fit
  Fit --> Role["Role tag (first match wins)"]
  Fit --> UI["Slip pills, drawer reasons, On its own line"]
  Joint --> Reach["Reach band + hit percent"]
  Reach --> Chip["Slip glance chip only"]
  Fit --> Strip["Best fits for this slip: single legs, A fits"]
  Price["LegGrade.Letter: standalone price"] --> Board["Board rows, eval leg bands, Process vs Outcome"]
```

`LegGrade.Letter` kept its old meaning, so nothing outside a slip changed meaning. Everything new hangs beside it.

## Consequences

- **Easier:** A leg's letter on a slip now answers the question people actually ask when they add a pick. The board,
  eval leg bands, and Process vs. Outcome keep reading the standalone price grade, so those comparisons stay valid.
- **Easier:** Slip price and leg fit come from the same per-game groups, so the ticket's price and the reasons a leg does
  or does not fit cannot drift apart. A change to one shows up in the other.
- **Easier:** Same-game stacks no longer collect phantom value. A correlated ticket is priced with an assumed cut, the
  Heavy SGP Tax pill fires off that estimate, and the correlation credit is a single `+3` for a coherent stack instead
  of a second `+4`/`+6` payout bonus on top of the joint.
- **Easier:** With a slip open, highlights answer "what fits what we already have" instead of "what is the best price on
  the board", and legs already on the slip never resurface.
- **Easier:** Every probability is a percentage with a template-wide test that fails on reintroduced `1 in` copy.
- **Harder:** A pick now carries two letters in different places (fit on a slip, price on the board). Every new surface
  has to choose one, and copy has to explain the gap. Someone "fixing" the board to match the slip would break eval
  calibration.
- **Harder:** Fit costs one copula call per leg in a multi-leg game group, so the highlight strip leans on a standalone
  prefilter, a 24-candidate cap, and a latency budget test. Raising the cap or the prefilter floor spends real request
  time.
- **Harder:** Same-game single legs almost never reach an A fit under the assumed hold, so the fit strip mostly suggests
  cross-game legs. That is correct pricing, but it reads as if the app avoids stacks.
- **Revisit:** `SGPHoldPerLeg = 0.07` is a starting value with no calibration run behind it yet. Too high and honest
  stacks look overpriced; too low and the old free-value bug half-returns.
- **Revisit:** Reach stayed a label rather than a cap. A slip can still grade well and hit 0.4%; whether that should ever
  lower the letter is open.
- **Revisit:** The role chip is neutral-toned for every role, including Odd one out, to avoid pointing at a friend. If
  the manual review wants more signal, that is a styling decision, not a math one.
- **Revisit:** Historical slip bands and Process vs. Outcome labels shift, because grades are not persisted and past
  slips now price same-game legs honestly. That is expected drift, not a bug.

## Alternatives considered

- **Make `LegGrade.Letter` mean fit.** Rejected: board rows, eval leg bands, and Process vs. Outcome all read that field
  and mean price. One field with two meanings would mix price and fit calibration in the evals and silently change
  every existing screen.
- **Blend price, script, and payout into a weighted fit score.** Rejected: the weights would be tuning knobs with no
  ground truth. The marginal-EV form uses one existing curve and reduces to the standalone price on independent legs,
  which is a property a test can hold.
- **Shapley-style attribution across leg subsets.** Rejected: exponential in legs and no more explanatory than
  leave-one-out for a single pick.
- **Let Reach cap the slip letter.** Rejected: that reintroduces a leg-count penalty, which
  `adr-market-grounded-grades` removed on purpose. Reach states the shot; the letter grades the build.
- **Keep the SGP tax test and the `+4`/`+6` bonus.** Rejected: the correlation was already inside the joint, so the
  bonus counted it twice. The tax now lives in the price itself.
- **Buy or scrape real same-game prices.** Rejected: scarce credits and a sportsbook integration the product rules
  exclude. An assumed cut checked offline against the wagers members already log gets most of the honesty for free.
- **Show parlay combos in the fit strip at their standalone grade.** Rejected after review: a combo never scored
  against the open slip could still appear under "Best fits for this slip" while fighting the slip's script. The strip
  now carries single-leg fits only.

## Implementation notes

- The design did not say what happens to the Heavy SGP Tax pill once the penalty test was gone. It now fires when the
  estimated same-game cut reaches 15%, so a neutral two-leg SGP (13.5%) stays quiet while three-leg stacks and heavily
  correlated pairs flag.
- The design expected a same-game stack partner to outrank an equally priced cross-game leg in the fit strip. The
  assumed hold pins any same-game fit near the hold, so it never clears A. The strip keeps A fits literally and hides a
  same-game add that costs more than it adds; the partner ordering is covered by a board test instead of live ranking.
- The design's eval check said "median gap by same-game leg count" without defining the count. It buckets by the largest
  same-game group on the slip, since that is the group the assumed hold prices, and uses `1` as the cross-game control.
  Slips with a thin or ungraded leg are skipped rather than reporting an understated ticket price.
- The design asked reasons to name other legs and owners. A cross-game Lone wolf has no partner to name, so its line
  describes what it adds to the ticket.
- The tray already graded against every member's legs. The phase made that explicit with a comment and a whole-slip
  regression test rather than adding a second evaluation path.
- Limits a maintainer will hit: `LegGrade.Fit` is nil for one-leg slips and for thin legs, so any new slip surface must
  branch before reading it. Thin or fair-joint-less slips have no `Reach`, and the chip hides. A slip whose only graded
  leg is thin hides the fit strip entirely rather than guessing.
- Limit on the strip: the 24-candidate cap keeps the top standalone grades, so a slate dense with B-or-better legs in the
  slip's own game can crowd out cross-game fits that would have surfaced. The latency test bounds cost, not that mix.
- `CorrTaxPct` is now on both `SlipGrade` and `BuildDiagnostics`; the web still reads the diagnostics value.

## Follow-ups

- Calibrate `SGPHoldPerLeg`: run the ticket price check against a DB-backed dataset of real `wagers.odds` and retune the
  0.07 default from the median gap. `benchmark_dataset.json` carries no wager odds, so CI renders the check empty.
- Give the ticket price check a CI-visible fixture with logged wagers, so the new eval surface fails loudly if
  `EstTicketDec` regresses instead of silently rendering nothing.
- Decide whether parlay combos in the fit strip need a fit gate against the open slip, or should stay excluded while
  single-leg fits carry the strip.
- Decide how same-game stack suggestions reach users at all, since honest pricing keeps them below an A fit. Options are
  a separate rank, a lower bar for same-game adds, or leaving stacks out of the strip on purpose.
- Settle whether Reach should cap the slip letter below some hit chance, or stay purely a label beside it.
- Revisit the per-leg chance display on a slip. The drawer no longer bands a leg's own calibrated chance as slip Reach;
  if people want to see a leg's own odds of hitting, that needs a separate, clearly labeled element.
