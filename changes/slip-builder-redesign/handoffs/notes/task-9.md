# Task 9 handoff

## Done

- Updated the tray markup tests in `pick_test.go`, `draft_slips_test.go`, and `pick_boost_test.go` to assert the redesigned sheet: disclosure leg rows (`data-leg-row`, `ui-leg-row`), slip-wide heads-up notes (`data-tray-slip-notes`, `data-slip-note`), per-leg heads-up notes (`data-leg-notes`, `data-leg-note`), the ladder disclosure, progress placement, and the absence of the old reply header and lint-badge links.
- Moved the drift and Sync line assertions into the leg detail and added summary/detail checks where the row now splits.
- Renamed the stale `TestPickTrayRendersQuadrantCompoundingChanceBarsAndLintBadges` to `TestPickTrayRendersLadderDisclosureAndHeadsUpLegNotes` and refreshed stale test comments.
- Rewrote the tray paragraph in `docs/concepts/slips.md` to describe the header-less hero, bankroll chip, slip-level heads-up lines, ladder disclosure, disclosure leg rows with receipts and actions inside, and the note-filtered tag strip.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- The draft tray tests still pin the current two-save controls (`commit-draft-lock` and `commit-draft`) and `Clear draft`; Phase 5 replaces them with one `Save slip` action, removes `commit-draft`, and updates those tests.
- Phase 4 changes the shared-ticket scope and ladder wording on a Co-Op slip; the existing tray tests here cover the viewer-only single-player shape.

## Commit

test(web): pin the redesigned tray markup

The tray tests still described the old pill-and-banner sheet, so they missed the disclosure rows and heads-up lines. The tests and slip concept doc now guard the redesigned markup.
