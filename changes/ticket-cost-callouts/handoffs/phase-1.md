# Phase 1: Phase 1: Compute the cut and the callout

## Done

### Task 1: Add `LegCut`, `BookCut`, and `Callout` to the analyzer with their copy, fill them in…

- Added `LegCut`, `BookCut` (with `LegCost`), and `Callout` to the analyzer, including cut headlines, short chips, notes, and callout copy for conflict, Rip Off, and bloat.
- `ReviewSlip` now fills every `LegReport.Cut` from the same hold/fair-chance path as `TicketHoldPct`, totals the ticket cut, and picks at most one callout in the fixed Red -> Rip Off -> bloat order.
- `ForViewer` now narrows `Review.Legs` with the viewer's legs and rebuilds `Cut` and `Callout` from the remaining reports and lints; a viewer with no legs still gets the zero slip.
- Covered every cut-table case (measured, guessed singular/plural, skipped singular/plural, unpriced, same-game, sub-dollar, negative, no known leg, costliest ordering/ties/cap), `TicketHoldPct` equality, callout order and pairs, and viewer filtering in `cut_callout_test.go`.
- Checked every `ForViewer` caller: all three call sites in `internal/web/pick.go` use the result only through `ChanceBreakdown`, which remains compatible with narrowed reports.

### Task 2: Capture suggestion output in tests first, then add `LintNote`, move `one_game_pile` and…

- Added `LintNote` (`-1`) below Green and moved `one_game_pile` and `same_game_parlay` to it with neutral, advice-free copy; catalog rows now carry `Note`.
- Handled `Note` in web labels, neutral styles, tray notes, the grading catalog, and eval severity names; the tray renders Note findings as quiet slip-wide notes.
- Counted Note findings with Yellow in the optimizer's single-leg, pair-table, and final scoring paths so rankings do not move.
- Added `suggestions_snapshot_test.go` pinning ordered suggestion legs from highlights, fit highlights, the optimizer in all three modes, and starter bases, plus targeted optimizer Note-count and render tests.
- Updated the linter docs in `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, and the glossary's `Construction linter` entry.

### Phase review fix

- `legCut` now counts a leg whose market has no baseline hold when its report carries a no-vig fair reference, marks it known and not guessed, and keeps `BookCut.Share` equal to `TicketHoldPct`; added a test with an `OTHER` leg carrying a sharp quote.
- `ForViewer` pairs legs with reports by `LegReport.LegID` via `matchLegReport` and returns the zero slip when the report slice length does not match, with tests for reordered reports and mismatched slices.
- `lintSeverity` derives its class from `analyzerSeverityClass(key)`, removing the duplicate severity-to-class table.
- Removed the unused `.ui-leg-note[data-lint-severity="note"]` CSS rule.
- Updated the `Lint` and `finish` comments to name Note as the last severity level, and corrected the `LegCut.Known` and `ForViewer` comments to match their contracts.

## Deviations

### Task 1

- The design named `LegCost` without listing fields; defined it as `LegID`, `Label`, and `Share` for the receipt's costliest-leg list.
- The design only showed `Short` as `Cut ~$17`; used `Cut <$1` for sub-dollar and floored cuts so the chip never says the ticket beats the book.
- Conflict callout detail keeps the Red finding's detail and appends a code-specific one-action sentence; Rip Off detail uses the leg verdict and appends a count only when other Rip Off legs exist. Bloat detail appends "Trim a leg." to the bloat row detail.

### Task 2

- The design did not give exact neutral strings; kept the existing titles and removed the warning and advice clauses (`One bad quarter takes them all.` and `split across games...`), leaving `Books pay less on same-game combos.` on `same_game_parlay`.
- The snapshot test captures ordered leg keys rather than whole structs so it pins ranking without coupling to later copy changes.
- Eval correlations now include Note findings (the old explicit Red/Yellow/Green filter would have dropped them) with the label `note` ranked after yellow.

## Open issues

### Task 1

- Callout codes are not in `Catalog()` yet; the grading-guide/catalog phase should add them with the new guide anchors.

### Task 2

- The grading guide prose in `internal/web/templates/analyzer_guide.html` still names only Yellow and Green; the guide/catalog rewrite in Phase 2 should add Note wording.

## Next-phase notes

### Task 1

- `SlipReview.Cut` and `SlipReview.Callout` are ready for the `ticket-check` partial; `ParlayGrade` is untouched.
- `BookCut.Costly` includes only legs with a positive cut share, sorted costliest first with slip order on ties and capped at three.
- `Callout.LegIDs` holds the named legs: all finding legs for a conflict, the chosen leg for Rip Off, and every leg for bloat.

### Task 2

- `LintNote` is `-1`, so Green remains the zero value and the existing integer sort yields Red, Yellow, Green, Note.
- `trayLintShownOnLeg` still shows only Red and Green under leg rows; Yellow and Note go through `traySlipNotes` as slip-wide notes, with Note getting `ui-slip-note--quiet` and `.lint-note` neutral colors.
- `TestSuggestionOutputSnapshot` in `internal/board/suggestions_snapshot_test.go` should keep passing through the later phases unless an intended change alters suggestion ranking.

### Phase review fix

`ParlayGrade` remains in place for the later phase that replaces it with `BuildScore`. All three `ForViewer` callers still read only `ChanceBreakdown`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/callout.go`
- `internal/analyzer/catalog.go`
- `internal/analyzer/cut.go`
- `internal/analyzer/cut_callout_test.go`
- `internal/analyzer/lint.go`
- `internal/analyzer/lint_test.go`
- `internal/analyzer/parlay.go`
- `internal/analyzer/review_test.go`
- `internal/analyzer/value.go`
- `internal/board/optimizer.go`
- `internal/board/optimizer_internal_test.go`
- `internal/board/suggestions_snapshot_test.go`
- `internal/eval/eval.go`
- `internal/eval/severity_internal_test.go`
- `internal/web/analyzer.go`
- `internal/web/pick.go`
- `internal/web/pick_tray_row_test.go`
- `internal/web/review.go`
- `internal/web/review_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2, phase-1-review-3
- Verify: verify passed: gv-fix reused, generate 700ms, mod 0s, lint 24.8s, test 10.2s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
