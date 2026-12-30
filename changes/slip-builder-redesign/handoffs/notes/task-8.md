# Task 8 handoff

## Done

- Added a slip-wide heads-up line below the ticket hero that carries each yellow construction finding's title and detail plus the same-game straight-math note (moved out of the hero), using the existing analyzer copy.
- Replaced the per-leg lint badge links inside the detail with sentence notes under each leg row, and added the Rip Off leg's existing `Value.Verdict` under its row.
- Rendered `slip-review-tags` directly in both draft and non-draft tray footers, dropping the `slip-review` card wrapper and clearing construction findings already shown as notes so only the grade and pacing tags remain; kept a `#construction-review` anchor target on the leg list when findings exist.
- Added `.ui-slip-notes`, `.ui-slip-note`, `.ui-leg-notes`, and `.ui-leg-note` styles and regenerated `web/static/app.css`.
- Added `TestPickTrayHeadsUpLinesCarryAnalyzerCopy` and updated the tray findings tests in `pick_test.go` for the new note markup.

## Deviations

- Treated yellow construction findings as the slip-level findings and red/green findings as the per-leg `LintBadges` findings, matching `trayLintBadgesForLeg`'s existing red/green filter and the design's heads-up split.
- Updated `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` tray descriptions because this task changed the tray behavior those paragraphs describe.

## Open issues

- None.

## Next-phase notes

- Task 9 still owns the broader tray markup test cleanup in `pick_test.go`, `draft_slips_test.go`, and `pick_boost_test.go`, plus the tray paragraph in `docs/concepts/slips.md`; `data-slip-note`, `data-leg-note`, and `data-tray-slip-notes` are the new hooks to assert.
- `PickDockView.Review.Lints` is now empty by the time the tray renders; `SlipNotes` carries the yellow findings and `HasConstructionReview` gates the `#construction-review` anchor target.

## Commit

feat(web): render analyzer heads-up lines

The sheet used to bury construction findings in a tag strip and a Rip Off verdict inside a receipt. Now each slip and flagged leg shows the analyzer's own sentence in place, and the tag strip keeps only the grade and pacing tags.
