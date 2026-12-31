---
slug: phone-board-density
status: proposed
created: 2026-12-30
summary: On phones, a pick board row becomes a full-name identity column beside two-line pick cells, and the controls stacked above the first row shrink, so names and lines read at a glance and more rows fit on one screen.
area: board-and-research
complexity: medium
risk: medium
---

# Make the phone pick board readable and dense

## Context

The game view of the pick board is where most people choose legs, and on Sunday they use it on a phone. New shared
styling made that screen look consistent, but it also made a row hard to read and expensive in height.

Measured today with the compiled stylesheet and the real row markup in headless Chrome. The app's phone rule now names
the Pixel 8 viewport, 412 × 915, as the reference, with 360px as a floor and 448 × 997 as a check, so these are the
three widths measured:

- **Every row is 89 to 91px tall** at all three widths, whether it holds a moneyline or a player prop. Each of its two
  pick cells stacks three things: the side, the Hit chance pill, and the price pill.
- **The identity column gets the leftovers.** The two pick cells are pinned at 88px each, so the column that holds the
  portrait, the player name, and the line badge gets 110px at 360px, 162px at 412px, and 198px at 448px.
- **The name never fits, even on the reference phone.** A player name needs about 90px at its current 12px size. It gets
  0px at 360px, 25px at 412px, and 61px at 448px, so it always ends in an ellipsis: `Spencer ...`. Every one of the five
  themes cuts the name the same way; they differ only by 2px of row height.
- **Two books make it worse.** When DraftKings and FanDuel disagree on a line, the split-line badge takes 80px of that
  column, and it shows two bare numbers stacked over 16px logos. A person cannot tell which line belongs to which book
  without hovering, which a phone cannot do.
- **The controls above the first row cost more than two rows do.** At 360 and 412px the sticky header is 176px and the
  collapsed filters row is 46px, so the first market card starts 238px down the view. At 448px it is still 186px.

Sportsbooks solve the same problem with much less per row. In FanDuel's game list on a Pixel 10, a market button holds
two short lines, the value over the price, and five games with thirty buttons fit one screen. By my read of that
screenshot their buttons are also shorter than our 44px touch floor, which is a line this app does not cross.

An earlier decision settled for this: the price and chance pair does not wrap apart, and names truncate first at phone
width. That trade bought one-line rows at a time when rows held less. It reads badly now, and it costs the thing people
scan for.

## Goals and non-goals

**Why now:** the pick board is the core loop, every phone user hits this row hundreds of times a season, and the current
shape fails at every phone width, including the widest ones. The numbers above come from a repeatable measurement, so
the fix can be held to them.

**Goals:**

- At 360, 412, and 448px no player name and no line value is cut off. A name that does not fit wraps to a second line
  instead of showing an ellipsis.
- A person can tell which book each line belongs to without a hover or a tap, and the two lines read as text rather than
  as two bare numbers with logos.
- A phone row measures 64px or less at the 412px reference width, keeps that height at 448px, and stays under about 80px
  when a long name wraps.
- Every pick cell stays at or above the 44px touch floor and shows the side or line, its chance as a percent, and its
  price, all visible without a tap.
- The first market card starts within about 120px of the top of the game view at 412px.
- Same result in all five themes, no sideways scrolling at 360px, and the board stays under its 150 KB page budget.
- Locked and graded boards, which people read but cannot change, show the same rows.
- One repeatable check fails when a phone row can truncate a name or blow its height budget, so this cannot come back
  quietly.

**Non-goals:**

- Changing which rows exist, the category tabs, filters, sorting, signal chips, alt-line drawers, line-movement pills,
  or the research toggle on a row.
- Changing Hit chance, Price tag, Parlay grade, split-line pricing, or which book a row prices from.
- Hiding a chance behind a tap, dropping the 44px touch floor, or adding a compact-mode setting.
- The desktop and tablet layout at 640px and up, and every other screen: slips, Live, Record Book, Research, and share
  pages.
- Rebuilding game lines into a team-by-market grid, which is a different data shape and a bigger change.
- New data, new paid API calls, or a new theme.

**Philosophy check:** this makes the board better understood and a little more fun, because a row that reads in one
glance is a row people can argue about with their friends. It cannot nudge anyone to bet more: nothing new appears, no
price or suggestion is added, and every pick stays allowed. It reads nothing like "beat Vegas". It helps the five-second
test on a phone, it keeps every price beside its chance as a percent, and it leaves term explainers and `Why?` links
where they are.

