---
id: adr-slip-builder-redesign
title: Redesign the slip builder's bar and sheet as one ticket
type: decision
summary: Redesign the slip builder's bar and sheet as one ticket, with leg tiles on the bar, the same Hit chance and profit up front in the sheet, and one save action.
area: slips
touched:
    - GLOSSARY.md
    - internal/analyzer
    - internal/web
    - web
    - web/static
    - web/tailwind
    - web/templates
related:
    - analyzer
    - analyzer-rules
    - glossary
    - routes
    - slips
closed: "2026-12-30"
---

# Redesign the slip builder's bar and sheet as one ticket

## Context

The slip builder is two surfaces a person reads together: the bar fixed to the bottom of the pick board, and the sheet
it opens. The bar re-renders on every leg add, swap, and remove, so it is the most-refreshed thing on the screen.

The bar today holds a "Your picks" title with the count set off in the top right, one 12px monospace line that reads
like `14% +512 · $10 profits $51.23`, a 3px chance gauge with up to three unlabeled dots, and one button that says "Make
slip" on a draft, "Review" on an empty draft, and "Slip" everywhere else. Every number has the same weight, so the two
that matter most do not stand out. None is labeled. The count is the thing that changes on every tap and sits farthest
from the action. The button names something the tap does not do.

The sheet today repeats the header and count, states the payout four ways (percent and price, multiplier, profit, and
total back), and puts the stake chips in the middle of it. Below, the hit chance ladder is always on, including a
hypothetical next leg, with a sentence of prose under it. Each leg carries three pills and two text actions. A boxed
review strip follows, then the slip name, two save buttons, and "Clear draft". The two numbers people came to see are
12px tall in a pile of other numbers, and every leg row has the same weight, so the one priced badly does not stand out.

On a shared Co-Op slip both surfaces describe only your own legs, while the hub totals the whole ticket. So the bar, the
sheet, and the hub can describe the same bet with three different sets of numbers.

The two save buttons differ by whether picks freeze, and neither says so. "Clear draft" deletes a thing most people have
no name for. The draft itself is the in-progress state: it is hidden from lists and share links, and the home page
offers to resume it. So there is already a way to be unfinished, and a second way to save adds a choice few people need.

The bar's line comes from the payout preview decision and its gauge from the pick board chance visuals decision. Both
put the right numbers on the bar. Neither asked what these two surfaces should look like to someone reading them at
arm's length on a phone.

We have no tap counts for the bar or the sheet. The app records taps on the bar's button by name in its own logs, and
nobody has read those counts for this decision yet.

## Goals and non-goals

**Why now:** both surfaces already carry the right numbers. The gap is hierarchy and what a glance gives you, and it is
cheapest to fix in one pass while the data behind them is unchanged.

**Goals:**

The bar:

- Shows one tile per visible leg: a short name, its line, and that leg's Hit chance as a tinted percent, with no bar or
  meter of its own. The leg dragging the ticket shows without opening anything. - Makes the combined Hit chance and the
  profit the two largest things, with price and stake smaller and the stake named beside the profit. There is no
  separate leg count: the tiles are the count. - Is one control, so a tap anywhere on it opens the sheet, and no "Make
  slip", "Slip", or "Review" button is left. - Shows a profit that follows the stake last chosen in the sheet, and falls
  back to the server's default stake with no script running. - Stays phone-sized with 20 legs: legs beyond the ones that
  fit collapse into one overflow tile that names how many more there are. - Never hides the board's last row at any leg
  count.
- Keeps the analyzer's heads-up cues, the boost goal's rule chips, the Versus target line, and its existing tap tracking
name.

The sheet:

- Opens with the same two numbers the bar shows, with the price small and the stake chips beside it. - Gives the slip
  one heads-up line and each flagged leg one line of its own, each naming the leg it is about. - Lists one row per leg,
  with the name and line on the left and the Hit chance and Price tag on the right. The row is the tap target, and
  nothing inside it takes the tap. It opens the leg's detail, which holds what the row no longer carries on its face:
  the take, remove, and Sync line actions, the Hit chance and Price tag receipts, the split-line badge, and a link to
  what the percent means. - Folds the hit chance ladder into one line that opens on tap. - Drops the repeated header and
  count, the total return figure, and the boxed review strip, and repeats nothing twice. - Ends with one save action,
  "Save slip", which saves and locks. There is no "Save open". A line under it says plainly that saving locks the picks
  and that they can be reopened to edit. - Offers "Clear all selections" in place of "Clear draft".

Both:

