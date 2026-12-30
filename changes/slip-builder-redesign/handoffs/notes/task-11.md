# Task 11 handoff

## Done

- Marked teammate tiles on the dock with the owner's name (`data-dock-tile-owner`) and a distinct dashed `ui-dock-tile--theirs` border styled for every theme.
- Scoped the tray ladder disclosure on shared slips with a `your own legs` note (`data-tray-ladder-scope`) while keeping solo ladders unchanged.
- Added `TestPickCoOpDockMarksTeammateTilesAndSheetScopesLadder`, a Co-Op handler fixture covering the bar's teammate tile and whole-ticket effect line plus the sheet's viewer-scoped ladder and leg rows; kept `pick_versus_test.go` green.
- Updated the Co-Op dock, tray, and ladder paragraphs in `docs/concepts/slips.md`, and asserted the new dock modifier styles compile in `web/embed_test.go`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phase 5 still owns the single `Save slip` action, removing `commit-draft` from the allowlist, making `commitDraft` always commit locked, and updating the Draft slip entries in `GLOSSARY.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md`.

## Commit

feat(web): label teammate tiles and shared ladder

Teammates' legs on a Co-Op bar looked like the viewer's own picks, and the tray ladder did not say it only covered the viewer's legs. Teammate tiles now carry their owner and a distinct border, and a shared slip's ladder names its scope.
