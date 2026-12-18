## Done

- Added `wantsQuietGame`, `totalOverContradictionMatches`, `quietGameStackMatches`, and `dogPassingMatches` in `internal/analyzer/correlation.go` and the `dogPassingSpread` constant in `internal/analyzer/rules.go`.
- Wired Red `total_over_contradiction` (suppressing double-fires when every qualifying leg is a `TEAM_TOTAL` `UNDER` already caught by `book_refuses`), Yellow `receiver_cluster` (2+ distinct same-team receivers' Overs without a same-team QB passing Over), Green `quiet_game_stack` (passing Under + different same-team receiver Under, folding in same-game `TOTAL` `UNDER` when present), and Green `dog_passing_stack` (`+6.5+` underdog spread + same-team passing/receiving yards Over) into `internal/analyzer/lint.go` and `internal/analyzer/catalog.go`.
- Updated `internal/analyzer/lint_copy_test.go` and added unit tests for all four rules in `internal/analyzer/lint_test.go`.
- Documented the four new codes in `docs/concepts/analyzer.md` (trimming redundant inline backticks and prose to stay within line and span budgets) and `docs/reference/analyzer-rules.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 6 should add `Game.Started` pre-kickoff gating in `internal/analyzer/analyzer.go` and `internal/analyzer/signals.go`, add Yellow `injured_player` and `weather_over`, and update `internal/board/optimizer.go` so `quiet_game_stack` and `dog_passing_stack` are counted as Green stacks alongside single-leg Yellows.
