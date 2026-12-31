## Done

- Added `LegCut`, `BookCut` (with `LegCost`), and `Callout` to the analyzer, including cut headlines, short chips, notes, and callout copy for conflict, Rip Off, and bloat.
- `ReviewSlip` now fills every `LegReport.Cut` from the same hold/fair-chance path as `TicketHoldPct`, totals the ticket cut, and picks at most one callout in the fixed Red -> Rip Off -> bloat order.
- `ForViewer` now narrows `Review.Legs` with the viewer's legs and rebuilds `Cut` and `Callout` from the remaining reports and lints; a viewer with no legs still gets the zero slip.
- Covered every cut-table case (measured, guessed singular/plural, skipped singular/plural, unpriced, same-game, sub-dollar, negative, no known leg, costliest ordering/ties/cap), `TicketHoldPct` equality, callout order and pairs, and viewer filtering in `cut_callout_test.go`.
- Checked every `ForViewer` caller: all three call sites in `internal/web/pick.go` use the result only through `ChanceBreakdown`, which remains compatible with narrowed reports.

## Deviations

- The design named `LegCost` without listing fields; defined it as `LegID`, `Label`, and `Share` for the receipt's costliest-leg list.
- The design only showed `Short` as `Cut ~$17`; used `Cut <$1` for sub-dollar and floored cuts so the chip never says the ticket beats the book.
- Conflict callout detail keeps the Red finding's detail and appends a code-specific one-action sentence; Rip Off detail uses the leg verdict and appends a count only when other Rip Off legs exist. Bloat detail appends "Trim a leg." to the bloat row detail.

## Open issues

- Callout codes are not in `Catalog()` yet; the grading-guide/catalog phase should add them with the new guide anchors.

## Next-phase notes

- `SlipReview.Cut` and `SlipReview.Callout` are ready for the `ticket-check` partial; `ParlayGrade` is untouched.
- `BookCut.Costly` includes only legs with a positive cut share, sorted costliest first with slip order on ties and capped at three.
- `Callout.LegIDs` holds the named legs: all finding legs for a conflict, the chosen leg for Rip Off, and every leg for bloat.

## Commit

feat(analyzer): add book cut and callout

Slips need a plain-dollar explanation of what the book keeps and at most one problem worth raising before the grade letters are removed. This adds those analyzer outputs and keeps per-viewer Versus slips scoped to their own legs.
