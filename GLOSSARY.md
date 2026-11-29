---
id: glossary
title: Glossary
type: glossary
summary: The words this project uses, and the words to avoid.
tags: [glossary]
---

# Glossary

<!--
  One ## heading per term. The body is the definition, then an optional _Avoid:_ line. Add a term when you coin it;
  never reword or remove an existing term without a change that amends this doc. Terms must be unique ignoring case,
  and every term needs a definition.
-->

```markdown
## Run

One orchestrated execution of a change's TODO in its own worktree, from start to the final gate.

_Avoid:_ job, session
```

## Push subscription

One browser's Web Push endpoint and encryption keys, stored per device rather than per account. A person may have
several, and turning notifications off, signing out, or a `404` or `410` from the push service removes one.

_Avoid:_ push token

## Slip start

The earliest kickoff among a slip's eligible games, fixed even after it passes. A kickoff reminder is keyed to it, so a
moved kickoff or a later kickoff wave cannot send a second reminder. A slip's next deadline is different: it rolls
forward to the next kickoff still ahead.

_Avoid:_ first game, deadline

## Build grade

A pre-kickoff letter grade (`A` through `F` with `+`/`-` subdivisions and a two-word descriptor) for a slip or a leg. A
slip's grade scores price against the fair reference, script fit, and unpriced risk (no priced-in context). A leg's
grade depends on where it sits: on a slip of two or more graded legs it is that leg's fit with the slip, and on its own
it is its price. Either way it measures structural quality, not predictive edge over Vegas. On a slip, the build grade
can sit under a lower reach-capped shown letter; Process vs. Outcome reads the build grade, not the shown letter.

_Avoid:_ edge score, lock

## Price efficiency

The points a leg or slip earns for what it paid against the fair reference. The edge is rescaled onto one
doubling of the payout before it reads the price curve, so a 10× ticket and a 2× ticket with the same juice
earn the same score. A leg counts `D = clamp(log2(decimal), 1/8, 2)` doublings, a leg on a slip counts the
doublings in its payout lift, and a whole ticket sums its legs' doublings and shrinks the total by the same-game
payout cut. An even-money leg is the anchor: it scores exactly what its raw edge always scored.

_Avoid:_ +EV, edge score

## Reach

A slip's fair chance to hit, named in four bands: Realistic at 25% or better, Fun shot from 10% to 25%, Long shot from
2% to 10%, and Lottery ticket below 2%. Reach states the shot the ticket is taking, and a Long shot or Lottery ticket
now caps the letter the slip shows. It never blocks a pick or changes the slip size limit.

_Avoid:_ odds of winning, win probability

## Reach cap

The lower letter a slip displays when its Reach band is Long shot or Lottery ticket. A Long shot keeps the shown letter
at `B` or lower and a Lottery ticket at `C` or lower by squeezing the build score into that band. The build grade, score,
and price reading stay unchanged underneath, and the cap line names the hit chance that caused it.

_Avoid:_ penalty, downgrade

## On pace

The Reach band a short slip would land in once every member fills their leg quota. It projects the calibrated joint hit
chance through the geometric mean of its graded legs' chances, so same-game correlation already in the slip carries
through; a one-leg slip projects from that leg alone. The chip reads "On pace: Lottery ticket · 0.5% at 6", and the
drawer carries the full line. It is a projection only: it never changes the shown letter, score, or reach cap, and it
disappears once the slip has its target number of legs or once it locks.

_Avoid:_ projected win, destiny

## Leg fit

A leg's grade on a slip of two or more graded legs, from what the leg does for that ticket: the chance it hits given the
rest of the slip, times the payout it adds, scored on the same curve as a standalone price. A cross-game leg with no
warnings fits exactly like its own price, while correlated, conflicting, chalk, or combo-restricted legs move from
there. Fit is not the standalone grade; a thin leg has no fit.

_Avoid:_ leg score, pick grade

## Leg role

The display tag for what a graded leg does for its slip: Saboteur, Dead weight, Stack piece, Anchor, Hail Mary, or Lone
wolf. Roles are assigned first match from the leg's fit signals, roast the build rather than the person, and never
change a letter grade.

_Avoid:_ leg type, pick label

## Fair reference

The de-vigged market probability used to score a leg or slip, resolved in order from sharp books, multi-book consensus,
same-book two-way quotes, or a one-way hold estimate for anytime touchdowns. Legs with no reference receive no letter
grade.

_Avoid:_ model fair value, true probability

## Correlation tax

The payout shave a sportsbook takes on a same-game parlay relative to multiplying the legs' independent odds, expressed
as a percentage.

## Process vs. Outcome

A post-game 2x2 classification pairing price-based pre-kickoff process—a fair-priced build grade (`A`–`B`) versus a
steep-priced build grade (`C`–`F`)—with a settled `Won` or `Lost` result: `Clean Hit`, `Tough Beat`, `Total Bailout`, or
`Book Donation`. Pushed, voided, pending, and ungraded entries are left unclassified.

## Model lean

An independent probability from the prop distribution model (when a player has adequate stats and at least one game
played) or `nfelo` (for spreads and moneylines) shown alongside the market's fair reference. By default it is
explain-only; it shifts a leg's grade probability by a bounded amount only when that market's real-line gate passes.

_Avoid:_ edge, +EV

## Real-line gate

A per-market validation check bound to the current model artifact's hash. A market passes only when offline replay on
archived pre-kickoff lines meets the minimum sample size, improves log-loss skill and flat ROI, and evaluates weeks
strictly after the artifact's calibration weeks; missing, malformed, or hash-mismatched gates leave every market
explain-only.
