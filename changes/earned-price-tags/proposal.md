---
slug: earned-price-tags
status: implementing
created: "2026-12-31"
summary: A Price tag becomes a claim about evidence, so Good Price and Rip Off each need a measured reason and a guess can produce neither.
accepted_by:
    - adam
accepted_at: "2026-12-31T16:02:10Z"
area: analyzer
amends:
    - glossary
complexity: medium
risk: medium
---

# Earn the Good Price tag

## Context

A leg with a price, a known market, and a known game gets one Price tag: `Good Price`, `Fair Price`, or `Rip Off`. The
score starts at 90 and moves on four rows: heavy chalk tax, hold drag, key-number hook, and price against the median
book. The tag comes from two cutpoints: 88 or higher is `Good Price`, 85 to 87 is `Fair Price`, and 84 or lower is
`Rip Off`.

Measured over the archived 2026 season (weeks 7–17, 103 final games, 59,316 settled legs carrying a tag), the tag is a
hold thermometer rather than a read on the price:

- Hold drag moves the score on 98.6% of legs. Price against the market moves it on about 1%, because 87.9% of archived
  legs had fewer than three books at that line.
- So `Good Price` mostly means "hold at or under about 6.5%, no heavy chalk, and nothing else to say". 85% of
  `Good Price` legs sit at exactly 88, which is 90 minus two points for a single point of hold over the 5% line.
- A leg with no rows at all scores 90 and is `Good Price`. 707 legs sit there, and they paid −6.4% per leg, worse than
  the 88s at −4.4%.
- `Rip Off` is 61.7% of legs, and most of it comes from estimated baseline holds (8% for yardage, 9% for touchdown and
  kicking markets, 12% for anytime touchdown) applied when no book quoted both sides. 56% of legs carry an estimated
  hold row. Every anytime touchdown leg is a `Rip Off` by estimate.

That misleads in both directions. A leg only one book has priced is called `Good Price`. A leg whose hold we guessed is
called `Rip Off`. On the legs people actually pick, the tags do not even order by what the legs paid. Per leg on main
lines: `Good Price` −10.1%, `Fair Price` −6.8%, `Rip Off` −12.7%. On yardage main lines, `Rip Off` (−4.0%) paid better
than `Good Price` (−8.1%).

The archive's mix is 8.8% / 29.5% / 61.7%, not the roughly even split seen on the board. The live board could not be
measured here, because the prod clone and the sandbox database are both behind the current schema.

The app believes a good price means losing more slowly, not free money. A tag that says `Good Price` when we know
nothing is not honest, and a tag that says `Rip Off` on a guess is not a sharp friend's heads-up.

## Goals and non-goals

**Why now:** every board, tray, receipt, Signal tab, and Record Book chart reads this tag, so a loose definition is
repeated everywhere. The archive measurement shows the current definition cannot tell a good price from an unpriced one.

**Goals:**

- `Good Price` must be earned. It needs a measured reason the price is good: the leg beats the median book's implied
  chance by a point or more with three or more books at the line, or it sits on the good side of a key number. A leg
  with nothing to say is never `Good Price`.
- `Rip Off` must be earned. It needs a material measured reason the price is bad: heavy chalk, a measured hold over the
  line, paying the median book by two points or more, or two smaller measured negatives stacked.
- An estimated hold stops moving the score and the tag. It stays on the receipt as a plain note that says the number is
  a guess.
- A leg with no market read at all is `Fair Price`, and its receipt says plainly that no book has a two-way price on it
  yet. Fair then means "nothing measured against this price", not "we checked and it is fine".
- Verdicts, receipts, the grading guide, the glossary, the Signals `Good Price` tab, and the Record Book read the new
  rule. Every tag still sits beside its Hit chance, and no pick is ever blocked.
