# Design: Match sportsbook player names via nflverse aliases

## Context

Canonical player resolution runs through `db.BatchPlayerResolver` (`internal/db/canonical_players.go`), which is
constructed from preloaded `roster_players` and `player_matches` rows and called from five places:

- `internal/db/players.go` (`Store.ResolvePlayerMatch`)
- `internal/db/canonical_backfill.go` (`BackfillCanonicalPlayers`)
- `internal/refresh/research.go` (`Service.newBatchPlayerResolver`, during prop sync)
- `internal/web/research.go` (game research match inspection)
- `internal/replay/replay.go` (archive replay)

Once odds rows are canonicalized in SQLite (`odds.player_name` rewritten to `roster_players.full_name`), downstream
board and research views (`internal/board/board.go` `matchPlayer`, `internal/web/research.go`) match by exact normalized
ESPN roster name and `player_id`.

Meanwhile, `internal/ingest/nflverse/players.go` already fetches `/players/players.csv` on every free `syncNFLverse`
pass (`internal/refresh/nflverse.go`), and `internal/ingest/nflverse/client.go` already provides `parseCSVWithOptional`.
Today `parsePlayers` only reads `gsis_id`, `pfr_id`, `espn_id`, `display_name`, `latest_team`, and `position`,
discarding `first_name`, `common_first_name`, `football_name`, and `last_name` even though those columns are present in
the downloaded CSV (for example, `Chig Okonkwo` carries `first_name = Chigoziem`, `common_first_name = Chig`,
`football_name = Chigoziem`, `last_name = Okonkwo`, `espn_id = 4360635`).

## Approach

### Data model

Add a dedicated `nflverse_player_aliases` table in migration `0028_player_name_aliases.sql` keyed by
`(espn_id, norm_name)` with a secondary index on `norm_name`.

```mermaid
erDiagram
  ROSTER_PLAYERS {
    text athlete_id PK
    text team
    text full_name
    text norm_name
  }
  NFLVERSE_PLAYER_IDS {
    text espn_id PK
    text gsis_id
    text pfr_id
    text updated_at
  }
  NFLVERSE_PLAYER_ALIASES {
    text espn_id PK
    text norm_name PK
    text updated_at
  }
  PLAYER_MATCHES {
    text odds_name PK
    text team PK
    text espn_athlete_id
    int manual
  }
  ROSTER_PLAYERS ||--o{ NFLVERSE_PLAYER_ALIASES : "espn_id = athlete_id"
  ROSTER_PLAYERS ||--o{ PLAYER_MATCHES : "espn_athlete_id = athlete_id"
  NFLVERSE_PLAYER_IDS ||--o{ NFLVERSE_PLAYER_ALIASES : "espn_id"
```

Keeping aliases in their own table (rather than a delimited column on `nflverse_player_ids`) allows indexed lookup by
`norm_name` or `espn_id` and keeps `nflverse_player_ids` focused on external ID crosswalks.

### Ingestion and alias derivation

In `internal/ingest/nflverse/players.go`, switch `parsePlayers` to `parseCSVWithOptional` with optional columns
`first_name`, `common_first_name`, `football_name`, and `last_name`, populating matching fields on `nflverse.Player`.
Using optional columns preserves compatibility with minimal test CSV fixtures that omit them.

In `internal/refresh/nflverse.go`, `buildNFLversePlayerAliases(players, now)` generates candidate full names for each
player with a non-empty `ESPNID`:

- `p.DisplayName`
- `p.FirstName + " " + p.LastName` (when both are non-empty)
- `p.CommonFirstName + " " + p.LastName` (when both are non-empty)
- `p.FootballName + " " + p.LastName` (when both are non-empty)

Each candidate is normalized through `db.NormalizePlayerName`, deduplicated per `(espn_id, norm_name)`, and upserted in
the same transaction as `UpsertNFLversePlayerIDs` via `Store.UpsertNFLversePlayerAliases`. When `aliasChanged` is true,
`syncNFLverse` runs `db.BackfillCanonicalPlayers` after committing the nflverse transaction so existing unlinked cached
odds and open slip legs reconcile immediately without waiting for another odds fetch.

### Resolution and collision safety

