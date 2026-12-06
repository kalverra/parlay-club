---
slug: player-search-and-lines-page
status: designed
created: "2026-12-05"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T18:36:53Z"
area: board-and-research
complexity: medium
risk: medium
---

# Offensive player autofill search and player lines page

## Context

Most of the time, someone opening search already has a specific offensive player in mind—a quarterback, running back,
wide receiver, tight end, or kicker they want to put in a parlay. Today, neither search surface is built for that:

- **Pick board search** filters the game slate down to matching game cards. It shows no suggestions as you type, and
  tapping the result opens the full game page, where you still have to scan through game chrome, category tabs, and
  other markets to reach that player's lines.
- **Research search** filters a flat feed of individual bet cards alongside a long, unsearchable player dropdown.
  Selecting a player filters the feed and appends a stats sheet below rather than opening a focused page of all their
  lines.
- Both surfaces weight teams, venues, defensive roster players, and markets the same as offensive skill players with
  active props.

## Goals and non-goals

Goals:

- Add live autofill suggestions to search on both the pick board and the Research tab, updating as you type from cached
  rosters, player name aliases, and stored odds with zero paid API calls.
- Optimize suggestion ranking for offensive skill players (`QB`, `RB`, `WR`, `TE`, `K`) with upcoming lines, showing
  enough identity at a glance (portrait or initials, name, position, team, matchup, and available line count) to tap in
  one step on a phone.
- Add a dedicated player lines page that shows every upcoming line for that player in one place—grouped cleanly by
  market with pricing, Price tags, inline Research previews, and direct pick or add-to-slip actions—instead of sending
  people to the full game page.
- Let people load a player's game props right from the player lines page when that game has not been fetched yet, using
  the existing per-game prop cache and credit floors.
- Keep plain search submission working for teams, matchups, and market keywords, with matching games available as
  secondary autofill options below offensive players.

Non-goals:

- Fuzzy typo correction or an external search engine; normalized prefix and substring matching over cached names and
  nflverse aliases is enough.
- Replacing the game-first pick board or the slate-wide Research explorer; both stay intact for browsing by game,
  category, or grade.
- Adding new paid odds or prop fetches on keystrokes; typing always reads local SQLite data only.
- Building a historical or cross-season player profile; the player lines page is scoped to the active week's upcoming
  slate.

## Decision

Add a server-rendered, offensive-player-first autofill dropdown to both search bars and route player selections to a
dedicated player lines page that gathers all of that player's upcoming props, previews, and pick actions in one view.

### Before

```mermaid
flowchart LR
  TYPE["Type player name<br/>in Pick board or Research"] --> FILTER["Filter game cards<br/>or flat bet list"]
  FILTER -->|"no live suggestions"| TAP["Tap game card<br/>or scroll player dropdown"]
  TAP --> GAME["Full game page<br/>or filtered explorer feed"]
```

### After

```mermaid
flowchart LR
  TYPE["Type player name<br/>Pick board or Research"]
  AUTO["Live autofill dropdown<br/>1. Offensive players w/ lines<br/>2. Other offensive players<br/>3. Matching games"]
  PLAYER["Dedicated player lines page<br/>all props, grades, previews, pick/add"]
  FALLBACK["Game detail<br/>or filtered board / explorer"]
  GAMELINK["Link to full game page<br/>& player research"]

  TYPE -->|"debounced local query<br/>(zero paid calls)"| AUTO
  AUTO -->|"tap player"| PLAYER
  AUTO -->|"tap game or submit"| FALLBACK
  PLAYER -.->|"optional"| GAMELINK
```

A lightweight server-rendered HTMX autofill beats a native HTML `<datalist>` because `<datalist>` renders inconsistently
on mobile browsers, cannot display portraits, team/position context, or line counts, and cannot navigate straight to a
player page on tap. It also beats shipping the full slate's roster and prop index as client JSON, keeping phone page
loads small and matching the rest of the app's HTMX architecture. A dedicated player lines page beats deep-linking into
a pre-filtered game page because it drops game-level chrome, works the same whether entered from a slip's pick board or
from Research, and gives every player a clean, bookmarkable URL for all of their lines.

- **Complexity (`medium`):** Coordinating cached player ranking across rosters, aliases, and dual-book odds while
  sharing pick/swap/dock state (in slip context) and add-to-slip/preview state (in research context) on a new player
  view spans multiple packages and view contracts without duplicating pricing or grading logic.
- **Risk (`medium`):** Changes sit directly on the primary pick-board and Research search paths and introduce mobile
  typeahead focus and keyboard/tap interactions that Go tests only partially cover, though a bug disrupts browsing
  rather than risking data loss or paid-API credit leaks.
