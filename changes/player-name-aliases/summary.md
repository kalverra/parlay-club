---
slug: player-name-aliases
run: 20261205-162730-player-name-aliases
outcome: done
generated: 2026-12-05T17:41:10Z
---

# Run summary: player-name-aliases

## Outcome

- Status: done
- Branch: player-name-aliases
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 6
- Duration: 26m31s
- Cost: $—
- Fresh input tokens: 1390304
- Cache read tokens: 16386044
- Cache write tokens: 0
- Output tokens: 186579

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 14015329 | $— |
| gemini-4-neon-medium | 3947598 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 19m59s | 75% |
| Gate checks | 25s | 2% |
| Review | 3m35s | 14% |
| Other | 2m31s | 9% |

## Phases

### Phase 1: Parse and store nflverse player name aliases

Tasks:

- [x] Extend `nflverse.Player` and `parsePlayers` in `internal/ingest/nflverse/players.go` using `parseCSVWithOptional` to read `first_name`, `common_first_name`, `football_name`, and `last_name`, with unit tests against `testdata/players.csv` verifying `Chig Okonkwo` / `Chigoziem` fields and backward compatibility when optional columns are absent.
- [x] Add migration `internal/db/migrations/0028_player_name_aliases.sql` creating `nflverse_player_aliases` and `idx_nflverse_player_aliases_norm`, implement `NFLversePlayerAlias`, `UpsertNFLversePlayerAliases`, and `NFLversePlayerAliasesForESPNIDs` in `internal/db/nflverse.go`, update `internal/db/migrate_test.go`, `internal/sandbox/reset.go`, and `docs/reference/schema.md`, and add idempotency and query tests in `internal/db/nflverse_test.go`.

Phase totals: 2 checkpoints, 4m46s, $—, 2177079 input / 20490 output / 2035712 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Parse optional nflverse player name fields

- Extended `nflverse.Player` in `internal/ingest/nflverse/players.go` with `FirstName`, `CommonFirstName`,
  `FootballName`, and `LastName`.
- Updated `parsePlayers` to use `parseCSVWithOptional` and `optionalCell` for `first_name`, `common_first_name`,
  `football_name`, and `last_name`.
- Added assertions in `TestPlayersParsesSavedFixture` verifying `Chig Okonkwo` (`00-0037809`) parses `Chigoziem`,
  `Chig`, `Chigoziem`, and `Okonkwo` from `testdata/players.csv`.
- Added `TestPlayersWithoutOptionalNameColumns` in `internal/ingest/nflverse/nflverse_test.go` to verify backward
  compatibility when the optional columns are absent.

### Task 2: Add nflverse_player_aliases migration and store methods

- Added `internal/db/migrations/0028_player_name_aliases.sql` creating `nflverse_player_aliases` keyed by
  `(espn_id, norm_name)` and `idx_nflverse_player_aliases_norm` on `norm_name`.
- Added `NFLversePlayerAlias`, `Store.UpsertNFLversePlayerAliases`, and `Store.NFLversePlayerAliasesForESPNIDs` to
  `internal/db/nflverse.go`.
- Updated `internal/db/migrate_test.go`, `internal/db/migrate_internal_test.go` (`TestMigration0002PreservesData`),
  `internal/sandbox/reset.go`, and `docs/reference/schema.md` for schema version 28 and `nflverse_player_aliases`.
- Added `TestMigration0028PlayerNameAliases` in `internal/db/migrate_test.go` and
  `TestUpsertNFLversePlayerAliasesIdempotentAndQuery` in `internal/db/nflverse_test.go`.

### Phase 2: Add collision-safe alias fallback to canonical player resolution

Tasks:

- [x] Add `WithAliases([]NFLversePlayerAlias)` and `matchFromAlias` to `db.BatchPlayerResolver` in `internal/db/canonical_players.go` (preserving manual-match and exact-roster precedence, matchup/team-hint scoping, unique-candidate collision refusal, and safe `manual = 0` caching), and add unit tests in `internal/db/players_test.go`.
- [x] Load `nflverse_player_aliases` in `Store.ResolvePlayerMatch` (`internal/db/players.go`) and `BackfillCanonicalPlayers` (`internal/db/canonical_backfill.go`) and add backfill tests verifying unlinked nickname/legal-name odds and slip legs canonicalize cleanly and idempotently.