Add `WithAliases(aliases []NFLversePlayerAlias) *BatchPlayerResolver` to `db.BatchPlayerResolver` in
`internal/db/canonical_players.go`. `WithAliases` resolves each alias's `ESPNID` against the already-loaded
`r.rosterByAthleteID` map and populates `r.aliasByNorm[normName]` (deduplicated by `AthleteID`), ignoring aliases for
retired or off-roster players not present in `roster_players`.

```mermaid
flowchart TD
  IN["ResolvePlayer(rawName, team, home, away)"] --> NORM["StripPlayerTag + NormalizePlayerName"]
  NORM --> CACHE["1. matchFromCache<br/>(manual=1 always wins; manual=0 refuses ambiguous roster/alias collisions)"]
  CACHE -->|"hit"| LINKED["Return canonical RosterPlayer"]
  CACHE -->|"miss"| ROSTER["2. matchFromRoster<br/>(exact roster_players.norm_name)"]
  ROSTER -->|"unique hit"| LINKED
  ROSTER -->|"miss or ambiguous"| ALIAS["3. matchFromAlias<br/>(nflverse_player_aliases -> rosterByAthleteID)"]
  ALIAS -->|"unique hit in matchup / team hint"| LINKED
  ALIAS -->|"miss or ambiguous"| UNLINKED["Return unlinked + unifySpelling"]
```

Collision and caching invariants:

- **Roster precedes alias:** Exact normalized roster matches (`matchFromRoster`) always run before `matchFromAlias`. An
  alias never overrides an exact roster match on the matchup.
- **Matchup and team-hint scoping:** `matchFromAlias` applies the exact same `hasGame` (`homeTeam`/`awayTeam`) and
  `preferTeam` filtering as `matchFromRoster` and requires `len(candidates) == 1` (or `len(hinted) == 1` when
  `preferTeam != ""`). Two players in the same matchup sharing an alias leave the row unlinked rather than guessing.
- **Safe auto-caching:** When `matchFromAlias` links a player, it only records a `manual = 0` row in `r.newMatches` when
  `len(r.rosterByNorm[norm]) == 0 && len(r.aliasByNorm[norm]) <= 1`, preventing a team-hinted alias resolution from
  poisoning future untagged lookups.
- **Manual precedence:** `matchFromCache` continues to prefer `manual = 1` rows above everything else. When checking
  non-manual cache rows with `preferTeam == ""`, refusal also checks whether multiple matchup players share `norm`
  across roster + alias candidates.

Store-backed callers (`Store.ResolvePlayerMatch`, `BackfillCanonicalPlayers`, `refresh.Service.newBatchPlayerResolver`,
`web` game research, and `replay`) load aliases for the loaded roster athlete IDs via
`Store.NFLversePlayerAliasesForESPNIDs` (or `loadNFLversePlayerAliasesTx` inside `BackfillCanonicalPlayers`) and pass
them to `WithAliases`.

### Rejected alternatives

- **Requiring aliases in `NewBatchPlayerResolver` signature:** Breaking the two-argument constructor would churn every
  existing unit test that does not exercise aliases. A fluent `WithAliases(...)` method keeps existing callers working
  while letting every store-backed path opt in cleanly.
- **Storing aliases in `player_matches` directly during nflverse sync:** `nflverse` knows a player's `latest_team`,
  which can lag mid-season trades compared to ESPN's live roster. Storing aliases keyed by `espn_id` and joining against
  `roster_players` at resolution time guarantees the linked player's current ESPN team, position, and headshot are
  always authoritative.

## Verification

- **End-to-end alias resolution:** Seed `roster_players` with `Chig Okonkwo` (`4360635`, `WSH`) and an unlinked cached
  odds row for `Chigoziem Okonkwo`; run `syncNFLverse` against `testdata/players.csv` and verify the odds row is
  canonicalized to `Chig Okonkwo` (`WSH`), `player_matches` caches the link, and `/research/bet` renders the player
  portrait, `TE` position, and `Player research` panel.
- **Collision safety:** Two athletes in the same matchup (or same team) sharing an alias leave untagged odds unlinked,
  while a valid team hint resolves the intended player without writing an unsafe `manual = 0` cache entry.
- **Manual override precedence:** A `manual = 1` row in `player_matches` continues to win over both exact roster and
  alias matches.
- **Idempotency & sandbox reset:** Re-running `UpsertNFLversePlayerAliases` and `BackfillCanonicalPlayers` reports no
  changes on the second run; `sandbox.Reset` clears `nflverse_player_aliases`.
