---
slug: parlay-odds-and-payout-preview
status: implementing
created: "2026-12-28"
area: slips
complexity: low
risk: low
---

# Show live implied odds and dollar payout while building parlays

## Context

When building a parlay today, the numbers that answer "what does this pay and how often does Vegas think it hits?" are
either missing or hidden behind tooltips:

- The fixed pick dock shows combined decimal and American odds plus implied chance (`1.91x (-110)`), but no concrete
  dollar payout example. Most friends think in "$10 profits $26", not `3.64x`.
- Opening the pick tray shows the **Hit chance** staircase and individual legs, without repeating the combined American
  odds, implied chance, or dollar profit.
- On the slip hub, the open and pre-kickoff locked headers show `+260 combined` and bury the implied percentage inside a
  hover `title` attribute, which phone users cannot read.
- Dollar payouts only appear later inside the personal wager modal, after someone has already decided to place the
  ticket.

## Goals and non-goals

**Why now:** People decide whether to add, swap, or drop legs while building the ticket. Making implied chance and
dollar payout obvious at every step turns the dock, tray, and slip header into a live parlay builder without adding
sportsbook integrations or money handling.

**Goals:**

- Show combined American odds, visible inline implied chance (never hover-only), and a concrete dollar profit preview
  (e.g., `$10 profits $26.40`) on the pick dock, pick tray, open and pre-kickoff locked slip headers, and Cleanest
  Builds / Best Fits combo cards.
- Default the preview stake to `$10` (or the viewer's most recent logged wager stake when available) and let the viewer
  tap quick stake presets (`$5`, `$10`, `$25`, `$50`) inside the pick tray to see updated profit and total return
  instantly without server round-trips.
- Keep the phone-width layout compact and readable, and keep the preview clearly distinct from logged personal wagers.

**Non-goals:**

- Logging personal wagers from the pick board or changing the **My wager** modal's storage or P/L math.
- Estimating same-game parlay payout haircuts during pre-pick browsing (books price SGP discounts dynamically; the
  preview uses straight combined decimal odds with a brief note when legs share a game).
- Adding sportsbook account balances or bet placement.

## Decision

Add a pure payout-preview formatter to the odds math module and surface inline implied chance plus a `$10 profits $X`
payout line across the pick dock, pick tray, open/locked slip headers, and combo highlight cards, with instant
client-side stake presets in the tray.

**Before:**

```mermaid
flowchart LR
  Dock["Pick dock<br/>odds + implied %, no $"] --> Tray["Pick tray<br/>legs + staircase, no combined odds/$"]
  Hub["Slip header<br/>+260 combined (implied in hover title)"] --> Wager["My wager modal<br/>only place showing $ payout"]
```

**After:**

```mermaid
flowchart LR
  Math["Odds math<br/>combined odds + implied % + $10 profits $X"]
  Math --> Dock["Pick dock<br/>+264 · 27% implied · $10 profits $26.40"]
  Math --> Tray["Pick tray<br/>combined odds, implied vs fair, stake chips"]
  Math --> Hub["Slip header & highlights<br/>inline implied % + $10 profits $X"]
```

Showing a full wager form inside the tray was the main alternative, but it blurs browsing with real bet tracking and
clutters small screens. Keeping a lightweight, read-only payout preview anchored to `$10` (with optional instant stake
chips in the tray) gives immediate intuition while leaving **My wager** as the single source of truth for real stakes.

Complexity is low because all underlying odds math already exists in one pure package and the work follows established
view-model and template patterns with no schema changes. Risk is low because the preview is read-only presentation
covered by unit and template assertions, with zero effect on grading, wagers, or API credits.
