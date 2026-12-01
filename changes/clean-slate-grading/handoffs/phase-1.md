# Phase 1: Phase 1: Build the new engine beside the old one

## Done

### Task 1: Add `MarketQuote` to the benchmark builder and `Game.Quotes` and `Game.Kickoff`, then add `Explanation`, `HitChance`, `ValueGrade`, `LegReport`, and `GradeLeg` with the hold baselines, chalk tax, key-number, and price-vs-market rows, verdict table, and `Facts()`, with table and property tests (including the no-win-probability property and the sum invariant). Add glossary terms Hit chance and Value grade.

- Added `MarketQuote` and `BuildMarketQuotes`, keyed like `SharpLineKey`, with median raw implied price, median two-way
  hold, and book count across traditional books.
- Added `Game.Quotes` and `Game.Kickoff`, filled by `GameFromDB`, `LoadSlipSignals`, `LoadBoardSignals`, and the eval
  replay loader.
- Added `Explanation`, `HitChance`, `ValueGrade`, `LegReport`, `GradeLeg`, and `ValueGrade.Facts()` with the chalk,
  hold, key-number, and price-vs-market rows, the verdict table, and the letter bands.
- Added table tests and property tests for the value table, hit bands, no-win-probability behavior, the sum invariant,
  facts ordering, and the copy guard.
- Added the glossary terms Hit chance and Value grade.

### Task 2: Add `Lint` with every Red, Yellow, and Green rule in the design table, extracting the five reused correlation predicates and the combo checks so old warnings and new findings share them, plus `Leg.Position` filled by the slip and board loaders. Add glossary term Construction linter.

- Added `Lint`, `LintFinding`, and `LintSeverity` with every Red, Yellow, and Green rule from the design table, de-duplicated by code and leg set, sorted Red then Yellow then Green and by first leg in slip order.
- Moved the five correlation predicates into `correlation.go`; the old `blowout_passing`, `trailing_rb`, `total_contradiction`, `stack_shootout`, and `stack_clock_drain` warnings now read the same predicates as the linter.
- Extracted combo conflict builders for ineligible and restricted pairs plus team-total contradictions; `book_refuses` and `book_may_refuse` reuse them, and `CheckComboConflict` keeps its signature for the pick board.
- Added `Leg.Position` and filled it from roster positions wherever analyzer legs are built for a slip or board (`FillPositions`, `RowToAnalyzerLeg`, and the board signal assembly).
- Added the glossary term Construction linter, owner-aware finding copy, and tests for every rule, cross-game and cross-team quiet cases, sorting, de-duplication, the same-game note, position fail-soft, and the tone guard.

### Task 3: Add `ParlayGrade`, `SweatPacing`, `ReviewSlip`, and `Catalog()`, with parlay, pacing (including DST), and tone guard tests over every new string. Add glossary terms Parlay grade and Sweat pacing.

- Added `ParlayGrade`, `SlipReview`, and `ReviewSlip`, which grade every leg, fill each priced leg's payout share, and score the slip from the leg average, bloat, stacked hold, and Red construction findings.
- Added `SweatPacing` with Eastern-time windows from TNF through MNF, a kickoff-ordered line, and notes for a lone outside-Sunday leg or an all-early slate.
- Added `Catalog()` with guide sections, every Value and parlay explanation code, and every lint code. The engine and catalog now share code constants, so a new row cannot land in one and miss the other.
- Added parlay, pacing (October and November DST), catalog coverage, and tone-guard tests, and tightened the lint copy test to the stricter banned list.
- Added the glossary terms Parlay grade and Sweat pacing.

## Deviations

### Task 1

- `MarketQuote` is built by a sibling `BuildMarketQuotes` function instead of adding a second return value to
  `BuildSharpLineBenchmarks`. That keeps every existing sharp-benchmark caller and test unchanged.
- Fixed a pre-existing time-dependent web test: `newSlipFixtureAt` built the slip service with a nil clock, so after
  Nov 29 2026 the service saw the real date and skipped the slate-scope check. The fixture now passes its clock to
  `slips.New`.
- Corrected the design's worst-case arithmetic from 26 to 16. All four negative factors stack to 16, which is still
  positive, so no clamp row is needed.

### Task 2

- `LoadSlipSignals` and `LoadBoardSignals` return games and player stats, not analyzer legs, so the roster position is copied onto legs at the construction point: `analyzerView` calls `FillPositions` with the loader's stats, and board rows already carry `Position` into `RowToAnalyzerLeg`. No loader signature changed.
- The design's `-6.5 or shorter` favorite-spread threshold is implemented as `line <= -6.5`, so exactly `-6.5` fires.

