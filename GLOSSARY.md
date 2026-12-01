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

A pre-kickoff letter grade (`A` through `F` with `+`/`-` subdivisions and a two-word descriptor) for a slip or a leg. It
is the one grade each surface shows. A slip's grade scores price against the fair reference, script fit, how long a
shot it is, and unpriced risk (no priced-in context). A leg on a slip of two or more graded legs is graded in context,
so its letter is what it does for that ticket; on its own, the same leg is graded on its price and reach. Either way it
measures structural quality, not predictive edge over Vegas.

_Avoid:_ edge score, lock

## Hit chance

The chance a leg lands, shown as a whole-percent pill tinted by how often it hits: 65% or better, 45% to 65%, 25% to
45%, and below 25%. It uses the fair reference when one exists and the leg's own implied chance otherwise. The tint and
the one-line summary describe the shape of the bet and never judge the pick, so a long shot gets a cooler tint, not a
worse grade. On a slip the pill also says how much of the ticket's payout the leg carries.

_Avoid:_ win probability, odds of winning

## Value grade

A letter from `A` to `F`, with no plus or minus, for what a leg's price is worth against the market. It starts at 90
and moves on heavy chalk, hold above 5%, key-number hooks, and price against the median book. A fair price with
ordinary hold grades `A`; a heavy favorite grades `C` or worse. Win probability is not part of the score. The grade's
facts list the rows that moved it, and a leg with no price or an `OTHER` market gets no letter.

_Avoid:_ edge, +EV, edge score

## Construction linter

The Red, Yellow, and Green checks that look at how a slip's legs fit together. Red flags a real conflict, such as a favorite spread beside a game total Under. Yellow notes a crowded or book-restricted build, such as three legs in one game. Green marks legs that move together, such as a passing over beside a same-team receiving over. Findings name their legs and never block a pick, and every Green finding inside one game carries a note that books price the same-game payout down.

_Avoid:_ slip checker, conflict engine

## Parlay grade

A letter from `A` to `F`, with no plus or minus, for a whole slip. It starts from the average Value grade of the graded legs, then moves on bloat (a long build that pays little), a ticket hold above 25%, and each Red construction finding. Unpriced legs are counted and left out of the average; a slip with no priced legs gets no parlay grade. The letter never claims a win chance.

_Avoid:_ ticket edge, slip EV

## Sweat pacing

The shape of a slip's afternoon: its kickoffs grouped into Eastern-time windows from Thursday night through Monday night, a line counting the legs in each window, and a note for a long wait or an all-in-1-PM build. Pacing never moves a grade.

_Avoid:_ sweat score, kickoff score

## Grade breakdown

The rows that add up to a slip's or leg's one Build grade: Price efficiency, Script, Reach, and Cap. Each row carries
signed points and one plain-language line, and the rows sum exactly to the score. Price efficiency and Reach always
appear; Script and Cap appear only when they moved the score, and Cap absorbs every cap and clamp so the sum holds.
The grade drawer opens with these rows, and tapping one scrolls to its detail section.

_Avoid:_ pillar scores, price breakdown

## Price efficiency

The points a leg or slip earns for what it paid against the fair reference. The edge is rescaled onto one
doubling of the payout before it reads the price curve, so a 10× ticket and a 2× ticket with the same juice
earn the same score. A leg counts `D = clamp(log2(decimal), 1/8, 2)` doublings, a leg on a slip counts the
doublings in its payout lift, and a whole ticket sums its legs' doublings and shrinks the total by the same-game
payout cut. An even-money leg is the anchor: it scores exactly what its raw edge always scored.

_Avoid:_ +EV, edge score

## Reach

A slip's fair chance to hit, named in four bands: Realistic at 25% or better, Fun shot from 10% to 25%, Long shot from
2% to 10%, and Lottery ticket below 2%. Reach states the shot the ticket is taking and charges the grade for it: below
25%, every halving costs three points, floored at 15, so a long ticket cannot score A on price alone. A standalone leg
pays the same charge on its own chance. Reach never blocks a pick or changes the slip size limit.

_Avoid:_ odds of winning, win probability

## On pace

The Reach band a short slip would land in once every member fills their leg quota. It projects the calibrated joint hit
chance through the geometric mean of its graded legs' chances, so same-game correlation already in the slip carries
through; a one-leg slip projects from that leg alone. The chip reads "On pace: Lottery ticket · 0.5% at 6", and the
drawer carries the full line. It is a projection only: it never changes the grade or score, and it disappears once the
slip has its target number of legs or once it locks.

_Avoid:_ projected win, destiny

## Leg fit

A leg's grade on a slip of two or more graded legs. It uses the same components as every grade—price efficiency,
script, Reach, and cap—with price and Reach read from what the leg does for that ticket: the chance it hits given the
rest of the slip, times the payout it adds. The role, reasons, and ticket line are context around that one grade, not a
second score. A cross-game leg with no warnings on a Realistic ticket fits exactly like its own price, while
correlated, conflicting, chalk, or combo-restricted legs move from there. A thin leg has no fit.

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

A post-game 2x2 classification that pairs a settled slip's one pre-kickoff Parlay grade with its `Won` or `Lost`
result, so a good build that lost reads as variance instead of a bad pick: an `A`–`B` Parlay grade yields `Clean Hit`
or `Tough Beat`, and a `C`–`F` Parlay grade yields `Total Bailout` or `Book Donation`. The letter comes from replaying
the slip's pre-kickoff games and odds through the same review the slip showed before kickoff. Pushed, voided, pending,
and ungraded entries are left unclassified.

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