## Decision

On phones, a pick board row becomes a full-name identity column beside two-line pick cells, and the controls stacked
above the first row shrink. From 640px up, the current three-column grid stays.

### Before

```mermaid
flowchart LR
  subgraph ROW["One phone row: about 90px"]
    ID["Identity column: 110-140px<br/>portrait, name, line badge"]
    C1["Pick cell: 88px<br/>side<br/>chance pill<br/>price pill"]
    C2["Pick cell: 88px<br/>side<br/>chance pill<br/>price pill"]
    ID --- C1 --- C2
  end
  CUT["Name gets 0-43px, needs 90px:<br/>always an ellipsis"] -.-> ID
  TOP["176px sticky header<br/>+ 46px filters row"] -.-> ROW
```

### After

```mermaid
flowchart LR
  subgraph ROW["One phone row: about 56px"]
    ID["Identity column: whatever is left<br/>full name, wraps<br/>position, team, labeled lines"]
    C1["Pick cell: 96px, 48px tall<br/>side or line<br/>chance + price"]
    C2["Pick cell: 96px, 48px tall<br/>side or line<br/>chance + price"]
    ID --- C1 --- C2
  end
  TOP["One header row, shorter chips,<br/>first card about 120px down"] -.-> ROW
```

- **Identity column:** it holds the whole player name, which wraps instead of truncating, with position, team, and the
  books' lines as labeled text such as `DK 232.5` beside `QB · NO`. On phones the portrait steps aside, because 36px of
  portrait and gap is the difference between a readable name and `Spencer ...`.
- **Pick cell:** two lines, the side or line on top and the chance beside the price below, inside the existing 44px
  floor.
- **Chrome above the first row:** one header row that carries the matchup, kickoff, and actions; a chip strip that looks
  shorter while its hit area stays 44px, the way small inline controls already do; and filters that do not add their own
  row before the first card.

A prototype of this shape, measured the same way as today's row, in the Almanac theme:

| Width | Row today | Row in the prototype | Name |
| --- | --- | --- | --- |
| 360 (floor) | 91px | 57px | whole, wraps to two lines |
| 412 (reference) | 91px | 56px | whole, one line |
| 448 (check) | 91px | 56px | whole, one line |

The cells came out 96px wide and 48px tall at every width, both lines fit with nothing overflowing, and a deliberate
long name such as `Marquise "Hollywood" Brown` wraps instead of losing letters: two lines at 412 and 448px, three at
360px, where the row reaches 74px. The other four themes measure 2px shorter. Since a row is about 60% of today's
height, a phone screen holds about 60% more rows from height alone, before any header work.

Why this beats the obvious alternatives:

- **Make the type bigger.** Rejected. There is no room for it in a one-line row, and it would make every row taller.
- **Shrink the pick cells.** Rejected. A chance pill beside a price pill fills most of a 96px cell, and the 44px floor
  is the rule.
- **Hide the second book's line behind a tap.** Rejected. Someone placing on the other book has to see the difference,
  which is the reason split lines exist.
- **Let the name keep its ellipsis and win height elsewhere.** Rejected. That is today's bug, and it hides who a row is
  about.
- **Copy FanDuel's smaller buttons.** Rejected. Density comes from fewer stacked layers per row, not from a smaller tap
  target.
- **Rebuild game lines as team rows, three markets across.** A follow-up. It halves the game-lines block, but it changes
  how line groups, alt lines, and movement pills are shaped, so it deserves its own change.

`complexity: medium` because one row shape has to serve game lines, player props, and moneyline rows on phones, in all
five themes, while keeping live-update keys, optimistic pick state, alt-line drawers, movement pills, and the research
toggle working across HTMX swaps.

`risk: medium` because the pick cell is the main tap on the board and layout is only partly covered by tests, so a
mistake shows up as a squished or unreadable row on a real phone. It cannot produce a wrong chance, lose a pick, or
block a pick, and it reverts cleanly.

It does not collide with the in-flight chance badge explainer: that change decides what a tap on a standalone percent
badge does, and this one keeps every chance visible inside the cell and leaves tap behavior alone. Either can land
first.