- On a shared Co-Op slip, describe the whole ticket: the combined Hit chance, price, and profit count every leg already
  on it, and a teammate's leg appears as a tile marked as someone else's, so the tiles still count the ticket by
  sight. - On a shared Co-Op slip, show what your legs did to the ticket that was already there: its chance and price
  without your legs beside its chance and price with them. - Leave Versus as it is. Before the reveal both surfaces show
  only your own legs, and no opponent's pick reaches them. - Let an action win the tap. A badge, pill, or term inside a
  pick cell, a leg row, or the bar shows its value and opens nothing on its own. The explanation sits one step after the
  action, in the detail it opens. - Keep percentages as percentages, with a chance that would round to zero never
  printed as 0%, add no new term, and keep the leg count, chance, and profit in each control's accessible name.

**Non-goals:**

- No change to how Hit chance, price, profit, Parlay grade, or Construction linter findings are computed. - No change to
  the analyzer's copy, only to where it is shown. - No stake entry or suggested stake on the bar. The bar never invites
  a bigger bet. - No scrolling inside the bar. Tiles that do not fit are cut off with an edge fade, not scrolled. - No
  change to who may pick what. Co-Op open-slot caps, batch adds that never touch a teammate's picks, and the hub's own
  summary stay as they are. - No new read path. The shared ticket's numbers come from the same review over the legs the
  viewer can already see and the same combined-odds math the hub uses. - No open-save anywhere. Every slip saved from
  the builder is locked, and work in progress stays a draft. - Not the slip hub, the Live screen, combo cards, or share
  pages.
- No change to live chance on a leg that is in play. - No explainer popup, receipt, or tooltip on anything inside the
bar or a leg row. That is the same rule the chance badge explainer change follows, and either change can land first.

**Philosophy check:** this makes the ticket better understood. Each leg's chance sits beside the leg, and the combined
chance and profit sit at equal size on both surfaces, so the cost of a long parlay is easier to see than it is today. It
cannot push anyone to bet more, because it adds no stake, no suggestion, and no number that is not already there. The
one real risk is a bigger profit figure reading as a reason to bet bigger, so the combined chance must stay as large as
the profit and the profit must stay on the person's own small stake. The second risk is a save that freezes picks
without saying so, which is why the save action carries one plain line about locking and reopening. Nothing blocks a
pick, every figure stays a percent, and no new jargon appears.

## Decision