- The archive is measured again after the change, and the new mix and per-tag payout are written down. The design picks
  the materiality thresholds from that measurement, because the threshold decides the whole mix: on main lines with a
  market read, calling a measured hold of 7% or more a `Rip Off` makes 84% of them `Rip Off`, and calling 8% or more
  makes 1.4% of them `Rip Off`.

**Non-goals:**

- No fourth tag, and no tag is removed. Three tags stay.
- No change to Hit chance, the fair reference, expected value, sweat pacing, or the construction linter.
- No change to which legs get a tag: a price, a known market, and a known game, as today.
- No retuning of the Parlay grade letter bands in this change. The ticket grade averages leg scores, so it moves with
  this change; the design re-measures the letter mix and says whether a follow-up change is needed.
- No work on archive coverage or on getting more books per line, which is why positive evidence is rare today.
- No change to how Price tag badges open their explainer. That is the in-flight `price-tag-badge-explainer` change.

**Philosophy check:** this makes the price read more honest without nudging anyone to bet more. It adds no price, stake,
or suggestion, keeps every pick allowed, and keeps the tag beside its chance. It answers "what does Good Price mean?"
with something a person can check, and it stops `Rip Off` from crying wolf on a guess.

## Decision

A Price tag becomes a claim about evidence: `Good Price` needs a measured reason the price is good, `Rip Off` needs a
material measured reason it is bad, and a leg with nothing measured is `Fair Price`.

### Before

```mermaid
flowchart LR
  LEG["Leg with a price"] --> ROWS["Rows: chalk, hold drag,<br/>key number, price vs. median"]
  ROWS --> SCORE["Score = 90 + sum of rows"]
  SCORE -->|"88 or higher"| GOOD["Good Price<br/>(reached with no evidence at all)"]
  SCORE -->|"85 to 87"| FAIR["Fair Price"]
  SCORE -->|"84 or lower"| RIP["Rip Off<br/>(a guessed hold is enough)"]
```

### After

```mermaid
flowchart LR
  LEG["Leg with a price"] --> REAL["Measured rows"]
  LEG --> EST["Estimated hold (a guess)"]
  EST --> NOTE["Receipt note only;<br/>never moves the tag"]
  REAL --> POS["Positive evidence:<br/>beats the median book,<br/>or the good side of a key"]
  REAL --> NEG["Material negative:<br/>heavy chalk, measured hold<br/>over the line, paying the median"]
  REAL --> NONE["Nothing measured either way"]
  POS -->|"no material negative"| GOOD["Good Price (earned)"]
  NEG --> RIP["Rip Off (earned)"]
  NONE --> FAIR["Fair Price"]
```

This beats the obvious alternatives:

- **Move the cutpoints only**, for example `Good Price` at 90 or higher. Rejected: `Good Price` gets rarer (1.3% of
  archived legs) but still rests on nothing, and its payout does not improve.
- **Drop the estimated hold only.** Rejected: it deflates `Rip Off`, but a leg with no rows still scores 90 and is
  `Good Price`.
- **Add a fourth "no market read" tag.** Rejected: it is one more word to learn, and the receipt already carries the "no
  book has a two-way price on this one yet" row. Fair plus that note says the same thing with less to read.
- **Keep the score and tag as they are, and only fix the copy.** Rejected: the copy cannot be honest about a tag that
  calls an unpriced leg good.

`complexity: medium` because the tag decision stops being a pure cutpoint on one score. It now reads which rows fired
and whether the hold was measured, and every verdict, receipt, Signal tab, Record Book read, and eval policy that keys
off `Good Price` or `Rip Off` has to move with it.

`risk: medium` because the tags reach every surface and the Record Book replays settled slips through the same rules, so
history changes with them. Unit tests cover the analyzer and the copy, but the payout effect of a threshold is only
visible in the offline archive run, so the design has to measure before and after.

The glossary's `Price tag` entry defines the tag by its score and cutpoints, so this change rewrites that entry. The
`Signal` entry defines the `Good Price` tab by the same score and moves with it.
