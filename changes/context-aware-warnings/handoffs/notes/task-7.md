## Done

- Added normalized `team` to `rosterLookupEntry` in `internal/eval/loader.go` and populated it in `indexRosterPlayers`.
- Updated `buildCanonicalLegs` in `internal/eval/loader.go` to backfill empty `team` from the matched roster entry when `market != "TOTAL"`, `entry.team != ""`, and `entry.team` matches the game's home or away team, before building `canonicalKey`.
- Added an empty-team fallback in `lookupQuoteHold` (`internal/eval/loader.go`) so backfilled legs still resolve quote hold from quotes keyed with `Team: ""`.
- Added regression tests in `internal/eval/loader_internal_test.go` covering Parlay/Odds API prop deduplication, non-game team exclusion, `TOTAL` empty-team preservation, `lookupQuoteHold` fallback and precedence, and `same_team`/`opp` pair classification in `buildPairDiscovery`.

## Deviations

Placed the regression tests in `internal/eval/loader_internal_test.go` (`package eval`) instead of `internal/eval/eval_test.go` (`package eval_test`), following the repository's `*_internal_test.go` convention so unexported `buildCanonicalLegs` and `lookupQuoteHold` can be tested directly.

## Open issues

None.

## Next-phase notes

Task 8 can now switch `buildPairDiscovery` (`internal/eval/pairs.go`) and `buildLinterCorrelations` (`internal/eval/eval.go`, including `LintYellow`) to empirical marginal baselines `HitA * HitB` with fallback to `expectedSum / n` when `indep` is `0` or `1`.
