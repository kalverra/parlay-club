# Phase 4: Phase 4: Fitts's Law touch floor and Hick's Law decluttering

## Done

### Task 7: Enforce the 44px phone touch-target floor: raise `.ui-tab-bar` and `--tab-bar-h` to…

- Added `--tab-bar-h: 2.75rem`, `.ui-tab-bar`, and `.ui-pick-dock` stacking so the bottom tab bar meets the 44px floor and the pick dock sits above it when both are present; expanded header Back/Home, group switcher, avatar, and bankroll header targets to 44px.
- Raised pick-board and pick-detail filter chips, tab chips, sort links, back/refresh links, disclosure headers, boost chips, and add/remove controls to `min-h-11`, and moved research toggles onto `.ui-segmented`.
- Added invisible 44px hit areas for inline `help-bubble` anchors (`.ui-help-bubble::after`) and notification/member toggles (`.ui-switch::after`), plus slip preset chips and research details summaries.
- Separated destructive actions with spacing and opposite alignment: `Reset link` vs `Leave` in `groups.html`, and `Resume draft` vs `Discard` in `week.html`.
- Updated pick/layout/template tests and added compiled CSS assertions for the tab-bar token, dock offset, touch-floor hit areas, and 44px pick cells.

### Task 8: Apply Hick's Law on dense screens: collapse `pick-detail`'s secondary `Team`, `Group`…

- Collapsed `pick-detail`'s `Team`, `Group`, `Sort`, and price-key controls into one `<details data-detail-filters data-keep-open="detail-filters">` bar whose summary shows the active filters (`Filters · Market · Popular`) and highlights when a non-default team, grouping, or sort is selected.
- Added `FiltersSummary` and `FiltersActive` to `PickDetailView`, computed in `detailFilterSummary`, without changing any link hrefs, `hx-get`, `hx-push-url`, or `hx-indicator` attributes.
- Split the `slip.html` creation form into three headed fieldsets (`data-slip-section="basics"`, `"mode"`, `"slate"`): Basics, Mode & rules, and Slate & members, and moved the Create slip button onto `.ui-btn ui-btn--primary`.
- Added tests asserting the collapsed filter bar, active summary/highlight, preserved links, and the three slip-creation sections (including the solo-group layout).

### Phase review fix

- Removed `bottom-0` from the pick dock markup, added a `.ui-pick-dock { bottom: 0 }` component rule, and moved the `body:has(.ui-tab-bar) .ui-pick-dock` offset rule outside `@layer components` so it beats utility classes; it also resets the dock's own `padding-bottom` so the safe-area inset is not counted twice.
- Derived `detailFilterSummary` parts and the active highlight from the applied `model.Team`, `model.GroupBy`, and `model.Sort` state, looking up labels from the chip lists with a fallback, so the summary always names applied filters even when a chip is hidden.
- Tightened `TestLayoutStacksThePickDockAboveTheTabBar` to require every rendered tab link, assert the dock opening tag no longer carries `bottom-0`, and added CSS assertions plus a locked-slip regression test for the filter summary.

## Deviations

### Task 7

The design referenced `.ui-tab-bar`, `--tab-bar-h`, and `TestLayoutStacksThePickDockAboveTheTabBar`, but none existed in the codebase. I introduced those exact hooks, offset `.ui-pick-dock` above `.ui-tab-bar` only when a tab bar is present via `body:has(.ui-tab-bar)`, and added `TestLayoutStacksThePickDockAboveTheTabBar`. The existing pick touch-floor test was `TestPickControlsMeetTheTouchTarget`, which I updated alongside the new layout tests.

## Open issues

### Task 7

- The pick board page has no tab bar, so the dock remains flush to the bottom there; pages with both (e.g. player research) offset the dock by the tab bar height plus safe-area inset.
- Some inline `Why?`/term-tip disclosures remain below 44px by design because their inline line-height cannot expand without breaking text flow.

## Next-phase notes

### Task 7

- `.ui-tab-bar` owns the bottom navigation height contract (`--tab-bar-h: 2.75rem`); keep it in lockstep with `.ui-pick-dock` if the tab bar changes.
- `.ui-help-bubble` and `.ui-switch` rely on a `position: relative` parent pseudo-element for their invisible hit area; keep those classes if markup moves.
- Pick-detail secondary filters still exist as individual controls at `min-h-11`; Task 8 can wrap them into the planned `<details>` disclosure without shrinking the touch targets.
- `groups.html` uses `justify-between gap-3` for reset/leave separation and `week.html` puts Resume/Discard in a `justify-between gap-3 pt-1` footer; preserve that spacing if buttons are restyled.

### Task 8

- The filter disclosure relies on `data-keep-open="detail-filters"` so the existing pick-detail open-state preservation reopens it across swaps; keep that key unique from section keys.
- `detailFilterSummary` treats `tf=""`, `group=category`, and `sort=popular` as defaults; update those defaults there if the board defaults change.
- The slip form's inner one-off and recurring fieldsets are nested inside the `Slate & members` fieldset; keep `data-slip-mode-panel` and `data-slip-versus-panel` hooks if the layout changes.

### Phase review fix

The dock stacking rule is intentionally unlayered next to the pick-board rules; keep any new `bottom` or `padding-bottom` overrides for the dock unlayered so utilities cannot win. `chipLabelFor` is shared with the filter summary and can be reused when other collapsed summaries need labels for hidden chips.

## Files touched

- `internal/web/layout_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/slips_test.go`
- `internal/web/template_components_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/groups.html`
- `web/templates/layout.html`
- `web/templates/partials.html`
- `web/templates/profile.html`
- `web/templates/research_bet.html`
- `web/templates/slip.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, phase-4-review-2
- Verify: verify passed: gv-fix 200ms, generate reused, changed: web/static/app.css, mod 0s, lint 2.5s, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
