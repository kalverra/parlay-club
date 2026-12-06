---
id: adr-player-search-and-lines-page
title: Offensive player autofill search and player lines page
type: decision
summary: Add a server-rendered, offensive-player-first autofill dropdown to both search bars and route player selections to a dedicated player lines page that gathers all of that player's upcoming props, previews, and pick actions in one view.
area: board-and-research
touched:
    - internal/board
    - internal/web
    - web/static
    - web/templates
related:
    - data-refresh
    - routes
    - slips
closed: "2026-12-06"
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

## Overview

```mermaid
flowchart LR
  INPUT["Type in Pick or Research search<br/>(delegated combobox + hx-preserve listbox)"]
  SUGGEST["150ms debounced HTMX GET<br/>/slips/{id}/pick/suggest or /research/suggest"]
  RANK["SQLite ranking: 1. Offensive w/ lines<br/>2. Unloaded offensive 3. Other players<br/>4. Matching games"]
  PLAYER["Dedicated player lines page<br/>(/slips/{id}/pick/players/{id} or /players/{id})"]
  SLIP["Slip context: pick-line-group (from=board)<br/>+ pick-dock, swap, tray"]
  RES["Research context: paired line cards<br/>+ /bets/add-sheet"]
  LOAD["Unloaded game: POST /players/{id}/props<br/>SyncGameProps -> #player-lines-body"]
  FALLBACK["Game detail or filtered board / explorer"]

  INPUT -->|"zero paid API calls"| SUGGEST
  SUGGEST --> RANK
  RANK -->|"tap player"| PLAYER
  RANK -->|"tap game or submit"| FALLBACK
  PLAYER --> SLIP
  PLAYER --> RES
  PLAYER -->|"Load props"| LOAD
```

## Consequences

- **Easier:** Reaching all upcoming lines for an offensive player from either Pick or Research in one tap, including
  `nflverse_player_aliases` matches, with zero paid API calls while typing.
- **Easier:** Picking, swapping, and adding legs from a player view without new mutation branches, because slip-scoped
  pages reuse `pick-line-group` (`from=board`) and `pick-dock` while standalone pages reuse `GET /bets/add-sheet`.
- **Easier:** Keeping suggestion ranking, line counts, and player-page grouping aligned across both surfaces through
  shared read-only helpers in `internal/board`.
- **Harder:** Editing the Pick or Research search bars requires keeping `hx-preserve` on the suggestion listboxes and
  avoiding `blur`-based dismissal in `web/static/app.js` so HTMX swaps and mobile taps do not race.
- **Revisit:** `docs/reference/routes.md` uses a `max_lines: 690` budget override to fit the new routes and has little
  headroom left.
- **Revisit:** Normalized prefix and substring matching over cached names and aliases; revisit if user typos become a
  frequent miss.

## Alternatives considered

- **Native `<datalist>` autocomplete:** Rejected because mobile browsers render it inconsistently, it cannot show
  portraits, team/position context, or line counts, and tapping an option cannot navigate directly to a player page.
- **Client-side JSON roster and prop index:** Rejected because sending the week's rosters, aliases, and prop counts on
  every page load bloats mobile HTML and duplicates Go normalization and alias matching in JavaScript.
- **Pre-filtered game page (`?player=` on pick detail):** Rejected because it keeps game-level chrome in the way,
  overloads `pick-detail` with a second layout mode, and does not give Research or bookmarks a unified player URL.

## Implementation notes

- All three phases shipped without deviations from the design; `docs/reference/routes.md` needed a `max_lines: 690`
  front-matter override to pass `good-vibes docs lint`.
- Typing and browsing never call paid odds or prop APIs. Players on games with no cached props appear with a
  `"Load props"` hint and require an explicit tap on **Load props** (`POST /players/{playerID}/props`) to invoke
  `SyncGameProps`.
- `BuildPlayerLines` marks a player `NotFound` when their team has no game in the scoped `Games` slice (such as a bye
  week or a game outside a slip's schedule), so those URLs return `404`.
- Player matching checks canonical names and `nflverse_player_aliases` only, never team names, so team queries surface
  matching games instead of flooding the dropdown with roster players.
- Go tests verify ranking, alias resolution, scope enforcement, zero-refresher guarantees, and ARIA/`hx-preserve`
  markup, while real-device touch and keyboard behavior relies on the delegated `[data-search-combobox]` controller in
  `web/static/app.js`.

## Follow-ups

- Split `docs/reference/routes.md` into surface-focused reference docs (such as Pick, Research, and Slips) and remove
  its `max_lines: 690` budget override.
