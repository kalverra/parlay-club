## Done

- `legCut` now counts a leg whose market has no baseline hold when its report carries a no-vig fair reference, marks it known and not guessed, and keeps `BookCut.Share` equal to `TicketHoldPct`; added a test with an `OTHER` leg carrying a sharp quote.
- `ForViewer` pairs legs with reports by `LegReport.LegID` via `matchLegReport` and returns the zero slip when the report slice length does not match, with tests for reordered reports and mismatched slices.
- `lintSeverity` derives its class from `analyzerSeverityClass(key)`, removing the duplicate severity-to-class table.
- Removed the unused `.ui-leg-note[data-lint-severity="note"]` CSS rule.
- Updated the `Lint` and `finish` comments to name Note as the last severity level, and corrected the `LegCut.Known` and `ForViewer` comments to match their contracts.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`ParlayGrade` remains in place for the later phase that replaces it with `BuildScore`. All three `ForViewer` callers still read only `ChanceBreakdown`.

## Commit

docs(analyzer): align cut and viewer comments

The comments still described the old hold-only and no-match-only contracts after the fix made fair references count and added a length guard. Keeping the field and method docs truthful prevents callers from assuming the wrong behavior.
