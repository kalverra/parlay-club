---
id: adr-earned-price-tags
title: Earn the Good Price tag
type: decision
summary: A Price tag becomes a claim about evidence, so Good Price and Rip Off each need a measured reason and a guess can produce neither.
area: analyzer
touched:
    - GLOSSARY.md
    - cmd/eval
    - internal/analyzer
    - internal/board
    - internal/eval
    - internal/replay
    - internal/research
    - internal/web
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - glossary
    - slips
closed: "2026-12-31"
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

## Overview

A Price tag is now a claim about evidence. `Good Price` needs a positive measured row and a measured-only score of 88 or higher. `Rip Off` needs a material measured negative or two measured negatives. An estimated baseline hold no longer scores; it lives on the receipt as `hold_drag_est` with impact 0. Everything else is `Fair Price`, which says plainly when nothing was measured against the price.

```mermaid
flowchart LR
  subgraph Before["Before"]
    B1["Leg with a price"] --> B2["Rows: chalk, hold drag,<br/>key number, price vs. median"]
    B2 --> B3["Score = 90 + sum of rows,<br/>measured or guessed"]
    B3 -->|"88 or higher"| B4["Good Price<br/>(reached with no evidence at all)"]
    B3 -->|"85 to 87"| B5["Fair Price"]
    B3 -->|"84 or lower"| B6["Rip Off<br/>(a guessed hold is enough)"]
  end
```

```mermaid
flowchart LR
  subgraph After["After"]
    A1["Leg with a price"] --> A2["Measured rows"]
    A1 --> A3["hold_drag_est<br/>(guess, impact 0)"]
    A3 -. "receipt note only" .-> A7["Never moves score or tag"]
    A2 --> A4["Positive row"]
    A2 --> A5["Material negative,<br/>or two negatives"]
    A2 --> A6["Nothing measured<br/>either way"]
    A5 -->|"yes"| A8["Rip Off (earned)"]
    A4 -->|"yes and score 88+"| A9["Good Price (earned)"]
    A4 -->|"no"| A10["Fair Price"]
    A6 --> A10
  end
```

## Consequences

- **Easier:** the receipt, verdict, catalog, guide, and glossary all state one checkable rule, so copy and math no longer drift into "we guessed your hold, so it is a Rip Off" or "nothing measured, so it is a Good Price". `Catalog()` holds the `hold_drag_est` row and the evidence rule, and every surface reads the tag rather than a score.
- **Easier:** a leg with no market read is `Fair Price` with a plain note that no book had a two-way price, and an estimated hold is a note that says it is a guess. The app stops crying wolf on unpublished holds.
- **Harder:** `Good Price` is rare: 395 of 59,316 archived decided legs (0.67%). Highlights, Quick Picks, and the optimizer mostly fill from `Fair Price`, and the Signals `Good Price` tab shrinks with the tag. `Good Price` policy backtests still print, but some samples are in single digits (5-leg Longshot and 6-leg Safe both at 1).
- **Harder:** tags are not stored, so the Record Book replays settled slips and their tags move on the next read. Per-tag charts and member tag counts change for history without a migration.
- **Revisit:** Parlay letter bands collapse upward because the leg average rises without guessed-hold deductions: A rose from 32.2% to 65.2% of 8,750 synthetic slips (5,701 A, 3,015 B, 34 C, 0 D, 0 F). The bands now need their own change.
- **Revisit:** `Fair Price` ROI (−10.6%) is now worse than `Rip Off` (−6.7%) on the archive, because `Rip Off` skews to high-hit chalk favorites while estimated-hold high-vig legs sit in `Fair Price`. The tags are honest about evidence, not yet ordered by payout; worth a future look without tuning constants.
- **Revisit:** `eval.SnapshotVersion` is now `v4`, so any deploy or report check reading `eval/market-eval-v3/` must follow the new key.

## Alternatives considered

