# Phase 3: Phase 3: Add new findings, pre-kickoff gating, and optimizer parity

## Done

### Task 5: Add Red `total_over_contradiction` (suppressing double-fires with `book_refuses`…

- Added `wantsQuietGame`, `totalOverContradictionMatches`, `quietGameStackMatches`, and `dogPassingMatches` in `internal/analyzer/correlation.go` and the `dogPassingSpread` constant in `internal/analyzer/rules.go`.
- Wired Red `total_over_contradiction` (suppressing double-fires when every qualifying leg is a `TEAM_TOTAL` `UNDER` already caught by `book_refuses`), Yellow `receiver_cluster` (2+ distinct same-team receivers' Overs without a same-team QB passing Over), Green `quiet_game_stack` (passing Under + different same-team receiver Under, folding in same-game `TOTAL` `UNDER` when present), and Green `dog_passing_stack` (`+6.5+` underdog spread + same-team passing/receiving yards Over) into `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`.
- Updated `internal/analyzer/lint_copy_test.go` and added unit tests for all four rules in `internal/analyzer/lint_test.go`.
- Documented the four new codes in `docs/concepts/analyzer.md` (trimming redundant inline backticks and prose to stay within line and span budgets) and `docs/reference/analyzer-rules.md`.

### Task 6: Add `Game.Started` pre-kickoff gating in `internal/analyzer/analyzer.go` and…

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

### Task 5

Task 6 should add `Game.Started` pre-kickoff gating in `internal/analyzer/analyzer.go` and `internal/analyzer/signals.go`, add Yellow `injured_player` and `weather_over`, and update `internal/board/optimizer.go` so `quiet_game_stack` and `dog_passing_stack` are counted as Green stacks alongside single-leg Yellows.

### Task 6

Phase 4 can now backfill missing prop `Team` from `rosterLookupEntry` inside `buildCanonicalLegs` in `internal/eval/loader.go` (with empty-team fallback in `lookupQuoteHold`) and switch `buildPairDiscovery` and `buildLinterCorrelations` (including `LintYellow`) to empirical marginal baselines `HitA * HitB`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/analyzer.go`
- `internal/analyzer/catalog.go`
- `internal/analyzer/correlation.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_copy_test.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/rules.go`
- `internal/analyzer/signals.go`
- `internal/analyzer/signals_test.go`
- `internal/board/optimizer.go`
- `internal/board/optimizer_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/reference/analyzer-rules.md, generate 500ms, lint changed: internal/analyzer/lint_test.go, test 2.7s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
