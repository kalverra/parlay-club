## Done

- Added `Game.Started` in `internal/analyzer/analyzer.go`, set it in `GameFromDB` (`game.Status != "" && game.Status != db.GameScheduled`), and skipped `MergeGameInjuries` in `loadSignals` when `converted.Started` is true.
- Added pre-kickoff Yellow `injured_player` (Out, IR, Injured Reserve, Doubtful; grouped per player per game; matches by athlete ID or case-insensitive name across `leg.Team` or all teams when empty) and Yellow `weather_over` (outdoor games with 18+ mph wind, 28+ mph gusts, 0.15+ in rain, or freezing precip on passing, receiving, kicking, or total Overs; grouped per game) in `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`.
- Updated `internal/board/optimizer.go` so `countLintStacksAndYellows` recognizes `quiet_game_stack` and `dog_passing_stack`, `precomputeLintMasks` tracks `itemYellow` per pool item and subtracts it from `pairYellow`/`slipYellow`, and `leafPairCounts` adds `itemYellow[ia]` once per chosen leg.
- Added unit, copy, signal, and optimizer tests in `internal/analyzer/lint_test.go`, `internal/analyzer/lint_copy_test.go`, `internal/analyzer/signals_test.go`, and `internal/board/optimizer_internal_test.go`.
- Updated `GLOSSARY.md` (`## Construction linter`), `docs/concepts/analyzer.md` (trimmed to stay within the 305-line budget), and `docs/reference/analyzer-rules.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 4 can now backfill missing prop `Team` from `rosterLookupEntry` inside `buildCanonicalLegs` in `internal/eval/loader.go` (with empty-team fallback in `lookupQuoteHold`) and switch `buildPairDiscovery` and `buildLinterCorrelations` (including `LintYellow`) to empirical marginal baselines `HitA * HitB`.
