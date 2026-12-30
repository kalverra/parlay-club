## Done

- Added `--tab-bar-h: 2.75rem`, `.ui-tab-bar`, and `.ui-pick-dock` stacking so the bottom tab bar meets the 44px floor and the pick dock sits above it when both are present; expanded header Back/Home, group switcher, avatar, and bankroll header targets to 44px.
- Raised pick-board and pick-detail filter chips, tab chips, sort links, back/refresh links, disclosure headers, boost chips, and add/remove controls to `min-h-11`, and moved research toggles onto `.ui-segmented`.
- Added invisible 44px hit areas for inline `help-bubble` anchors (`.ui-help-bubble::after`) and notification/member toggles (`.ui-switch::after`), plus slip preset chips and research details summaries.
- Separated destructive actions with spacing and opposite alignment: `Reset link` vs `Leave` in `groups.html`, and `Resume draft` vs `Discard` in `week.html`.
- Updated pick/layout/template tests and added compiled CSS assertions for the tab-bar token, dock offset, touch-floor hit areas, and 44px pick cells.

## Deviations

The design referenced `.ui-tab-bar`, `--tab-bar-h`, and `TestLayoutStacksThePickDockAboveTheTabBar`, but none existed in the codebase. I introduced those exact hooks, offset `.ui-pick-dock` above `.ui-tab-bar` only when a tab bar is present via `body:has(.ui-tab-bar)`, and added `TestLayoutStacksThePickDockAboveTheTabBar`. The existing pick touch-floor test was `TestPickControlsMeetTheTouchTarget`, which I updated alongside the new layout tests.

## Open issues

- The pick board page has no tab bar, so the dock remains flush to the bottom there; pages with both (e.g. player research) offset the dock by the tab bar height plus safe-area inset.
- Some inline `Why?`/term-tip disclosures remain below 44px by design because their inline line-height cannot expand without breaking text flow.

## Next-phase notes

- `.ui-tab-bar` owns the bottom navigation height contract (`--tab-bar-h: 2.75rem`); keep it in lockstep with `.ui-pick-dock` if the tab bar changes.
- `.ui-help-bubble` and `.ui-switch` rely on a `position: relative` parent pseudo-element for their invisible hit area; keep those classes if markup moves.
- Pick-detail secondary filters still exist as individual controls at `min-h-11`; Task 8 can wrap them into the planned `<details>` disclosure without shrinking the touch targets.
- `groups.html` uses `justify-between gap-3` for reset/leave separation and `week.html` puts Resume/Discard in a `justify-between gap-3 pt-1` footer; preserve that spacing if buttons are restyled.

## Commit

feat(ui): raise phone touch targets to 44px

Phone controls were still easy to mis-tap on small screens, and the pick dock overlapped the bottom tab bar when both rendered. Raising the shared floor and separating destructive actions makes every primary tap target predictable without changing the visual grammar.
