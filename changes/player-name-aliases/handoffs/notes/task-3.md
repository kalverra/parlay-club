## Done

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

## Deviations

None.

## Open issues

None.

## Next-phase notes

`BatchPlayerResolver.WithAliases` is ready for `Store.ResolvePlayerMatch` (`internal/db/players.go`) and
`BackfillCanonicalPlayers` (`internal/db/canonical_backfill.go`) in Task 4.
