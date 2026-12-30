# Phase 3: Phase 3: Leg rows open their own detail

## Done

### Task 7: Render each leg as a `details` whose summary holds the name, line, odds, chance pill…

- Rendered each tray leg as a `<details data-leg-row>` whose `<summary class="ui-leg-row">` holds only spans: side badge, name, line, odds, chance pill, and Price tag label with its class.
- Moved `leg-review-pills`, the split-line badge, lint badges, line movement with the Sync line form, the take summary and action, and the Remove form or Locked label into `.ui-leg-detail`.
- Added `RowName`/`RowLine` to `TrayLegView` via a pure `legRowLabels` helper with table tests, and added the `.ui-leg-row`/`.ui-leg-detail` component styles.
- Added `TestPickTrayLegRowsAreDisclosuresWithReceiptsInTheDetail`, which asserts every summary tag is a span and the detail holds each receipt, take action, Sync line form, split-line badge, and Remove form the fixture produces.
- Updated three existing tray assertions that matched a combined selection string to use `visibleText` now that name and line are separate spans.

### Task 8: Add the heads-up lines from existing analyzer copy: slip-level findings with the…

- Added a slip-wide heads-up line below the ticket hero that carries each yellow construction finding's title and detail plus the same-game straight-math note (moved out of the hero), using the existing analyzer copy.
- Replaced the per-leg lint badge links inside the detail with sentence notes under each leg row, and added the Rip Off leg's existing `Value.Verdict` under its row.
- Rendered `slip-review-tags` directly in both draft and non-draft tray footers, dropping the `slip-review` card wrapper and clearing construction findings already shown as notes so only the grade and pacing tags remain; kept a `#construction-review` anchor target on the leg list when findings exist.
- Added `.ui-slip-notes`, `.ui-slip-note`, `.ui-leg-notes`, and `.ui-leg-note` styles and regenerated `web/static/app.css`.
- Added `TestPickTrayHeadsUpLinesCarryAnalyzerCopy` and updated the tray findings tests in `pick_test.go` for the new note markup.

### Task 9: Update the tray markup tests in `pick_test.go`, `draft_slips_test.go`, and…

- Updated the tray markup tests in `pick_test.go`, `draft_slips_test.go`, and `pick_boost_test.go` to assert the redesigned sheet: disclosure leg rows (`data-leg-row`, `ui-leg-row`), slip-wide heads-up notes (`data-tray-slip-notes`, `data-slip-note`), per-leg heads-up notes (`data-leg-notes`, `data-leg-note`), the ladder disclosure, progress placement, and the absence of the old reply header and lint-badge links.
- Moved the drift and Sync line assertions into the leg detail and added summary/detail checks where the row now splits.
- Renamed the stale `TestPickTrayRendersQuadrantCompoundingChanceBarsAndLintBadges` to `TestPickTrayRendersLadderDisclosureAndHeadsUpLegNotes` and refreshed stale test comments.
- Rewrote the tray paragraph in `docs/concepts/slips.md` to describe the header-less hero, bankroll chip, slip-level heads-up lines, ladder disclosure, disclosure leg rows with receipts and actions inside, and the note-filtered tag strip.

### Phase review fix

- Colored per-leg lint notes by severity with `.ui-leg-note[data-lint-severity="red"]` and `[data-lint-severity="green"]` rules, regenerated `web/static/app.css`, and dropped the unused `TrayLintBadgeView.Class` field with its stale badge comment.
- Tightened the summary tag guard regex in `internal/web/pick_tray_row_test.go` so it requires a letter to start a tag name, keeping `<1%` chance text from reading as markup.

## Deviations

### Task 7

- The design's example splits a leg into name and line, but `TrayLegView` only carried the combined `Selection`; added `RowName`/`RowLine` from the leg's own columns and selection with a whole-selection fallback.

### Task 8

- Treated yellow construction findings as the slip-level findings and red/green findings as the per-leg `LintBadges` findings, matching `trayLintBadgesForLeg`'s existing red/green filter and the design's heads-up split.
- Updated `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` tray descriptions because this task changed the tray behavior those paragraphs describe.

### Task 9

- None.

## Open issues

### Task 7

- None.

### Task 8

- None.

### Task 9

- None.

## Next-phase notes

### Task 7

- Lint badges still render as the existing `data-tray-lint-badges` links inside the leg detail; Task 8 can replace them with the heads-up lines under each row.
- Task 8 can add the slip-level heads-up lines and `slip-review-tags` wrapper cleanup around the existing rows; Task 9 still owns the broader tray markup test updates and the `docs/concepts/slips.md` tray paragraph.

### Task 8

- Task 9 still owns the broader tray markup test cleanup in `pick_test.go`, `draft_slips_test.go`, and `pick_boost_test.go`, plus the tray paragraph in `docs/concepts/slips.md`; `data-slip-note`, `data-leg-note`, and `data-tray-slip-notes` are the new hooks to assert.
- `PickDockView.Review.Lints` is now empty by the time the tray renders; `SlipNotes` carries the yellow findings and `HasConstructionReview` gates the `#construction-review` anchor target.

### Task 9

- The draft tray tests still pin the current two-save controls (`commit-draft-lock` and `commit-draft`) and `Clear draft`; Phase 5 replaces them with one `Save slip` action, removes `commit-draft`, and updates those tests.
- Phase 4 changes the shared-ticket scope and ladder wording on a Co-Op slip; the existing tray tests here cover the viewer-only single-player shape.

### Phase review fix

- The leg-note default color remains the warning ink for the Rip Off value verdict; lint findings override it through `data-lint-severity`.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `internal/web/draft_slips_test.go`
- `internal/web/pick.go`
- `internal/web/pick_boost_test.go`
- `internal/web/pick_test.go`
- `internal/web/pick_tiles.go`
- `internal/web/pick_tiles_test.go`
- `internal/web/pick_tray_row_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 400ms, mod 0s, lint 9.5s, test 7.3s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
