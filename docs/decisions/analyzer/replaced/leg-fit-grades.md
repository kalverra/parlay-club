---
id: adr-leg-fit-grades
title: Grade legs by how they fit the parlay
type: decision
summary: Grade each leg by what it does for the ticket it sits on, price same-game legs the way books actually price them, and show how likely the whole ticket is to hit next to its letter.
area: analyzer
touched:
    - GLOSSARY.md
    - cmd/eval
    - internal/analyzer
    - internal/board
    - internal/db
    - internal/eval
    - internal/parlay
    - internal/web
    - web/static
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - glossary
    - odds-math
    - slips
closed: "2026-11-29"
---

# Grade legs by how they fit the parlay

## Context

The app exists so friends can build a parlay together, have fun, and still make bets that are plausible and reasonable.
A leg's grade should answer the question people actually ask when they add a pick: "Is this good for *our* ticket?"
Today it answers a different question: "Is this one leg fairly priced on its own?"

Running ordinary slips through the active engine (`EngineV2`) shows six problems.

| Slip                                          | Leg letters | Slip grade         | Hit chance  | Book cut |
| --------------------------------------------- | ----------- | ------------------ | ----------- | -------- |
| 2 × -110 spreads, separate games              | B, B        | B 77 · Solid Build | 25%         | 9%       |
| 8 × -110 spreads, separate games              | B × 8       | B 77 · Solid Build | 0.4%        | 31%      |
| -455 favorite at fair price, alone            | A           | A 86 · Tight Build | 82%         | 0%       |
| Team -3 + same team ML (books won't combine)  | B, A        | A 98 · Clean Build | 50%         | 0%       |
| Allen pass O + Shakir rec O + game Over (SGP) | A, A, B     | A 98 · Clean Build | 21%         | 0%       |
| Allen pass O + game Under (SGP)               | A, B        | C 61 · Self-Sabotage | 21%       | 22%      |

**1. A leg's letter ignores the slip.** A leg's score is its price against the fair line, plus caps for unpriced risk.
The leg's Script Fit meter reads only that leg's own spread and total, and never moves the letter. So a leg carries the
same letter on the board, in the tray, and on every slip. In the last row, Allen's over keeps its A while it fights the
Under and drags the ticket to C. Nothing on the leg tells the group which pick is the problem.

**2. Same-game parlays are priced as if books multiply leg odds. They don't.** The ticket price is the product of each
leg's odds. Books price correlation into same-game parlays, so the real payout on a correlated stack is shorter. The
engine sees the full correlation lift as free value, then adds a +4 to +6 stack bonus on top. A plain shootout stack
grades A 98 with a 0% book cut. Team -3 plus the same team's moneyline also grades A 98 "Clean Build" right next to a
Danger warning that DraftKings and FanDuel won't take that combo. Cleanest Builds generates same-game combos through
this path, so the app recommends these tickets first.

**3. The slip grade adds little the leg letters don't already say.** Across separate games the slip score is the
geometric mean of the leg prices. An eight-leg ticket at -110 grades the same "Solid Build" as a two-leg ticket, though
it hits about 0.4% of the time and the book keeps 31%. Hit chance is display-only. A typical slip is four friends × two
legs, so most real tickets land in this zone.

**4. A fair price is not the same as a useful leg.** A -455 favorite at fair price grades A "Tight Build". The chalk
warning on the same leg says it "only bumps the payout 1.22× but still busts the slip about 18% of the time." The grade
and the heads-up disagree.

**5. Warnings and grades run on separate tracks.** Book-ineligible combos (Danger) and chalk (Warn) never touch a
letter. People see a green-ish A and an amber warning about the same pick.

**6. Letters bunch around the book's vig.** Every standard -110 leg grades B 77. Most letter movement comes from how
much hold the book charges, which friends control only by shopping lines. The letter mostly grades the sportsbook, not
the choices the group made.

```mermaid
flowchart LR
  Leg["Leg price vs. fair"] --> LegLetter["Leg letter (same on every slip)"]
  LegScript["Leg's own spread/total"] -.->|"display only"| LegLetter
  Product["Ticket price = product of leg odds"] --> SlipPrice["Slip price score"]
  Copula["Copula correlation"] --> SlipPrice
  Copula -->|"+4 to +6 bonus again"| SlipLetter["Slip letter"]
  SlipPrice --> SlipLetter
  Hit["Ticket hit chance"] -.->|"display only"| SlipLetter
  Warn["Warnings: ineligible combo, chalk"] -.->|"no effect"| SlipLetter
  SlipLetter --> Highlights["Cleanest Builds"]
```

## Goals and non-goals

The season is underway and every slip, tray, and highlight shows these letters. The last change made the letter honest
about price. This one makes it useful for building a ticket together.

**Goals:**

- **A leg's grade on a slip says how it fits that slip.** It rests on what the leg does to the ticket: whether it helps
  or fights the other legs' game script, how much payout it adds for the hit chance it costs, whether it duplicates
  another leg or makes a combo books won't take, and its price. The same pick can grade differently on two slips, and
  the grade names why in a sentence a friend would say ("Pairs with Mike's Allen over: if it's a shootout, both hit").
- **Each leg gets a friendly role.** A short tag says what the leg is doing for the ticket, such as Anchor, Stack piece,
  Payout kicker, or Lone wolf. Roles describe; they never blame the friend who picked it.
- **Same-game legs are priced the way books price them.** The engine never assumes a same-game ticket pays the product
  of its leg odds. Correlation shows up as script fit (the story the legs tell together), not as free value.
- **Show how likely the ticket is to hit, every time.** Every slip grade carries a plain reach label from realistic to
  lottery, with the hit chance as a percentage, so a group sees what its slip size and picks add up to before anyone
  places a bet.
- **Warnings and grades agree.** A heads-up that a combo won't book, a leg duplicates another, or a leg is near-dead
  weight also shows in that leg's fit, so the letter and the warning never contradict.
- **Cleanest Builds suggests the best fits for this slip.** With a slip open, highlights rank board legs by how they
  would fit the legs already on it.
- **On the board with no slip, legs keep a plain price grade.** Browsing without a slip still shows whether a pick is
  fairly priced.

**Non-goals:**

- Blocking any pick, or capping slip size. Every leg stays allowed; reach and fit are advice.
- Telling people to bet fewer legs. The group sets slip size; the app shows what it means and stays friendly.
- New API calls, a sportsbook same-game-parlay price feed, or LLM calls. Everything stays plain Go over cached data.
- Retraining the prop model, changing fair reference resolution, or loosening the real-line gate.
- Persisting grades in SQLite.
- Ranking or scoring friends against each other on fit. The Record Book stays about results.

## Decision

Grade each leg by what it does for the ticket it sits on, price same-game legs the way books actually price them, and
show how likely the whole ticket is to hit next to its letter.

### Before

```mermaid
flowchart LR
  Price["Leg price vs. fair"] --> LegLetter["Leg letter"]
  Product["Product of leg odds"] --> SlipLetter["Slip letter"]
  Copula["Copula"] -->|"value + bonus"| SlipLetter
  Warn["Warnings"] --> UI["Glance card / drawer"]
  LegLetter --> UI
  SlipLetter --> UI
  LegLetter --> HL["Cleanest Builds (best price on board)"]
```

### After

```mermaid
flowchart LR
  Price["Leg price vs. fair"] --> Fit["Leg fit on this slip"]:::new
  Others["Other legs on the slip"]:::new --> Fit
  Copula["Copula"] -->|"script fit only"| Fit
  SGP["Same-game price with book's correlation cut"]:::new --> SlipLetter["Slip letter"]
  Warn["Warnings: ineligible, duplicate, chalk"] --> Fit
  Fit --> Role["Role tag: Anchor, Stack piece, Payout kicker, Lone wolf"]:::new
  Fit --> SlipLetter
  Reach["Reach: realistic → lottery, hit %"]:::new --> UI["Glance card / drawer"]
  Fit --> UI
  Role --> UI
  SlipLetter --> UI
  Fit --> HL["Cleanest Builds (best fits for this slip)"]
  classDef new stroke-width:3px,stroke-dasharray:4 2
```

A leg's fit comes from comparing the ticket with and without that leg: what it adds to payout, what it costs in hit
chance, how it moves script fit, and whether it trips a combo or duplicate rule. That one comparison explains every case
in the table above. The -455 favorite adds 1.22× for an 18% bust risk. The moneyline duplicates the spread. Allen's over
fights the Under. Same-game tickets use the correlated fair chance with an assumed book cut, so a stack earns credit for
telling a coherent story, not for a payout books don't offer.

This beats the obvious alternatives. Adding a leg-count penalty back to the letter would punish the app's whole point
and still say nothing about which leg fits. Keeping per-leg price grades and adding more warnings leaves the letter and
the heads-up fighting. Buying or scraping real same-game prices would spend scarce credits and add an integration the
product rules rule out; an assumed cut, checked offline against the ticket prices members already log as wagers, gets
most of the honesty for free.

Reach sits next to the letter rather than inside it. The letter grades how well the ticket is built; reach says how long
the shot is. A well-built eight-leg lottery ticket is a fine thing to have fun with, and the label says so plainly ("B ·
Lottery ticket, 0.4% to hit"). Whether reach should also cap the letter past some point is the main open question for
the design.

- **Complexity: high.** The leave-one-out fit has to stay consistent across the slip panel, tray, highlights, and evals,
  the same-game pricing change touches the subtle copula and SGP-tax invariants, and an easy surface fix (relabeling the
  leg letter) would leave the old price-only math in place.
- **Risk: medium.** Every grade surface changes and copy tone is only partly tested, but no persistent state changes,
  grading stays pure Go with strong table-test coverage, and the cases above become direct regression tests.

The glossary's **Build grade** entry is amended because a leg's grade on a slip now measures fit with that slip rather
than standalone price. The change coins **Leg fit**, **Leg role**, and **Reach**.

### Open questions for the design

- Should reach cap the slip letter below some hit chance (for example, under 0.2%), or stay a separate label only?
- What assumed same-game book cut to start with, and whether logged wager odds are enough to check it.
- How much a friend's own legs vs. the whole slip should drive the tray's fit preview while they're still picking.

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
- **Easier:** Slip price and leg fit come from the same per-game groups, so the ticket's price and the reasons a leg
  does or does not fit cannot drift apart. A change to one shows up in the other.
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
- **Revisit:** Reach stayed a label rather than a cap. A slip can still grade well and hit 0.4%; whether that should
  ever lower the letter is open.
- **Revisit:** The role chip is neutral-toned for every role, including Odd one out, to avoid pointing at a friend. If
  the manual review wants more signal, that is a styling decision, not a math one.
- **Revisit:** Historical slip bands and Process vs. Outcome labels shift, because grades are not persisted and past
  slips now price same-game legs honestly. That is expected drift, not a bug.

## Alternatives considered

- **Make `LegGrade.Letter` mean fit.** Rejected: board rows, eval leg bands, and Process vs. Outcome all read that field
  and mean price. One field with two meanings would mix price and fit calibration in the evals and silently change every
  existing screen.
- **Blend price, script, and payout into a weighted fit score.** Rejected: the weights would be tuning knobs with no
  ground truth. The marginal-EV form uses one existing curve and reduces to the standalone price on independent legs,
  which is a property a test can hold.
- **Shapley-style attribution across leg subsets.** Rejected: exponential in legs and no more explanatory than
  leave-one-out for a single pick.
- **Let Reach cap the slip letter.** Rejected: that reintroduces a leg-count penalty, which `adr-market-grounded-grades`
  removed on purpose. Reach states the shot; the letter grades the build.
- **Keep the SGP tax test and the `+4`/`+6` bonus.** Rejected: the correlation was already inside the joint, so the
  bonus counted it twice. The tax now lives in the price itself.
- **Buy or scrape real same-game prices.** Rejected: scarce credits and a sportsbook integration the product rules
  exclude. An assumed cut checked offline against the wagers members already log gets most of the honesty for free.
- **Show parlay combos in the fit strip at their standalone grade.** Rejected after review: a combo never scored against
  the open slip could still appear under "Best fits for this slip" while fighting the slip's script. The strip now
  carries single-leg fits only.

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
- Limit on the strip: the 24-candidate cap keeps the top standalone grades, so a slate dense with B-or-better legs in
  the slip's own game can crowd out cross-game fits that would have surfaced. The latency test bounds cost, not that
  mix.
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
