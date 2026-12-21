# Phase 1: Phase 1: Add Yellow same-game parlay linter rule and catalog entry

## Done

### Task 1: Add `same_game_parlay` (`LintYellow`) to `internal/analyzer/lint.go` for games with…

- Added `same_game_parlay` (`LintYellow`) in `internal/analyzer/lint.go` for games with exactly 2 legs on multi-game slates (`len(c.games) > 1`), handing off to `one_game_pile` at 3+ legs and staying quiet on single-game slates.
- Registered `lintSameGameParlay` in `internal/analyzer/catalog.go` (`Catalog()`) with anchor `lint-same_game_parlay`.
- Added unit tests in `internal/analyzer/lint_test.go` covering multi-game 2-leg SGP (including mixed owners and unchanged Parlay grade), 3-leg handoff to `one_game_pile`, 1-game slate quietness, and `Catalog()` registration.
- Added `same_game_parlay` to the copy check in `internal/analyzer/lint_copy_test.go` (`kc-lv` in the fixture already had 2 legs).
- Documented `same_game_parlay` in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

Phase 2 updates `internal/board/highlights.go` and `internal/board/optimizer.go` to default multi-game slates to cross-game builds (`1` leg per game with fallback to `2` on short slates).

## Files touched

- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/catalog.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_copy_test.go`
- `internal/analyzer/lint_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix 100ms, generate 800ms, mod 0s, lint 13.4s, test 4.6s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
