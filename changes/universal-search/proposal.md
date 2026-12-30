---
slug: universal-search
status: proposed
created: 2026-12-30
summary: Replace screen-specific search inputs with one global search button and overlay in the top header for finding games, players, and lines from anywhere.
complexity: medium
risk: medium
area: ui-and-notifications
---

# Universal header search

## Context

Today, search lives in separate, screen-specific inputs: a combobox inside slip building, a second filter box inside the
game board, and a standalone docs search input. On a phone, the slip-building search bar steals vertical space above the
games and best-fit picks even though people rarely type there while browsing. Anyone looking for a player, line, or game
from another screen has to navigate back to the right tab first.

## Goals and non-goals

**Why now:** Slip building is being tightened to fit more useful picks on a phone screen, and a prominent search bar
that stays mostly empty gets in the way.

**Goals:**

- Remove the inline search bars from slip building and board sub-views.
- Add one persistent search button in the global top header (expanding to a compact bar on wide screens) that opens a
  single search overlay from any screen.
- Return grouped results for games, players, and lines, showing each line's hit chance as a whole percent beside its
  price.
- Keep search context-aware: tapping a line on an open slip adds or jumps cleanly to it; elsewhere, tapping navigates to
  that game or player page.
- Support quick keyboard use on desktop (shortcut to open, Escape to close) and a comfortable thumb target on phones.

**Non-goals:**

- Folding docs/help search into the live betting search overlay.
- Changing how the analyzer grades picks, orders results, or fetches odds (search only queries cached data).
- Replacing in-game market category tabs or the game switcher.

## Decision

Replace the disparate slip-building and board search bars with a single header-level search trigger that opens one
shared search overlay backed by a single server-rendered endpoint. Keeping search in the global chrome gives people one
familiar place to look up any game, player, or line while freeing prime vertical space on the slip-building screen.

### Before

```mermaid
flowchart TD
  SLIP["Slip building screen"] --> INLINE["Prominent inline search bar"]
  BOARD["Game board view"] --> BFILTER["Separate board search box"]
  OTHER["Home, Record Book, other tabs"] --> NONE["No quick search access"]
  INLINE --> PICKQ["Slip-specific search endpoint"]
  BFILTER --> LOCAL["Local view filter"]
```

### After

```mermaid
flowchart TD
  HEADER["Global top header"] --> TRIGGER["Search button / compact bar"]
  TRIGGER --> OVERLAY["Shared search overlay"]
  OVERLAY --> UNIFIED["Unified search endpoint"]
  UNIFIED --> GAMES["Games"]
  UNIFIED --> PLAYERS["Players"]
  UNIFIED --> LINES["Lines (price + hit chance %)"]
  SLIP["Slip building screen"] -.->|"inline search removed"| MORE["More room for games and picks"]
```

**Why this beats alternatives:** Keeping a smaller inline search bar inside slip building still wastes header space on
phones and leaves other tabs without search. A full client-side search index would duplicate cached database state and
drift from server-rendered prices and hit chances.

**Complexity (`medium`):** This coordinates global header layout, phone and desktop interaction patterns, removal of
existing screen-specific search inputs and form dependencies, and one unified server query across games, players, and
lines.

**Risk (`medium`):** Moving search into the global header touches every screen and replaces existing pick-flow state
wiring, where template and interaction checks cover server responses but not every phone-width focus or keyboard edge
case.

**Philosophy check:** It helps friends find games, players, and lines faster with less clutter on a phone, without
nudging anyone to bet more or bigger. Every line result keeps its hit chance as a percent beside the price, and it
introduces no new gambling terms or claims about beating Vegas.