- **Standard checks:** `go test -short ./...`, `go test -short -race ./...`, and `golangci-lint run ./...` pass cleanly.

## Risks

- **Stale aliases on name changes:** `UpsertNFLversePlayerAliases` only inserts/updates rows, so an old alias from a
  previous `players.csv` stays in SQLite unless pruned. Because aliases only match players currently in `roster_players`
  and require a unique matchup candidate, a leftover alias has minimal blast radius; if needed later, a sync can prune
  aliases absent from the latest `players.csv`.
- **Backfill lock duration on sync:** Running `BackfillCanonicalPlayers` after `syncNFLverse` acquires a SQLite write
  transaction, but it only fires when `aliasChanged` is true (typically once on initial deploy and rarely thereafter as
  rookies are added).
- **Ambiguous common nicknames:** Short nicknames (e.g., two `Mike`s with the same last name in one game) could collide;
  requiring a unique candidate within the game matchup fails closed to unlinked rather than mislinking.

## TODO

### Phase 1: Parse and store nflverse player name aliases

Complexity: low (extends existing CSV parser and SQLite upsert pattern in `internal/ingest/nflverse` and `internal/db`
with no cross-package state transitions)

Risk: low (additive schema migration and optional CSV columns backed by deterministic unit and migration tests)

- [x] Extend `nflverse.Player` and `parsePlayers` in `internal/ingest/nflverse/players.go` using `parseCSVWithOptional`
      to read `first_name`, `common_first_name`, `football_name`, and `last_name`, with unit tests against
      `testdata/players.csv` verifying `Chig Okonkwo` / `Chigoziem` fields and backward compatibility when optional
      columns are absent.
- [x] Add migration `internal/db/migrations/0028_player_name_aliases.sql` creating `nflverse_player_aliases` and
      `idx_nflverse_player_aliases_norm`, implement `NFLversePlayerAlias`, `UpsertNFLversePlayerAliases`, and
      `NFLversePlayerAliasesForESPNIDs` in `internal/db/nflverse.go`, update `internal/db/migrate_test.go`,
      `internal/sandbox/reset.go`, and `docs/reference/schema.md`, and add idempotency and query tests in
      `internal/db/nflverse_test.go`.

### Phase 2: Add collision-safe alias fallback to canonical player resolution

Complexity: medium (extends `BatchPlayerResolver` precedence, collision checks, and cache-safety invariants across
`canonical_players.go`, `players.go`, and `canonical_backfill.go`)

Risk: medium (a wrong collision rule could link a prop to the wrong athlete; deterministic unit and backfill tests cover
nickname linking, matchup collisions, and manual-override precedence)

- [x] Add `WithAliases([]NFLversePlayerAlias)` and `matchFromAlias` to `db.BatchPlayerResolver` in
      `internal/db/canonical_players.go` (preserving manual-match and exact-roster precedence, matchup/team-hint
      scoping, unique-candidate collision refusal, and safe `manual = 0` caching), and add unit tests in
      `internal/db/players_test.go`.
- [x] Load `nflverse_player_aliases` in `Store.ResolvePlayerMatch` (`internal/db/players.go`) and
      `BackfillCanonicalPlayers` (`internal/db/canonical_backfill.go`) and add backfill tests verifying unlinked
      nickname/legal-name odds and slip legs canonicalize cleanly and idempotently.

### Phase 3: Sync aliases in nflverse refresh and wire resolver callers

Complexity: medium (coordinates alias derivation and post-sync backfill in `internal/refresh/nflverse.go` alongside
alias loading in refresh, web, and replay callers)

Risk: medium (touches live refresh transaction boundaries and multiple resolver call sites; end-to-end refresh and web
research tests verify unlinked props populate full player research after sync)

- [x] Derive and upsert `[]db.NFLversePlayerAlias` in `internal/refresh/nflverse.go` (`syncNFLverse`), trigger
      `db.BackfillCanonicalPlayers` when `aliasChanged` is true, and add tests in `internal/refresh/nflverse_test.go`
      verifying an unlinked `Chigoziem Okonkwo` prop reconciles to `Chig Okonkwo` (`4360635`) on sync.
- [x] Load aliases for roster athlete IDs in `internal/refresh/research.go`, `internal/web/research.go`, and
      `internal/replay/replay.go`, update `docs/concepts/persistence.md` (if it describes player identity resolution),
      and add an end-to-end test verifying `/research/bet` renders full player research for an alias-matched prop.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
