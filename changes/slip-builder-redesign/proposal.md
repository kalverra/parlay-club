---
slug: slip-builder-redesign
status: implementing
created: "2026-12-30"
summary: Redesign the slip builder's bar and sheet as one ticket, with leg tiles on the bar, the same Hit chance and profit up front in the sheet, and one save action.
accepted_by:
    - adam
accepted_at: "2026-12-30T21:40:05Z"
area: slips
complexity: medium
risk: medium
amends: [glossary]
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
