# Task 7 handoff

## Done

- Rendered each tray leg as a `<details data-leg-row>` whose `<summary class="ui-leg-row">` holds only spans: side badge, name, line, odds, chance pill, and Price tag label with its class.
- Moved `leg-review-pills`, the split-line badge, lint badges, line movement with the Sync line form, the take summary and action, and the Remove form or Locked label into `.ui-leg-detail`.
- Added `RowName`/`RowLine` to `TrayLegView` via a pure `legRowLabels` helper with table tests, and added the `.ui-leg-row`/`.ui-leg-detail` component styles.
- Added `TestPickTrayLegRowsAreDisclosuresWithReceiptsInTheDetail`, which asserts every summary tag is a span and the detail holds each receipt, take action, Sync line form, split-line badge, and Remove form the fixture produces.
- Updated three existing tray assertions that matched a combined selection string to use `visibleText` now that name and line are separate spans.

## Deviations

- The design's example splits a leg into name and line, but `TrayLegView` only carried the combined `Selection`; added `RowName`/`RowLine` from the leg's own columns and selection with a whole-selection fallback.

## Open issues

- None.

## Next-phase notes

- Lint badges still render as the existing `data-tray-lint-badges` links inside the leg detail; Task 8 can replace them with the heads-up lines under each row.
- Task 8 can add the slip-level heads-up lines and `slip-review-tags` wrapper cleanup around the existing rows; Task 9 still owns the broader tray markup test updates and the `docs/concepts/slips.md` tray paragraph.

## Commit

feat(web): open leg rows into details

Leg rows previously put receipts, take controls, and remove actions in the same strip as the summary, so receipts and row taps competed. Each leg now discloses its detail while the summary stays display-only spans.