- **Move the cutpoints only** (for example `Good Price` at 90 or higher). Rejected: `Good Price` gets rarer (about 1.3% of archived legs) but still rests on no evidence, and its payout does not improve.
- **Drop the estimated hold only.** Rejected: it deflates `Rip Off`, but an unpriced leg with no rows still scores 90 and reads `Good Price`.
- **Add a fourth "no market read" tag.** Rejected: one more word to learn, and the receipt already carries the "no book has a two-way price on this one yet" row. `Fair Price` plus that note says the same thing with less to read.
- **Keep the score and tag, fix only the copy.** Rejected: copy cannot be honest about a tag that calls an unpriced leg good or a guessed hold a rip-off.
- **Require zero negative rows for `Good Price`.** Rejected: measured over the archive it leaves 55 legs, too empty to be a tag people see.
- **Set the material hold threshold at 7% rather than about 8%.** Rejected: on archived main lines with a market read, 7% makes 84% of them `Rip Off`, because measured holds cluster between 6.5% and 7.5%. Three hold points over the 5% line (roughly 8%) lands the archive mix near the design's expectation without tuning.
- **Loosen the tag when shelves thin.** Rejected: a shelf that stops filling is a shelf follow-up, not a reason to keep a tag that rests on a guess. In practice no shelf stopped filling and no policy row dropped to zero.

## Implementation notes

- The tag decision took the design's first branch, `Rip Off` before `Good Price`, with `holdPoints` reading materiality from the measured `hold_drag` row's own impact so the threshold and the row points cannot disagree. A zero-impact `hold_drag_est` keeps `Score == 90 + Σ Rows.Impact` true, and `Facts()` returns moving rows first, then informational rows, capped at three so a leg can show both `hold_drag_est` and `price_thin`.
- The one place the plan was wrong was the widened highlight pools. Balanced and longshot pools sorted by score alone, so an unmeasured `Fair Price` leg at 90 outranked an earned `Good Price` leg at 88 and took the first slot. `compareTaggedLegHighlights` now ranks by `priceTagRank` before score across the balanced, longshot, and fit paths; a test builds a real 88 `Good Price` leg beside score-90 `Fair Price` legs and pins the first slot in all three modes.
- The archive re-run matched the design baseline before the change and landed near the simulated expectation after: `Good Price` 395 legs (0.67%) at 50.4% hit and −4.0% ROI; `Fair Price` 48,845 (82.4%) at 42.5% hit and −10.6% ROI; `Rip Off` 10,076 (17.0%) at 70.8% hit and −6.7% ROI. No constants were tuned.
- Limits a maintainer will hit: `Good Price` depends on multiple books at the exact line, which archive coverage rarely provides, so the tag stays rare until market coverage improves (explicitly out of scope here). The catalog-driven `/docs/grading` section states the measured 88 score bar while the static guide and web handbook copy avoid scores and cutpoints; keep that split in mind when editing either. The concept doc `docs/concepts/analyzer.md` sits at its 340-line budget, so new analyzer prose needs room made elsewhere.

## Follow-ups

- **Retune the Parlay grade letter bands.** A 65.2% share of 8,750 synthetic slips (5,701 A, 3,015 B, 34 C, 0 D, 0 F) is too compressed at the top; propose a change that re-measures the leg-score distribution under the measured-only scoring and picks new band cutoffs while leaving leg rows untouched.
- **Examine why `Fair Price` ROI trails `Rip Off`.** Estimated-hold high-vig legs land in `Fair Price` while `Rip Off` is dominated by high-hit chalk; propose an investigation into whether the hold estimate or the evidence rule should say more about high-vig legs without reintroducing guess-driven tags.
- **Improve multi-book coverage per line.** `Good Price` needs three or more books at the exact line and beats the median by a point, which is 0.67% of archived legs; a change that widens book coverage would make the earned tag common enough for the Signals tab and board pools to rely on it.