### Task 3

- The design's parlay verification said seven `+280` legs take the "full" bloat charge, but `-3 per leg past 3, cap -15` gives `-12` at seven legs; the cap starts at eight. Corrected the verification line to say 12 points.
- `vig_stack` rounds any hold above 25% up to the first charged point (ceiling), so a 26.5% ticket fires instead of truncating to zero.

## Open issues

### Task 1

- `PayoutShare` stays zero until the slip-level review exists; `GradeLeg` has no ticket to divide by.
- Value grades require `hasGame`; a priced leg with no game gets a hit chance only.
- A caller that builds `analyzer.Game` by hand must attach `Quotes` for hold and price rows to use measured market data.
  Without them the baseline hold and `price_thin` rows still render.
- The no-win-probability property is covered for value scores only. Hit chance intentionally tracks price.

### Task 2

- `fav_rb_td` and `pass_vs_rush` stay quiet when a leg has no player ID or name, and `fav_rb_td` stays quiet without a rushing prop or `Position == "RB"`. That is the intended fail-soft.
- `Lint` is not wired into `SlipReview` or any surface yet; the linter is exported and tested on its own.
- The linter codes are not in `analyzer.Catalog()` or the docs hub, and board highlights still read the old grades until the surface phase.

### Task 3

- `ReviewSlip` skips a leg in pacing when its game is missing or its kickoff is zero. There is no window to assign, and the leg still grades.
- `Catalog()` is exported and tested but not wired into the docs hub; the hub phase should render entries and prepend `#` to each `Anchor`.
- Pacing phrasing beyond the design examples is generic: a single outside leg says "waits for Thursday night" or "the weekend", and two outside legs on different days say "wait for other days".
- The slip, tray, board, and research surfaces still read the old grades until the surface phase.

## Next-phase notes

### Task 1

- The Parlay grade can reuse `Explanation` and the same `90 + Σ Impact` shape, but its rows start from the leg average
  rather than the value base.
- `HitChance` is already banded and tinted from the fair reference: the leg surfaces can map `Band` to `--chance-1`
  through `--chance-4` without recomputing probability.
- `Game.Kickoff` is populated for both live signals and replay, so pacing can read it directly.

### Task 2

- `ReviewSlip` can call `Lint(legs, games)` directly and put the result in `SlipReview.Lints`; no adapter is needed.
- `LintSeverity` is ordered `Green = 0`, `Yellow = 1`, `Red = 2`. Surfaces should map those to their own classes.
- Any new analyzer-leg construction path must call `analyzer.FillPositions` before `Lint` or the runner rules will fail soft.
- `LintFinding.Detail` already appends the same-game payout note to Green findings, so surfaces should render it as one string.

### Task 3

- Call `analyzer.ReviewSlip(legs, games)` once per slip; it already runs `Lint`, so no separate linter call is needed.
- `ParlayGrade.Rows` carries the `conflicts` row with `Anchor: "construction-review"`, and `Rows` sum exactly to `Score`.
- `Catalog()` returns `Kind` as `section`, `value`, `parlay`, or `lint`; lint entries also carry `Severity`.
- `HitChance.PayoutShare` is filled by `ReviewSlip` and stays zero for unpriced legs.

## Files touched

- `GLOSSARY.md`
- `internal/analyzer/analyzer.go`
- `internal/analyzer/catalog.go`
- `internal/analyzer/combo_rules.go`
- `internal/analyzer/correlation.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_copy_test.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/pacing.go`
- `internal/analyzer/parlay.go`
- `internal/analyzer/parlay_internal_test.go`
- `internal/analyzer/parlay_test.go`
- `internal/analyzer/positions_test.go`
- `internal/analyzer/quote.go`
- `internal/analyzer/quote_test.go`
- `internal/analyzer/rules.go`
- `internal/analyzer/signals.go`
- `internal/analyzer/value.go`
- `internal/analyzer/value_copy_test.go`
- `internal/analyzer/value_test.go`
- `internal/board/highlights.go`
- `internal/board/highlights_position_test.go`
- `internal/eval/replay.go`
- `internal/web/analyzer.go`
- `internal/web/pick.go`
- `internal/web/slips_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: generate 500ms, lint reused, test reused; skipped: actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
