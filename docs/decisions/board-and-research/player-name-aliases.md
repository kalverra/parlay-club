---
id: adr-player-name-aliases
title: Match sportsbook player names via nflverse aliases
type: decision
summary: Index alternate player names from the nflverse player directory and use them as a collision-safe fallback during player resolution so nickname and legal-name mismatches still link to ESPN stats.
area: board-and-research
touched:
    - internal/db
    - internal/db/migrations
    - internal/ingest/nflverse
    - internal/refresh
    - internal/replay
    - internal/sandbox
    - internal/web
related:
    - data-refresh
    - data-sources
    - sandbox-replay
    - schema
closed: "2026-12-05"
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

## Overview

```mermaid
flowchart LR
  CSV["nflverse players.csv<br/>(display, legal, common, football names)"] -->|"syncNFLverse"| ALIAS_TBL["nflverse_player_aliases<br/>(espn_id, norm_name)"]
  ALIAS_TBL -->|"when aliases change"| BACKFILL["BackfillCanonicalPlayers<br/>(reconcile unlinked odds & slip legs)"]
  ODDS["Sportsbook player name"] --> CACHE["1. player_matches cache<br/>(manual=1 wins; manual=0 collision-checked)"]
  CACHE -->|"miss"| ROSTER["2. Exact roster_players<br/>(norm_name)"]
  ROSTER -->|"miss or ambiguous"| ALIAS_RES["3. WithAliases fallback<br/>(nflverse_player_aliases -> roster_players)"]
  ALIAS_RES -->|"unique in matchup / team hint"| LINKED["Linked ESPN athlete<br/>(live team, position, headshot, stats)"]
  ALIAS_RES -->|"ambiguous or miss"| UNLINKED["Unlinked bet"]
```

## Consequences

- **Easier:** Sportsbook props using legal, common, or football first names automatically link to canonical ESPN athletes and render full player research without manual overrides or extra paid API calls.
- **Easier:** New rookies and name variants arrive automatically on the free `nflverse` sync, and existing unlinked odds and open slip legs reconcile immediately when aliases change.
- **Harder:** Store-backed resolver call sites must preload `nflverse_player_aliases` alongside `roster_players`, and collision checks must account for ambiguity across both exact roster names and aliases.
- **Revisit:** `UpsertNFLversePlayerAliases` only inserts and updates rows without pruning removed aliases from older `players.csv` snapshots; revisit adding sync-time pruning if stale aliases cause ambiguity.

## Alternatives considered

- **Fuzzy or edit-distance string matching:** Rejected because arbitrary string similarity risks linking the wrong athlete, whereas `nflverse` aliases map to verified ESPN IDs.
- **Static nickname lookup table:** Rejected because a curated table requires manual updates for rookies and roster turnover, while `nflverse` already provides these columns on the free sync.
- **Writing aliases directly into `player_matches` during `nflverse` sync:** Rejected because `nflverse` `latest_team` can lag mid-season trades compared to ESPN's live roster; joining `nflverse_player_aliases` against `roster_players` at resolution time keeps team, position, and headshot data authoritative.
- **Adding aliases as a required parameter to `NewBatchPlayerResolver`:** Rejected to avoid breaking existing unit tests; an optional `WithAliases` method lets every store-backed caller opt in cleanly.

## Implementation notes

- `refresh.Service` holds `*db.Store` without direct access to the unexported writer `*sql.DB`, so `(*db.Store).BackfillCanonicalPlayers` was exposed as a wrapper around the transactional backfill.
- `BatchPlayerResolver.WithAliases` ignores aliases whose `espn_id` is absent from the preloaded `roster_players` slice, preventing matches against off-roster or retired players.
- When an alias resolves only via a team hint across multiple candidates, `BatchPlayerResolver` skips writing a `manual = 0` cache entry in `player_matches` so future untagged lookups are not poisoned.
- Aliases shared by multiple players in the same matchup fail closed and leave the prop unlinked rather than guessing.

## Follow-ups

- Prune `nflverse_player_aliases` rows absent from the latest `players.csv` during `syncNFLverse` if stale aliases accumulate and cause matchup ambiguity.
