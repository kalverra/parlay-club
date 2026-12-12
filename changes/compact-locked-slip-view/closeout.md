# Close-out

## Overview

```mermaid
flowchart TD
  TABS["Sibling slip tabs (+ New slip)"] --> CARD
  subgraph CARD["#slip-panel Unified Ticket Card (LOCKED, pre-kickoff)"]
    direction TB
    HDR["Header: Title, LOCKED, Share, ⋯ (Reopen to edit, Manage slip)"]
    SUM["Summary strip: Combined odds | Parlay grade · Sweat pacing + Linter"]
    LEGS["Member legs (without pre-kickoff PENDING or + Add pills)"]
    EXP["#slip-export Inline Footer: FD / DK / Copy + Placed N/M + I placed it / Log wager"]
    HDR --> SUM --> LEGS --> EXP
  end
  EXP -->|"POST /placed (no wager yet) -> wager-prompt"| DLG["#wager-dialog (outside #slip-shell)"]
  EXP -->|"tap Log wager or $10 @ +118 ✎"| DLG
  DLG -->|"PUT or DELETE /wagers/me -> wager-saved + slip-updated"| CARD
  CARD --> ACT["Collapsible #slip-activity"]
```

## Consequences

- **Easier:** Scanning a finalized slip and placing it on a 375px phone screen—combined odds, Parlay grade, Sweat pacing, legs, sportsbook deep links, and placed tracking sit inside one hairline-divided card without a Payout calculator or permanent wager form below the fold.
- **Easier:** Logging a wager immediately after placing a bet, since marking a slip placed without a saved wager opens the pre-filled `<dialog id="wager-dialog">` automatically while skipping leaves no persistent form chrome behind.
- **Harder:** Maintaining `#slip-export` across two rendering modes—the inline footer inside `#slip-panel` must omit `hx-trigger="slip-updated from:body"` to prevent concurrent swap races with the enclosing panel, whereas the standalone export block in Live mode's secondary drawer still requires that trigger.
- **Harder:** Discovering `Reopen to edit` and `Manage slip` on a pre-kickoff locked slip, since both now live inside the header's `⋯` overflow menu rather than as standalone controls.
- **Revisit:** Whether members miss custom-stake "what-if" payout previews on open slips; if requested, a lightweight popover on the inline combined odds can replace the retired Payout calculator without bringing back a permanent card.

## Alternatives considered

- **Two-card split ("Place" card above "Ticket" card):** Rejected because stacked card borders consume vertical space on narrow phone screens and separate the slip header from its sportsbook actions.
- **Collapsed wager drawer on the slip page:** Rejected because even a collapsed `<details>` block adds persistent chrome for members who never log wagers, whereas triggering `#wager-dialog` from `I placed it` meets members at placement time and stays invisible when skipped.
- **Computing combined odds only in `slipView`:** Rejected during implementation because `slipPageData`, `shareCardData`, and `renderPanel` all build `SlipView` via `buildSlipPage`; computing combined odds once in `buildSlipPage` keeps full-page loads, HTMX panel refreshes, and `/s/{token}` share cards consistent without duplicate queries.

## Implementation notes

- The design referenced `parlay.Combine` and `parlay.ImpliedProb` as shorthand; the implementation uses `parlay.CombinedOdds` and `parlay.DecimalImpliedProb`, and omits the `"implied"` title attribute when `LiveMode` or `Live.Show` is active so live and settled views stay free of pre-game implied-chance text.
- `<dialog id="wager-dialog">` is placed outside `#slip-shell` and coordinated via `wager-prompt` and `wager-saved` `Hx-Trigger` events so background SSE `slip-updated` refreshes never wipe in-progress wager edits.
- A final review fix removed an unintended `Manage slip` link from `slip-share-view` so public `/s/{token}` share pages never expose `/manage` links.
- Interactive dialog transitions and 375px phone-width layout rely on server HTML/handler tests and manual checks rather than automated headless-browser tests.

## Follow-ups

None.
