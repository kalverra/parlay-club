---
id: adr-chances-beside-odds
title: Show the chance beside every price
type: decision
summary: Show the Hit chance beside every price, taken only from the analyzer's existing fair reference and drawn by one shared display.
area: board-and-research
touched:
    - ARCHITECTURE.md
    - internal/analyzer
    - internal/board
    - internal/progress
    - internal/record
    - internal/replay
    - internal/research
    - internal/slips
    - internal/web
    - web/templates
related:
    - analyzer
    - architecture
    - export
    - odds-math
    - pick-em
    - record-book
    - routes
    - slips
closed: "2026-12-29"
---

# Show the chance beside every price

## Context

American odds hide the chance. Most of our users can't turn `+264` into 27% in their heads, and a trial with Ohio's
gambling regulator suggests it matters: bettors shown only American odds
[gave a parlay with a 4% chance a 53% chance](https://behaviouraledge.substack.com/p/the-odds-are-against-you), and
adding the percentage led to fewer risky picks. We have only read a summary of that trial, not the full report.

The pick board, tray, and research pages already show the chance. These screens still show a price without one:

| Where | What shows today |
| --- | --- |
| Build: best fits, combo legs, and game scripts | `+145`, right beside the add button |
| Build dock title | combined odds and a grade |
| Pick-Em: turning winners into a parlay | a moneyline per team |
| Locked slip and Versus leg rows | odds and a result |
| Record Book legs, highlights, and worst beats | odds and a result |
| Record Book average leg odds | an average price |
| Weekly recap, home cards, bet sheet, and sportsbook export | a price or combined odds |

Build and Pick-Em hurt most, because people are choosing bets there.

The chances we do show don't always agree. One place in the analyzer already removes the book's cut from a price, and
slips, the board, live, Versus, and the Record Book use it. A few spots work around it: the bet page removes the cut a
second way, and the swap sheet compares a new pick's raw chance with the old picks' fair ones, so swaps look better than
they are.

## Goals and non-goals

**Why now:** [PHILOSOPHY.md](../../../PHILOSOPHY.md) now says every price shows its chance, and the app does not do that
yet.

**Goals:**

- Every price a person can see has a percentage beside it, visible without a tap.
- Every chance reads as a percent, never "x in y".
- Screens where people choose bets come first, then slips, then history.
- One place turns a price into a chance. Every screen asks it, none repeats its math, and a leg reads the same
  everywhere.
- When no fair reference exists, the chance says `implied`.
- Rows still fit on one line at phone width.

**Non-goals:**

- Putting pre-game chances next to live ones. Live legs keep showing only their live chance, so two numbers never
  compete.
- Showing what the book keeps on each added leg. That is a separate change.
- Changing the analyzer's method for removing the book's cut. Screens that did their own math will change to match it.
- Removing American odds or adding an odds format setting.

## Decision

Show the Hit chance beside every price, taken only from the analyzer's existing fair reference and drawn by one shared
display.

**Before:**

```mermaid
flowchart LR
  PRICE["leg price"] --> BOARD["pick board, tray, research: odds and %"]
  PRICE --> BUILD["Build and Pick-Em parlay: odds only"]
  PRICE --> SLIP["locked and Versus rows: odds only"]
  PRICE --> REC["Record Book: odds only"]
```

**After:**

```mermaid
flowchart LR
  PRICE["leg price"] --> SEAM["analyzer fair reference: the only source"]
  SEAM --> SHARED["NEW: shared price and chance display"]
  SHARED --> BOARD["pick board, tray, research"]
  SHARED --> BUILD["Build and Pick-Em parlay"]
  SHARED --> SLIP["locked and Versus rows"]
  SHARED --> REC["Record Book"]
```

Adding a percentage to each screen separately was the quick alternative. It is how these gaps appeared, and the next new
screen would open another. A shared display also gives tests one thing to check.

An odds format setting was ruled out because people rarely change defaults, so most would still see only American odds.

Complexity is medium because several packages stop doing their own math and must keep the analyzer's rules. Risk is
medium because numbers on the bet page and swap sheet will change, and a person should look at the tightest rows on a
phone.

## Overview

Every visible price now carries a chance beside it, drawn from the analyzer's single fair-reference seam through one
shared partial. Prices that are only stored prices (average odds, recap, book rows) show a break-even chance labeled
`implied`; live legs keep only their live Before/Now pair.

### Before

```mermaid
flowchart LR
  PRICE["odds and prices"] --> BARE["formatOdds alone"]
  BARE --> NONE["bare prices on Build, Pick-Em, slips, Record Book, recap"]
  PRICE --> DUP["betDevigEdge: second de-vig"] --> EDGE["bet page edge"]
  PRICE --> RAW["parlay.ImpliedProb in views"] --> MIX["X% implied labels and raw swap odds"]
  PRICE --> SEAM["ResolveFairRef + HitChance"] --> SOME["slips, board, live, Versus, replay only"]
```

### After

```mermaid
flowchart LR
  ODDS["odds rows"] --> SEAM["analyzer: ResolveFairRef + HitChance<br/>the only source"]
  REPLAY["replayed HitChanceProb + NoVig"] --> SEAM
  SEAM --> PC["NEW: price-chance partial"]
  SEAM --> COMB["CombineHitChances"]
  SEAM --> RES["FairProbResolver.HitChance"]
  SEAM --> FRESH["HitChanceFromPrice"]
  PC --> ALL["every template with a price"]
  COMB --> ALL
  RES --> ALL
  FRESH --> ALL
  GUARD["NEW: analyzer and template guard tests"] -.-> SEAM
  GUARD -.-> ALL
```

## Consequences

- **Easier:** Adding a chance to a new price means passing a `PriceChanceView` to the shared partial. A leg shows the
  same fair chance on the board, Build, slips, live, Versus, test, research, and Record Book, and guards catch a bare
  template price or a new de-vig/implied-probability call outside the approved places.
- **Easier:** Bet page edges and pick-swap previews now agree with the rest of the app because both use the analyzer's
  `HitChance` instead of a second de-vig or a raw candidate price.
- **Easier:** Settled Record Book prices keep their fair chance after a week's odds are pruned by replaying cached
  `HitChanceProb`, falling back to a labeled implied chance only when the cache is cold.
- **Harder:** A new price surface must use `PriceChanceView` or add a reasoned allowlist entry. A single book's
  break-even chance must go through `analyzer.HitChanceFromPrice`; `internal/web` has no raw implied-probability
  exceptions left.
- **Harder:** Rows that already render a review chance pill use `HideChance` or `withoutChance`, and each such use needs
  a reasoned entry in the template guard.
- **Revisit:** Versus history in practice always shows stored-price `implied` chances because replay excludes Versus
  slips, even though the carry path exists and is tested.

## Alternatives considered

- **Add a percentage to each screen separately.** Rejected because that approach produced the gaps in the first place,
  and the next new screen would open another. The shared partial and guards give one display and one place for tests to
  check.
- **Add an odds format setting.** Rejected because people rarely change defaults, so most users would still see only
  American odds.
- **Create a new pricing package or a chance helper in `internal/web`.** Rejected because the analyzer seam already
  exists; another package or helper would become one more copy of the math.
- **Keep `betDevigEdge`, raw swap candidates, or per-view `ImpliedProb` calls.** Rejected because the bet page's second
  de-vig used different methods and could pair mismatched spreads, and the swap sheet compared a raw candidate chance
  with fair existing legs. Those numbers now move to match the analyzer seam.
- **Show a pre-game chance beside a live leg's live chance.** Rejected because two competing numbers confuse the live
  read. Live legs keep Before/Now and print only the price; finished legs show `pre-game`.
- **Show the bet's fair chance on every book row.** Rejected because a leg's chance does not change with the book. The
  bet summary keeps the fair `HitChance`; each book row shows that price's own break-even chance labeled `implied`.

## Implementation notes

- The design named three analyzer methods but not a raw-price helper. `analyzer.HitChanceFromPrice` was added so
  break-even chances for one book's price stay inside the analyzer seam, letting the guard allowlist drop every
  `internal/web` file.
- The design's surface table missed the Pick-Em slate team moneyline buttons and assigned the slip highlights strip to
  no phase. Both were converted to the shared partial to meet the every-visible-price rule.
- `PriceChanceView` carries optional classes, live-flash keys, and aria labels so existing typography and
  `data-live-key` flashing survive. The pair does not wrap apart, and names truncate first at phone width.
- `RenderPartial` now loads `partials.html` for page-backed partials too, so HTMX refreshes such as the Pick-Em card
  swap can resolve `price-chance`.
- Read-only locked and graded pick boards do not load signals, so their rows resolve chances with `FairProbResolver`
  over cached odds. Quick-add prop rows do the same instead of adding a signals load.
- Quick-add and similar rows that already show a review chance pill hide the partial's chance with `withoutChance`,
  keeping one visible number per row.
- Replay deliberately excludes Versus slips, so `record.VersusMemberMatch.LegHits` is populated only when a cached
  summary exists; in practice Versus history takes the stored-price implied fallback.
- Raw prices that intentionally stay outside the display rule: the seam's own inputs, hold and price-tag math, the price
  spectrum, popularity sorting, bankroll fallback, live-progress fallback, sandbox seeding, offline eval, and the Record
  Book's `vs odds` lift.
- The template and Go guards match known price fields and call sites. A new field with an unusual name could evade the
  template scan, so `PriceChanceView` remains the expected path.
- `SlipAutopsyView` pairs the deciding leg with the same pre-game chance its leg row uses, and split-line tests assert
  the visible `price-chance` markup rather than the hover title.

## Follow-ups

None.
