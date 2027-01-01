---
slug: pick-dock-slim
status: implemented
created: "2026-12-31"
summary: The pick dock collapses to one line with the live chance and payout when nothing has changed since the viewer last opened the tray, and expands to the full ticket when a pick changes.
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: board-and-research
amends:
    - architecture
complexity: medium
risk: medium
---

# A pick dock that earns its height

## Context

Every pick screen carries a fixed dock about 100px tall: the grabber, a three-column grid of leg tiles, the ticket stub
with chance and profit, and the cues row. Under it sits the 52px tab bar, above it the 48px app header and the 44px
sticky game header. A third of a `915px` screen is chrome before a market shows.

The dock also says the same thing twice. The tray sheet it opens shows the same legs, the same chance, and the same
profit in more room. And on a game with few markets, the board ends after two cards while the screen still reserves the
full dock, so 250px of empty felt sits between the last market and the dock. The reserve is sized for the worst case,
and short boards pay for it.

## Goals and non-goals

**Why now:** the density contract already treats chrome as a budget, and the first-card and row rules are measured. The
dock is the largest fixed piece left, and the phone-density decision listed trimming pick-page chrome as a follow-up.

**Goals:**

- The dock has two states. Slim: one line with the live chance, the payout, and the way into the tray. Full: today's
  tile grid, stub, and cues.
- The dock is full when the viewer changed a pick since they last opened the tray, and slim otherwise. Opening the tray
  counts as having seen it. A pull or tap on the grabber toggles it either way.
- The state survives the dock's own live refreshes and swaps, so it does not flicker open on a stream update.
- The bottom clearance the pages reserve follows the dock's current height, so a slim dock returns space to the board.
- Tapping anywhere on the slim dock opens the tray exactly as it does today, and the tray's contents do not change.

**Non-goals:**

- No change to the tray sheet's contents, the finalize flow, or the boost controls.
- No change to pick interactions, analyzer math, Hit chance, or Price tags.
- No change to the desktop layout, where the dock is static.
- No change to Versus privacy rules about which legs the dock may show.
- No new state on the server. The dock's open or slim state is the browser's.

**Philosophy check:** this frees space for the chance and the markets without hiding either. The live chance still sits
in the dock in both states, and the tray is one tap away as before. It adds no prompt to bet.

## Decision

Give the dock two states and a rule for moving between them: a pick change opens it, opening the tray or a quiet moment
slims it, and the grabber toggles it by hand.

### Before

```mermaid
flowchart LR
  BOARD["Pick board"] --> DOCK["Fixed full dock<br/>tiles, stub, cues (~100px)"]
  DOCK -->|tap| TRAY["Tray sheet<br/>same chance and profit, in more room"]
  RESERVE["Page reserves the full dock<br/>whatever the board's length"] --> BOARD
```

### After

```mermaid
flowchart LR
  BOARD["Pick board"] --> STATE{"Changed a pick<br/>since last opened the tray?"}
  STATE -->|yes| FULL["Full dock<br/>tiles, stub, cues"]
  STATE -->|no| SLIM["NEW: slim dock<br/>chance, payout, open tray"]
  FULL -->|open the tray| SLIM
  SLIM -->|pick changes, or pull the grabber| FULL
  FULL -->|tap| TRAY["Tray sheet, unchanged"]
  SLIM -->|tap| TRAY
  RESERVE["NEW: reserve follows the dock's height"] --> BOARD
```

Two states beat the obvious alternatives:

- **Always slim, tiles only on demand.** Rejected: the tiles are the fastest way to see what the group picked, and
  hiding them by default costs a tap on the screens where they matter most.
- **Remove the dock and rely on the tab bar or the tray.** Rejected: the dock is the only place the live chance and the
  payout stay visible while browsing, and a rule in the product says the chance stays beside the price, never behind a
  tap.
- **Keep the dock as it is.** Rejected: it is the largest fixed cost on the pick screens and it duplicates the tray.

`complexity: medium` because the dock is swapped by HTMX and refreshed on live signals, so the slim or full state has to
survive out-of-band swaps and stream updates, and the page's bottom reserve has to follow the measured height the app
already tracks for it.

`risk: medium` because the dock is on every pick screen and mistakes show up as a dock that hides the ticket after a
pick, a tap that no longer opens the tray, a reserve that leaves the last market under the dock, or a jump in the
measured first-card offset. Phone geometry checks cover the last two in part; the first two are only partly covered.

The architecture doc's phone layout section records that the pick dock is a two-state bar whose reserve follows its
height, since that is a change to a phone-layout invariant.
