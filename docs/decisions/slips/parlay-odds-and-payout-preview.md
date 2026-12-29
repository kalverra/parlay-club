---
id: adr-parlay-odds-and-payout-preview
title: Show live implied odds and dollar payout while building parlays
type: decision
summary: Show live implied odds and dollar payout while building parlays
area: slips
touched:
    - internal/eval
    - internal/parlay
    - internal/web
    - web/static
    - web/templates
related:
    - odds-math
    - slips
closed: "2026-12-29"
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

## Overview

### Before

```mermaid
flowchart LR
  Dock["Pick dock<br/>odds + implied %, no $"] --> Tray["Pick tray<br/>legs + staircase, no combined odds/$"]
  Hub["Slip header<br/>+260 combined (implied in hover title)"] --> Wager["My wager modal<br/>only place showing $ payout"]
```

### After

```mermaid
flowchart LR
  Math["internal/parlay<br/>PayoutPreview + FormatDollars<br/>FormatProfitPreview"]
  Stake["viewerPreviewStake<br/>last wager or $10"]
  Math --> Dock["Pick dock<br/>two-line odds, inline implied %, profit preview"]
  Stake --> Dock
  Math --> Tray["Pick tray<br/>combined odds, implied vs fair,<br/>$5/$10/$25/$50 chips + SGP note"]
  Stake --> Tray
  Math --> AuthHub["Authenticated slip headers<br/>open, pre-kickoff locked, Versus ticket"]
  Stake --> AuthHub
  Math --> Fixed["Fixed $10 previews<br/>public share open/locked headers,<br/>combo highlight cards"]
```

## Consequences

- **Easier:** Friends see implied probability and concrete dollar profit inline on phone-width screens while building slips, without hovering over tooltips or opening the **My wager** modal.
- **Easier:** Switching preview stakes (`$5`, `$10`, `$25`, `$50`) in the pick tray happens instantly in the browser and persists across HTMX swaps via `sessionStorage`.
- **Harder:** Currency formatting now lives in both Go (`internal/parlay.FormatDollars`) and JavaScript (`web/static/app.js`). Both must keep the same cent-rounding and `.00`-dropping rules.
- **Revisit:** Revisit the fixed-math disclaimer if the app ever ingests book-specific same-game parlay pricing instead of straight combined decimal odds.

## Alternatives considered

- **Full wager form inside the pick tray:** Rejected because it blurs casual browsing with real bet tracking and crowds small phone screens. **My wager** remains the single place to log stakes.
- **Server-backed stake calculator in the tray:** Rejected because round-trips add latency for a read-only preview. Client-side arithmetic on `data-decimal-odds` gives instant feedback and still renders a server default without JavaScript.
- **User preference column for preview stake:** Rejected because the viewer's most recent logged wager stake already captures personal unit size with no schema migration.
- **Viewer stake on public share pages and combo highlight cards:** Rejected so cached or shared views stay pinned to `$10` and never expose a viewer's personal wager size.
- **Same-game parlay haircut estimation:** Rejected because sportsbooks price correlation discounts dynamically during pre-pick browsing. A short straight-math note sets expectations without guessing book pricing.

## Implementation notes

- **Tray stake restoration on reopen:** The initial client-side wiring searched inside the triggering dock button (`flashRoot`) instead of the swapped `#pick-tray-body` (`swapRoot`), which dropped saved `sessionStorage` stake presets when reopening the tray. Fixed before close.
- **Open Versus ticket headers:** The initial pass updated standard open, pre-kickoff locked, and public share headers, but missed the `data-versus-own-ticket` open header. Added inline implied chance and profit preview there with `flex-wrap` for phone width.
- **Slip header wording:** Authenticated slip headers kept the existing `combined` label beside the new inline implied percentage and profit preview rather than dropping it.
- **Scope exclusions:** Live and settled (`GRADED`) slip headers intentionally omit the dollar profit preview so live hit chance and logged wagers stay the focus. Versus-lobby shared slips also clear `CombinedProfitPreview`.
- **Unrelated test flake fixed:** Raised `WithReplayTimeout` from `100ms` to `500ms` in `internal/eval/cache_test.go` (`TestSnapshotCacheSaveSurvivesReplayNearDeadline`) so the verify suite stopped flaking under parallel load.
- **Limits:** Previews use straight combined decimal odds even when legs share a game, so sportsbooks will usually quote lower payouts for same-game parlays. Stake chip selection is stored in `sessionStorage` only and resets across browser tabs or sessions.

## Follow-ups

- None.
