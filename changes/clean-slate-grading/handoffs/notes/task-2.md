# Task 2: Construction linter

## Done

- Added `Lint`, `LintFinding`, and `LintSeverity` with every Red, Yellow, and Green rule from the design table, de-duplicated by code and leg set, sorted Red then Yellow then Green and by first leg in slip order.
- Moved the five correlation predicates into `correlation.go`; the old `blowout_passing`, `trailing_rb`, `total_contradiction`, `stack_shootout`, and `stack_clock_drain` warnings now read the same predicates as the linter.
- Extracted combo conflict builders for ineligible and restricted pairs plus team-total contradictions; `book_refuses` and `book_may_refuse` reuse them, and `CheckComboConflict` keeps its signature for the pick board.
- Added `Leg.Position` and filled it from roster positions wherever analyzer legs are built for a slip or board (`FillPositions`, `RowToAnalyzerLeg`, and the board signal assembly).
- Added the glossary term Construction linter, owner-aware finding copy, and tests for every rule, cross-game and cross-team quiet cases, sorting, de-duplication, the same-game note, position fail-soft, and the tone guard.

## Deviations

- `LoadSlipSignals` and `LoadBoardSignals` return games and player stats, not analyzer legs, so the roster position is copied onto legs at the construction point: `analyzerView` calls `FillPositions` with the loader's stats, and board rows already carry `Position` into `RowToAnalyzerLeg`. No loader signature changed.
- The design's `-6.5 or shorter` favorite-spread threshold is implemented as `line <= -6.5`, so exactly `-6.5` fires.

## Open issues

- `fav_rb_td` and `pass_vs_rush` stay quiet when a leg has no player ID or name, and `fav_rb_td` stays quiet without a rushing prop or `Position == "RB"`. That is the intended fail-soft.
- `Lint` is not wired into `SlipReview` or any surface yet; the linter is exported and tested on its own.
- The linter codes are not in `analyzer.Catalog()` or the docs hub, and board highlights still read the old grades until the surface phase.

## Next-phase notes

- `ReviewSlip` can call `Lint(legs, games)` directly and put the result in `SlipReview.Lints`; no adapter is needed.
- `LintSeverity` is ordered `Green = 0`, `Yellow = 1`, `Red = 2`. Surfaces should map those to their own classes.
- Any new analyzer-leg construction path must call `analyzer.FillPositions` before `Lint` or the runner rules will fail soft.
- `LintFinding.Detail` already appends the same-game payout note to Green findings, so surfaces should render it as one string.

## Commit

Add lint rules and share correlation predicates

The slip needs one advisory construction pass that names conflicts without blocking picks, and the old warnings should not drift from it. Extracting the predicates and combo checks lets both paths read the same logic.
