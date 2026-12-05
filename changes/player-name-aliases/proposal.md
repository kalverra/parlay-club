---
slug: player-name-aliases
status: implementing
created: "2026-12-05"
summary: Index alternate player names from the nflverse player directory and use them as a collision-safe fallback during player resolution so nickname and legal-name mismatches still link to ESPN stats.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T16:24:01Z"
area: board-and-research
complexity: medium
risk: medium
---

# Match sportsbook player names via nflverse aliases

## Context

Sportsbooks often publish a player's legal first name or common nickname when ESPN's roster uses the other form. For
example, sportsbooks list **Chigoziem Okonkwo**, while ESPN's roster and nflverse weekly stats store **Chig Okonkwo**.

Today, automatic player matching only checks exact normalized full names (stripping punctuation, accents, and
generational suffixes like `Jr.` or `II`) against the cached ESPN roster and prior player matches. When a sportsbook
name uses a different first-name form, matching fails and the bet stays unlinked.

An unlinked prop loses almost all of its research value: the bet research page drops the player's headshot, position,
last-5 game log, hit-rate chart, snap/usage stats, and player-level line drivers, leaving only book prices and game
weather.

## Goals and non-goals

Goals:

- Automatically link sportsbook player names that differ from ESPN's display name by legal first name, common first
  name, or football name, using the free nflverse player directory already synced by the app.
- Reconcile existing unlinked cached odds and open slip legs once aliases are available so affected players populate
  without manual intervention.
- Keep manual player matches authoritative and preserve collision safety when two players share an alias.
- Require zero extra paid API calls.

Non-goals:

- Fuzzy or edit-distance string matching across arbitrary typos.
- Maintaining a hand-curated static nickname table.
- Changing how sportsbook names are displayed once linked to a canonical roster player.

## Decision

Index alternate player names from the nflverse player directory alongside each player's ESPN ID and use them as a
collision-safe fallback in canonical player resolution after cached matches and exact roster-name matches.

### Before

```mermaid
flowchart LR
  ODDS["Sportsbook prop name<br/>(e.g. Chigoziem Okonkwo)"] --> CACHE["Cached player matches"]
  CACHE -->|"miss"| ROSTER["Exact normalized<br/>ESPN roster name"]
  ROSTER -->|"miss (Chig Okonkwo)"| UNLINKED["Unlinked bet<br/>(no stats, headshot, or drivers)"]
```

### After

```mermaid
flowchart LR
  ODDS["Sportsbook prop name<br/>(e.g. Chigoziem Okonkwo)"] --> CACHE["Cached player matches"]
  CACHE -->|"miss"| ROSTER["Exact normalized<br/>ESPN roster name"]
  ROSTER -->|"miss"| ALIAS["nflverse name aliases<br/>(legal / common / football name)"]
  ALIAS -->|"unique roster match"| LINKED["Linked ESPN athlete<br/>(full stats, chart, drivers)"]
  ALIAS -->|"ambiguous or miss"| UNLINKED["Unlinked bet"]
```

Reusing the nflverse player directory beats fuzzy string matching because every alias is backed by a verified ESPN ID
from an authoritative NFL roster feed, avoiding false positives between similarly named players. It beats a static
hardcoded nickname map because new rookies and roster changes arrive automatically on the existing free nflverse sync.
Keeping exact roster matches and manual overrides ahead of alias lookups ensures existing behavior and manual fixes
never regress.

- **Complexity (`medium`):** The change coordinates across nflverse ingestion, local storage, canonical player
  resolution, and backfill while enforcing collision safety and manual-match precedence across packages.
- **Risk (`medium`):** A bad alias rule could link a prop to the wrong athlete, corrupting displayed stats and grading;
  deterministic unit tests over real nflverse and ESPN roster fixtures cover collision cases, though newly seen
  sportsbook spellings are only observed against live feeds.
