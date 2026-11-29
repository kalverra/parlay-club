---
slug: one-parlay-grade
status: implementing
created: "2026-11-29"
summary: Grade every leg and slip with one letter built from price efficiency, reach, script, and risk, and show each component's points when someone taps the grade.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-29T13:25:24Z"
area: analyzer
amends:
    - glossary
complexity: high
risk: medium
---

# One grade for how a leg and a slip fit the parlay

## Context

A grade should answer one question: how good is this for a parlay that hits often enough and pays enough? Today three
separate numbers each answer part of it, and they disagree.

```mermaid
flowchart LR
  LEGS[legs and odds] --> BUILD["build grade<br/>EV, leg count divided out"]
  LEGS --> REACH[Reach band]
  LEGS --> FIT["leg fit<br/>raw EV + chalk cap at 84"]
  BUILD --> CAP["reach cap<br/>squeeze at 10% / 2%"]
  REACH --> CAP
  CAP --> PILL[slip pill]
  BUILD --> RB[Record Book, Process vs. Outcome]
  FIT --> LEGPILL[leg pill]
  LEGS --> SOLO["standalone leg grade<br/>no chalk effect"] --> BOARD[board highlights]
```

**Price ignores how much payout a leg buys.** The build grade takes the Nth root of ticket EV, and leg fit uses raw EV.
A −300 leg and a +150 leg at the same −2.2% EV both score B 82. But the −300 leg burns about three times as much juice
per doubling of the payout. Eight −300 legs make a 10× ticket with about a 16% book cut. Two or three +150 legs make the
same payout with about 5%. Both tickets grade B 82.

**The chalk penalty aims at the wrong legs.** Fit caps chalk (−230 or shorter) at 84, which is about −1% EV on the price
curve. Chalk priced worse than that already scores below 84, so the cap only lowers well-priced chalk: the sharp-book
bargain worth having. It is also a cliff: −229 gets nothing.

**The layers contradict each other.** Groups fix the leg count up front, so every slot gets filled. Swapping a +150 for
a −300 drops that leg's fit to a capped B, while raising the ticket's Reach and possibly the slip's shown letter. One
layer says chalk is bad and another rewards it, and nothing weighs the two.

**Two letters confuse people.** `adr-parlay-aware-grades` kept a price-only build grade for the Record Book and Process
vs. Outcome and put a reach-capped letter on the pill. The result: a slip shows C before kickoff and A after it loses.
The 10% and 2% cap edges are cliffs that flip letters when a line moves. A leg shows an A on the board and a B once it
lands on a slip.

## Goals and non-goals

**Goals:**

- **One letter per leg and per slip.** The pill, the drawer, highlights, the Record Book, and Process vs. Outcome all
  read the same grade.
- **The grade weighs chance and payout together.** Price is judged per unit of payout bought, and hit chance is a scored
  component, so the grade itself decides when a favorite is worth its slot.
- **Tapping the grade shows its parts.** Each component shows its points, and the points add up to the score. Someone
  can see "Price efficiency 79, Reach −6, Script +3, no caps = 76 B" and know what to change.
- **No cliffs.** Chalk and long shots move the score smoothly. No threshold flips a letter on a one-cent line move.
- **Concrete outcomes on fixtures:**
  - The eight −300 ticket grades below the two +150 ticket.
  - A sharp-priced −300 (+1% EV against fair) can still earn an A as a leg.
  - The Week 12 six-leg ticket at 4.8% no longer shows an A.
  - Two lottery tickets that are built differently still get different scores.
- **Never a block.** Every pick stays allowed. The chalk heads-up stays as advice and stops being a grading rule.

**Non-goals:**

- Changing the fair reference, the copula, the same-game payout estimate, or the warning rules.
- Changing the Reach band names or the On pace projection. On pace still never moves a grade.
- Changing the roast tone or the role tags beyond what the new components need.
- Persisting grade snapshots or adding hysteresis.
- Capping slip size or telling anyone to bet fewer legs.

## Decision

Replace the build grade, reach cap, and separate fit with one score made of four components that add up. Every surface
shows that one letter, and the drawer opens to the breakdown.

### Before

