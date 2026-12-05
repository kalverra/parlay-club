# Close-out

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
