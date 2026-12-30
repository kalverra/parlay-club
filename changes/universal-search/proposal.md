---
slug: universal-search
status: implementing
created: "2026-12-30"
summary: Replace the inline pick-board and mobile game-detail search inputs with one global header search trigger and top-anchored overlay for finding games, players, and lines from any screen.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T16:35:41Z"
area: ui-and-notifications
complexity: medium
risk: medium
---

# Universal header search

## Context

Today, live betting search lives only inside the unified Build / Pick Board screen via two inline inputs: a slate-level
search combobox and a second mobile-only filter box inside the open game detail. On a phone, those inputs steal prime
vertical space above the games, featured picks, and props even though most people browse by tapping games. Meanwhile,
anyone on Week, Live, Record Book, or a slip page who wants to look up a player, game, or line has to switch screens
first. (Docs glossary search lives separately on the glossary page and serves a different job.)

## Goals and non-goals

**Why now:** Slip building is being tightened to surface more games and picks above the fold on phones, and a global
search trigger gives people one consistent way to jump straight to any game, player, or line from anywhere in the app.

**Goals:**

- Remove the inline slate search combobox and mobile in-game search box from the Build / Pick Board screen and retire
  its duplicate slip-only suggestion endpoint.
- Add one persistent search trigger for signed-in users in the global top header—a 44px icon button on phones (keeping
  375px header width comfortable alongside the group switcher, bankroll pill, and avatar) expanding to a compact search
  bar with keyboard shortcut hint on desktop.
- Open one shared, top-anchored search overlay (so the phone keyboard never covers results) backed by a single
  server-rendered search endpoint reading cached data only (zero paid API calls).
- Show an instant empty-query browse state (upcoming games and search hints) on open, and grouped results for **Games**,
  **Players** (offensive skill players first, with alias matching), and **Lines** (each line showing its price paired
  with its Hit chance as a whole percent).
- Keep search context-aware:
  - On an editable open or draft slip (including Build), tapping **+ Add** on an eligible line adds (or swaps) it
    directly on that slip and refreshes the underlying view, while tapping a game or player stays inside that slip's
    picking flow.
  - On any other screen, tapping **+ Add** opens the global add-to-slip sheet, tapping a line opens its bet breakdown,
    and tapping a game or player opens the game board or player lines page.
- Support desktop keyboard navigation (`Cmd/Ctrl+K` or `/` to open, arrow keys + Enter to navigate, `Escape` to close)
  and preserve Versus privacy (never reading or leaking opponents' hidden picks).

**Non-goals:**

- Folding Docs/Glossary search into the live betting search overlay.
- Changing how the analyzer grades picks, computes Hit chance, or fetches odds (search reads cached data only).
- Adding search chrome to public shared slips or signed-out pages.
- Replacing in-game category tabs, kickoff-window chips, or signal filters.

## Decision

Remove the inline pick-board and mobile game-detail search inputs and replace them with one global header search trigger
that opens a shared, top-anchored modal overlay backed by one unified server-rendered endpoint. The overlay returns
grouped **Games**, **Players**, and **Lines** (each price paired with its Hit chance `%`) and adapts its tap and
**+ Add** actions to whether the viewer is currently editing a slip or browsing elsewhere.

### Before

```mermaid
flowchart TD
  BOARD["Unified Build / Pick Board"] --> SLATEQ["Inline slate search combobox"]
  BOARD --> DETAILQ["Mobile in-game filter box"]
  OTHER["Week, Live, Slip, Record Book"] --> NONE["No quick search access"]
  SLATEQ --> SUGGEST["Slip-only suggest endpoint"]
  DETAILQ --> LOCAL["Game-detail filter swap"]
```

### After

```mermaid
flowchart TD
  HEADER["Global top header (signed-in)"] --> TRIGGER["Icon button (phone) / compact bar (desktop)"]
  TRIGGER --> OVERLAY["Top-anchored search overlay"]
  OVERLAY --> UNIFIED["Unified search endpoint (cached data only)"]
  UNIFIED --> GAMES["Games -> open game"]
  UNIFIED --> PLAYERS["Players -> player lines page"]
  UNIFIED --> LINES["Lines (price + Hit chance %) -> + Add or breakdown"]
  BOARD["Unified Build / Pick Board"] -.->|"inline search removed"| MORE["More room for games and picks"]
```

**Why this beats alternatives:** Keeping a smaller inline search bar on the pick board still consumes mobile space above
the fold and leaves every other screen without search. A bottom-anchored sheet would get buried behind the mobile
on-screen keyboard when typing. A client-side search index would duplicate cached database state and drift from
server-rendered prices, Hit chances, and Versus rules.

**Complexity (`medium`):** This coordinates global header layout at 375px and desktop, a top-anchored modal overlay with
keyboard navigation, removal of existing pick-board search inputs and `hx-include` wiring, one unified cached search
query across games, players, and lines, and slip-context vs. browse-context add actions while keeping Versus privacy and
engagement-tracking guards intact.

**Risk (`medium`):** Moving search into the global header affects every signed-in screen and touches pick-board form
state and modal focus management; server tests catch privacy, price-chance pairing, route coverage, and add mutations,
while phone keyboard clearance, 375px header crowding, and desktop shortcut ergonomics need a quick visual check.

**Philosophy check:** It helps friends find games, players, and lines faster with less clutter on a phone, without
nudging anyone to bet more or bigger. Every line result shows its Hit chance as a whole percent beside the price, and it
introduces no new gambling terms or claims about beating Vegas.
