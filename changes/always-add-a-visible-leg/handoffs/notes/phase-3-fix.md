## Done

- Guarded the outside-rules pick cell's chooser trigger on `AddSheetURL`; when it is empty, the cell renders as a plain non-interactive element that keeps `data-outside-rules` and the badge.
- Built the search row's chooser URL once above the branch switch and assigned that local wherever the chooser renders.
- Removed the unreachable `AddSheetURL` assignment from `pickRowFromLeg`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(web): guard outside-rules chooser trigger

An outside-rules pick cell with no chooser URL issued an HTMX GET against the current page and opened it in the add dialog. Guarding the trigger restores an inert cell for that case, and hoisting the search row URL keeps one encoding path for the chooser link.
