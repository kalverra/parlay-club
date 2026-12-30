# Phase 4 fix

## Done
- Removed `bottom-0` from the pick dock markup, added a `.ui-pick-dock { bottom: 0 }` component rule, and moved the `body:has(.ui-tab-bar) .ui-pick-dock` offset rule outside `@layer components` so it beats utility classes; it also resets the dock's own `padding-bottom` so the safe-area inset is not counted twice.
- Derived `detailFilterSummary` parts and the active highlight from the applied `model.Team`, `model.GroupBy`, and `model.Sort` state, looking up labels from the chip lists with a fallback, so the summary always names applied filters even when a chip is hidden.
- Tightened `TestLayoutStacksThePickDockAboveTheTabBar` to require every rendered tab link, assert the dock opening tag no longer carries `bottom-0`, and added CSS assertions plus a locked-slip regression test for the filter summary.

## Deviations
None.

## Open issues
None.

## Next-phase notes
The dock stacking rule is intentionally unlayered next to the pick-board rules; keep any new `bottom` or `padding-bottom` overrides for the dock unlayered so utilities cannot win. `chipLabelFor` is shared with the filter summary and can be reused when other collapsed summaries need labels for hidden chips.

## Commit
fix(web): make the pick dock stack above the tab bar

The dock still overlapped the tab bar because a utility class beat the component rule, and collapsed filter summaries could drop applied filters whose chips were hidden. Deriving both from the applied state and moving the offset rule out of the component layer makes the phase behavior hold.