Phase totals: 1 checkpoints, 2m28s, $—, 3142800 input / 38926 output / 2912379 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `WithAliases` and `matchFromAlias` to `db.BatchPlayerResolver`

- Added `WithAliases([]NFLversePlayerAlias)` to `db.BatchPlayerResolver` in `internal/db/canonical_players.go`, mapping
  normalized aliases to preloaded roster players by ESPN athlete ID while ignoring off-roster athletes and deduplicating
  per `(norm, athleteID)`.
- Added `matchFromAlias` and shared candidate filtering/caching helpers (`filterRosterCandidates`,
  `pickRosterCandidate`, `hasAmbiguousMatchupCandidates`, `recordNewMatch`, `resolvedFromRoster`) preserving
  manual-match and exact-roster precedence, matchup/team-hint scoping, unique-candidate collision refusal, and safe
  `manual = 0` caching.
- Added `TestBatchPlayerResolverAliases` in `internal/db/players_test.go` covering alias resolution, exact-roster
  precedence, matchup and same-team collision refusal, off-game scoping, non-manual cache refusal, and `manual = 1`
  precedence.

### Phase 3: Sync aliases in nflverse refresh and wire resolver callers

Tasks:

- [x] Derive and upsert `[]db.NFLversePlayerAlias` in `internal/refresh/nflverse.go` (`syncNFLverse`), trigger `db.BackfillCanonicalPlayers` when `aliasChanged` is true, and add tests in `internal/refresh/nflverse_test.go` verifying an unlinked `Chigoziem Okonkwo` prop reconciles to `Chig Okonkwo` (`4360635`) on sync.
- [x] Load aliases for roster athlete IDs in `internal/refresh/research.go`, `internal/web/research.go`, and `internal/replay/replay.go`, update `docs/concepts/persistence.md` (if it describes player identity resolution), and add an end-to-end test verifying `/research/bet` renders full player research for an alias-matched prop.

Phase totals: 3 checkpoints, 18m48s, $—, 11606505 input / 117767 output / 10671544 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Sync nflverse player aliases and backfill unlinked props

- Added `buildNFLversePlayerAliases` in `internal/refresh/nflverse.go` to normalize and deduplicate `DisplayName`,
  `FirstName + LastName`, `CommonFirstName + LastName`, and `FootballName + LastName` per ESPN ID.
- Updated `syncNFLverse` to upsert `nflverse_player_aliases` inside the nflverse transaction, count alias changes in
  `changed`, and run `Store.BackfillCanonicalPlayers` after commit when `aliasChanged` is true.
- Added `(*db.Store).BackfillCanonicalPlayers` in `internal/db/canonical_backfill.go` so `refresh.Service` can run
  canonical backfill against the store's writer handle.
- Added `TestSyncNFLverseUpsertsAliasesAndReconcilesProps` in `internal/refresh/nflverse_test.go` verifying an unlinked
  `Chigoziem Okonkwo` prop reconciles to `Chig Okonkwo` (`4360635`, `WSH`) on sync and reruns are idempotent.

### Task 6: Wire aliases into research and replay resolvers

- Added `db.RosterAthleteIDs` in `internal/db/canonical_players.go` to extract ESPN athlete IDs from preloaded roster
  slices without duplicating loops across callers.
- Loaded `nflverse_player_aliases` via `NFLversePlayerAliasesForESPNIDs` and passed them to
  `BatchPlayerResolver.WithAliases` in `internal/refresh/research.go`, `internal/web/research.go`, and
  `internal/replay/replay.go`.
- Checked `docs/concepts/persistence.md`; it covers SQLite configuration, Litestream replication, and sandbox
  persistence without describing player identity resolution, so no doc update was needed.
- Added `TestResearchBetAliasMatchedPropRendersFullPlayerResearch` in `internal/web/research_test.go` verifying an
  alias-matched prop (`Chigoziem Okonkwo` -> `Chig Okonkwo`, `4360635`) canonicalizes on backfill, surfaces on
  `/research`, and renders portrait, `TE` position, and `Last 5 Games` context on `/research/bet`.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