Read the slip builder as one ticket with two faces: a bar that shows every leg, its chance, and the ticket's profit, and
a sheet that opens on the same two numbers, lists the legs with their heads-ups, and ends in one save.

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    LEGS["Your own legs"] --> BAR["Bar<br/>count, one 12px line, gauge<br/>button: Make slip / Slip"]
    BAR --> SHEET["Sheet<br/>repeat header, payout four ways,<br/>ladder on, pills and actions,<br/>two saves, Clear draft"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    VIS["Visible legs on the ticket"] --> TILES["Bar: leg tiles<br/>name, line, chance<br/>count by sight (new)"]
    VIS --> STUB["Bar: stub<br/>chance, profit (new)"]
    MINE["Your legs"] --> EFFECT["Without yours vs. with yours<br/>shared slips only (new)"]
    TILES --> OPEN["Whole bar opens the sheet (new)"]
    STUB --> OPEN
    EFFECT --> OPEN
    OPEN --> SHEET["Sheet: same two numbers, heads-ups,<br/>one row per leg, ladder on tap (new)"]
    SHEET --> SAVE["One save, which locks,<br/>plus Clear all selections (new)"]
  end
```

The shape comes from trying three bar designs and three sheet designs against real data. The ones not chosen:

- **A chance ring with one pip per leg on the bar.** Rejected: pips do not say which leg is which, and the ring only
  repeats the number beside it. - **A row of chips instead of tiles on the bar.** Rejected: a chip says what the leg is,
  a tile says what the leg is and how much it costs the ticket. - **A big leg count beside the tiles.** Rejected: the
  tiles are the count, and an overflow tile names the rest. - **Keeping a button on the bar.** Rejected: it spends the
  widest tap target on a label that describes nothing. The tap opens your slip, so the bar is the control. -
  **Flagged legs first in the sheet, instead of the slip's order.** Rejected: the sheet already leads with the
  heads-ups, and reordering legs breaks the order people built them in. - **A ledger table in the sheet.** Rejected: it
  drops the line wording that makes a pick recognizable at a glance. -
  **Keeping the bar and sheet scoped to your own legs on a shared slip.** Rejected: the bar, the sheet, and the hub
  would keep describing the same shared bet with different numbers. - **Keeping two save buttons.** Rejected: the draft
  already covers being unfinished, so the second button only asks a question most people cannot answer. -
  **Keeping the leg row's pills tappable.** Rejected: a row that acts and a pill inside it that also acts fight over one
  tap, and the person tapping a slip leg means the leg. The row wins and its pills show their values only.

The bar and the sheet are in one change because they are two faces of one ticket. They repeat the same two numbers and
read the same legs, and changing one alone would leave the builder describing the same slip in two different ways. The
design step sequences them.

`complexity: medium` because a per-leg short label has to reach both surfaces from the same view model, a bar whose
height follows the leg count has to keep the board's reserved bottom space honest, the bar's profit has to agree with a
stake chosen client-side, the element that re-renders on every leg change is also the control that opens the sheet, and
every number has to be scoped to the right set of legs for the slip's mode: your own on Single-Player and on an
unrevealed Versus slip, the whole visible ticket on Co-Op. The leg row's detail also has to carry the receipts its pills
opened before. That is coordination across the view model, templates, styles, and client script, with no new rules or
stored state.

`risk: medium` because the change is confined to the builder's two partials on the pick and Build screens. Existing
handler tests cover the data and the markup, but phone layout and the tap targets are not covered by tests. A mistake
shows up as a hidden board row, a missed tap, a stale profit figure, a ticket total that leaves out a teammate's leg, or
a saved slip that did not lock when it said it would, never as lost data, a blocked pick, or a wrong chance. A row that
acts can also strand a receipt nobody can reach, which is why the detail has to hold every one of them. The Versus
privacy tests have to keep passing, and they can, because a teammate's leg is one the viewer can already see on the hub
rather than one the change newly reads. Removing an open-save needs its own handler coverage.

It amends only `glossary`: the sentence in the Glossary's Draft slip entry about committing as open or locked becomes
wrong with the single save action and is corrected in place. No module changes what it owns, no term is added, removed,
or redefined, and both surfaces keep their existing tap tracking names, so the engagement logging rule is untouched.

## Overview

The slip builder now reads as one ticket with two faces, built from one `TicketView`.

### Before

```mermaid
flowchart LR
  subgraph Before["Before"]
    MINE["Viewer's own legs"] --> BAR["Bar: count, one 12px line, chance gauge,<br/>Make slip / Slip / Review button"]
    BAR --> SHEET["Sheet: repeated header, payout four ways,<br/>ladder always on, pills and actions on the row,<br/>two saves, Clear draft"]
  end
```

### After

```mermaid
flowchart LR
  subgraph After["After"]
    SCOPE["ticketLegs<br/>viewer's legs on solo and Versus;<br/>every visible leg on Co-Op"] --> TILES["Bar tiles: name, line, chance,<br/>overflow tile past six"]
    SCOPE --> STUB["Bar stub: chance, profit, stake, price"]
    SCOPE --> HERO["Sheet hero: same chance and profit"]
    TILES --> BAR["Whole bar is one button<br/>opens the sheet"]
    STUB --> BAR
    BAR --> NOTES["Sheet: slip-level and per-leg heads-up notes"]
    NOTES --> ROWS["Leg rows open a detail with receipts<br/>and take, remove, Sync line actions"]
    ROWS --> LADDER["How chance adds up disclosure"]
    LADDER --> ONE["One Save slip, which locks,<br/>plus Clear all selections"]
    CHIPS["Stake chips"] -->|"data-payout containers"| STUB
    CHIPS --> HERO
    SCOPE -.->|"shared Co-Op slips"| EFFECT["Without-yours line and<br/>teammate tiles"]
  end
```

## Consequences

- **Easier:** A glance at the bar now shows every visible leg's chance, the ticket's chance, and its profit, and the tiles are the leg count with no separate count to read.
- **Easier:** The bar and the sheet print the same chance, price, profit, and stake label from one view model, including the whole shared ticket on Co-Op slips and the without-yours line when teammates' legs are present.
- **Easier:** Each leg row opens to hold its receipts and actions, so the row's face carries only name, line, odds, chance, and price tag, and nothing inside the row steals the tap.
- **Easier:** A draft has one save path that locks, with a plain note about reopening, and one clearer clear-all action. The chance formatter never prints `0%`.
- **Harder:** Any new surface that prints stake-dependent profit must use the shared `[data-payout]` hooks and `data-decimal-odds`, or it will drift from the bar and sheet when a stake chip is tapped.
- **Harder:** Bar height is now dynamic, so keeping the board's last row visible depends on the `ResizeObserver` writing `--dock-reserve` and on a CSS fallback when no script runs.
- **Harder:** Tile labels, ticket scope, and the shared chance formatting all live behind a handful of helpers (`tileLabels`, `ticketLegs`, `buildTicketView`, `FormatBreakdownPct`), and markup tests pin the contracts rather than rendered phone layout.
- **Revisit:** The manual 360px pass the design called for was never recorded here. Automated tests cover the markup and CSS contracts, but not actual rendered layout at phone width.
- **Revisit:** Removing open-save assumes anyone who wanted an open slip can use a draft until they are ready to save. That trade-off rests on the draft already being the unfinished state.
- **Revisit:** The ladder and analyzer takeaway now sit behind one disclosure; watch whether people still find the explanation of how chance adds up.

## Alternatives considered

- **Chance ring with one pip per leg on the bar:** pips would not say which leg is which, and the ring only repeated the number beside it. Tiles show both identity and cost.
- **A row of chips instead of tiles:** a chip names the leg but does not show how much that leg costs the ticket. Tiles carry name, line, and chance.
- **A big leg count beside the tiles:** the tiles are already the count, and an overflow tile names the rest, so a separate count adds a number nothing needs.
- **Keeping a button on the bar ("Make slip" / "Slip" / "Review"):** the button spent the widest tap target on a label describing nothing; the whole bar opens the sheet.
- **Flagged legs first in the sheet:** reordering breaks the order people built legs in, and the sheet already leads with heads-up lines.
- **A ledger table for the legs:** it drops the line wording that makes a pick recognizable at a glance.
- **Keeping the bar and sheet scoped to your own legs on a shared slip:** the bar, sheet, and hub would keep describing the same bet with different numbers. Only Versus stays viewer-only, to avoid leaking an opponent's pick.
- **Keeping two save buttons:** the draft already covers being unfinished, so "Save open" asked a question most people could not answer. The handler also now ignores any `lock` field so a cached page cannot save an open slip.
- **Keeping pills tappable inside a leg row:** a row that acts and a pill inside it that acts compete for one tap, and the person tapping the row means the leg. The row wins; receipts live in its detail.
- **Other internals ruled out in design:** making `#pick-dock` itself the button (it already owns the refresh request), rendering tiles in the browser, a new popup component for row details instead of native `details`, and a new tap tracking name for rows.
- **A second chance formatter in `internal/web`:** the design first asked for a web-local half-percent formatter, but the analyzer already formatted every leg pill. The boundary moved into the analyzer's `FormatBreakdownPct` instead, so both surfaces and every pill agree.

## Implementation notes

- **Contract:** The design expected a new web-local chance formatter. Implementation instead exported the analyzer's existing formatter and changed `formatHitPercent`'s lower boundary to round-based half a percent. That means leg pills and every other analyzer percent changed together, which is intentional and documented in the analyzer docs.
- **Deviations:** Player props also carry a `Team` column, so tile labels prefer the player's last name whenever `PlayerName` is set and fall back to the team abbreviation. Multi-touchdown alt lines use `db.MultiTDLabel` (`2+ TDs`).
- **Price guard:** The template price guard requires prices to render through the shared `price-chance` partial, so `TicketView` exposes `PriceChance()` and `HeroPriceChance()` methods and the without-yours effect line is built in Go. `TicketView` is the single source for both surfaces; the old `PickDockView` combined/profit fields were deleted.
- **Reserve:** `--dock-reserve` is keyed to `#content:has(.ui-pick-dock)` with a `15rem` two-row fallback, written by a `ResizeObserver` from the dock height, tab-bar height, and one rem. Any page rendering the dock, including the player lines page, now reserves its measured height.
- **Limits:** `--dock-reserve` depends on JavaScript; without it the fallback reserves worst-case space, so short bars leave extra empty space at the bottom. Chance display is unified, but any future surface printing a price still goes through the shared partial and price guard.
- **Limits:** On Co-Op slips the bar and hero describe every visible leg while the sheet's leg rows and ladder remain the viewer's own legs. Versus remains viewer-only even after reveal. A teammate tile's owner name and dashed border only appear when the ticket includes a teammate's leg.
- **Limits:** The player page's dock reserve now works through the `:has(.ui-pick-dock)` rule, but no manual check was recorded for that page; automated tests cover the reserve rule and markup contracts.

## Follow-ups

- Run and record the design's manual 360px pass on `/slips/{id}/pick` and `/build` in two themes with 1, 3, 6, and 20 legs: last board row reachable with and without the tab bar, keyboard-only sheet open/close, a stake chip moving the bar, a boost goal active, a Co-Op slip with a teammate's leg, and reduced motion.
- Read the app's `open-tray` and `commit-draft-lock` tap counts from before and after this change to see whether the single-bar control and one-save footer changed behavior, and check for any report that removing open-save blocked a flow.
- Add a small handler test for the player lines page dock reserve or remove `--dock-reserve` dependence there if that page's own `pb-24` is found to double-count after visual review.
- Consider simplifying `Slips.CommitDraft`'s `lockNow` parameter once its service-only tests no longer need the open path, since the builder can no longer reach it.
