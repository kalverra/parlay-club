# Phase 1 fix note

## Done

- Keyed the `--dock-reserve` rule to `#content:has(.ui-pick-dock)` instead of `.ui-pick-page`, so pages with a dock (`player.html`) reserve its height and pages without one keep the normal padding; updated the two `web/embed_test.go` assertions.
- Added `min-height: 2.75rem` to `.ui-dock-bar` and asserted the compiled rule in `web/embed_test.go` alongside the other tap-floor checks.
- Asserted the dock's full accessible name (leg count, implied chance, profit) in `TestPickDockShowsTheCombinedPriceOfYourLegs`.
- Corrected the dock paragraph in `docs/concepts/slips.md` to say tiles cover each of the viewer's legs.
- Updated the `GET /slips/{id}/pick/dock` description in `docs/reference/routes.md` to the tile grid, stub, and boost/Versus cues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The dock reserve selector now follows `.ui-pick-dock`, so any new surface that renders the dock automatically reserves the measured height at phone/tablet width.
- `.ui-dock-bar` has a 2.75rem minimum height in the component CSS; later sheet work should reuse the existing tap-floor rule.

## Commit

fix(dock): key reserve to dock and enforce tap floor

The reserve rule keyed off the pick page class while the script measured any rendered dock, leaving player pages under-reserved and dockless pick pages over-reserved. The bar button also lacked an explicit tap floor, and its accessible name was only pinned for leg count.
