# Close-out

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
