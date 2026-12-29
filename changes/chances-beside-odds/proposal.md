---
slug: chances-beside-odds
status: implementing
created: "2026-12-29"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-29T19:09:31Z"
area: board-and-research
complexity: medium
risk: medium
amends:
    - architecture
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

**Why now:** [PHILOSOPHY.md](../../PHILOSOPHY.md) now says every price shows its chance, and the app does not do that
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