```mermaid
flowchart LR
  PRICE["price: EV, Nth root"] --> BUILD[build grade]
  SCRIPT[script credit] --> BUILD
  RISK[risk caps] --> BUILD
  BUILD --> CAP[reach cap squeeze]
  JOINT[hit chance] --> CAP
  CAP --> PILL[slip pill]
  BUILD --> RB[Record Book, Process vs. Outcome]
  FITEV[raw EV] --> FIT[leg fit]
  CHALK[chalk cap 84] --> FIT
  FIT --> LEGPILL[leg pill]
```

### After

```mermaid
flowchart LR
  EFF["price efficiency:<br/>EV per doubling of payout"]:::new --> GRADE[one grade]
  REACHP["reach: points from hit chance"]:::new --> GRADE
  SCRIPT[script credit or conflict] --> GRADE
  RISK[risk caps] --> GRADE
  GRADE --> PILL[slip and leg pills]
  GRADE --> BREAK["tap: breakdown rows<br/>that sum to the score"]:::new
  GRADE --> RB[Record Book, Process vs. Outcome]
  EFF --> EVALS[eval price calibration]
  classDef new stroke-width:3px,stroke-dasharray:4 2
```

**Price efficiency.** Score EV scaled to a standard payout step: how much the leg or ticket costs per doubling of its
payout, run through the existing price curve. A cheap long shot and a fair coin flip stay near where they are now. Chalk
at the same EV drops, because it pays so little for the juice it carries. Chalk priced better than fair rises. The slip
does the same over its whole ticket payout instead of dividing by leg count. This replaces both the Nth root and the
chalk cap.

**Reach.** Hit chance becomes a component with smooth points: zero for a Realistic ticket, growing more negative as the
chance falls. It replaces the 10% and 2% squeeze. With a fixed leg count, this is the force that rewards a favorite, and
price efficiency is the force that charges for it. Each slot's best pick is where the two balance, and the breakdown
shows both.

**Legs use the same components.** On a slip, a leg's grade is the four components measured for that leg: its price
efficiency, what it costs the ticket's reach points, its own script pairs, and its own risk caps. Off a slip (board
highlights, research, one-leg slips), the same components run against the leg alone. The board and the slip then agree
unless the slip's other legs actually change something, such as correlation.

**The breakdown is the drawer.** Tapping a grade opens rows for each component, each with its points and one
plain-language line, plus any cap that bound. The existing ticket line ("Adds 1.10× to a 22.9× ticket…") moves into the
price efficiency and reach rows.

**Price readers.** The Record Book and Process vs. Outcome read the one grade. A clean-hit A now means a good parlay
build, not just a fair price. Evals keep calibrating the price efficiency component on its own, and they add a check
that higher grades do not trail lower ones on realized return.

**Why this way.** A single additive score makes the trade between chance and payout explicit, instead of splitting it
across layers that contradict each other. Pricing by payout bought fixes chalk at the root, where a smarter cap would
only move the cliff. Additive points beat a multiplicative blend, because a breakdown that sums is the only kind people
can read at a glance.

**This reverses three rules on purpose.** `adr-market-grounded-grades` said leg count never moves the letter. Through
Reach, it now does. `adr-parlay-aware-grades` kept two letters, and this change folds them back into one.
`adr-leg-fit-grades` made a cross-game fit equal its standalone price, and now both run on efficiency.

**Alternatives considered:**

- **Keep two letters and fix the chalk cap.** Rejected: the contradiction between fit and the reach cap stays, and so
  does the C-before, A-after Record Book.
- **Scale the chalk cap by price.** Rejected: it patches one symptom while the price curve still ignores payout bought.
- **Multiply chance and EV into one number.** Rejected: it can't be broken into rows that add up, and EV already is
  chance times payout.
- **Penalize leg count directly.** Rejected: it punishes the anchors a fixed-size ticket needs. Reach measures the shot,
  not the count.

**Complexity: high.** A worker has to redefine a grade that analyzer, board highlights, web views, evals, and the Record
Book all read. They also have to tune two interacting components so the fixture outcomes hold, and keep the breakdown
summing exactly through caps. A surface fix leaves silent meaning drift in any reader it misses.

**Risk: medium.** Nothing is persisted and every grade is recomputed on render, so a mistake is a wrong letter, not lost
data. But almost every displayed letter changes, the drawer is UI that template tests cover only partly, and eval gates
will need new baselines.

**Glossary.** Build grade becomes the one grade and Process vs. Outcome now reads it. Reach cap is removed, and Leg fit
is redefined as a leg's grade on a slip from the same components. The change coins **Price efficiency** and
**Grade breakdown**.
