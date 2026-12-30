# Phase 1: Phase 1: Slim 3-tab icon bar and universal top-bar group switcher

## Done

### Task 1: Narrow `navTabs` in `internal/web/page.go` to **Week**, **Live**, and **Build** with a…

- Narrowed `navTabs` in `internal/web/page.go` to **Week**, **Live**, and **Build**, added `const maxNavTabs = 5`, and kept the retired tab constants so screens without a bar tab still render the bar with no false active state.
- Added 18px inline SVG icons for Week, Live, and Build in `web/templates/layout.html` and an accent top-rail indicator for `aria-current="page"` tabs in `web/tailwind/input.css`.
- Raised `--tab-bar-h` to `3.25rem` and regenerated `web/static/app.css`; updated the compiled CSS assertions in `web/embed_test.go`.
- Changed the `live-panel` empty-state action copy in `web/templates/partials.html` from `This week` to `Week`.
- Updated navigation, layout, route, and home tests to assert the three labels, icons, active-tab marking, the max-5 cap, and the absence of false active tabs for `/`, `/record`, `/pickem`, and `/docs`.

### Task 2: Render `data-group-switcher` in `web/templates/layout.html` for `1+` groups (giving…

- Rendered the top-bar `data-group-switcher` for `1+` groups in `web/templates/layout.html`; single-group users now get a popover with their active group linking straight to `/groups/{id}/week`, an `Active` badge, and a `Manage groups` link to `/groups`.
- Kept the multi-group switcher's `POST /groups/switch` form list unchanged.
- Replaced `TestLayoutHidesGroupSwitcherForOneGroup` with `TestLayoutShowsGroupSwitcherForOneGroup`, locking in the switcher markup, `/groups` link, and absence of a switch form for a lone group.

### Phase review fix

- Added an `Icon` field to `NavTab` and assigned icon names on `navTabs` (`calendar`, `signal`, `build`), so the bottom bar no longer keys icon rendering off raw `Tab` string literals.
- Replaced the one-line SVG conditionals in `web/templates/layout.html` with one multi-line `{{define}}` block per tab icon (`tab-icon-calendar`, `tab-icon-signal`, `tab-icon-build`).
- Removed the redundant `require.LessOrEqual(t, len(tabs), 5)` assertion from `internal/web/page_test.go`; the package-internal cap test remains the max-5 guard.
- Restored Record Book reachability coverage in `internal/web/home_test.go` by asserting the Week page's Group Record card links to `href="/record?season=`.

## Deviations

### Task 1

- Design named `page_test.go`, `layout_test.go`, `routes_test.go`, and `home_test.go`, but the markup/CSS change also required small assertion updates in `live_test.go`, `build_unified_test.go`, `pickem_test.go`, and `embed_test.go`.
- Because `maxNavTabs` stays unexported as designed, added a package-internal guard test in `internal/web/page_internal_test.go` alongside the public three-tab and max-5 assertions in `page_test.go`.
- `/pickem` currently has no active bottom tab until Phase 2 switches it to `TabWeek`; `pickem_test.go` now asserts the slim bar renders there rather than asserting a false active tab.

### Task 2

- The tighter phone header paddings/gap (`gap-1.5 px-2.5 sm:gap-2 sm:px-3`) and `ml-auto` right-side wrapper with no empty `flex-1` spacer were already present in the base branch; `TestLayoutHeaderUniversalSearchFitsPhoneWidth` already guards them. No header spacing code needed changing.
- For single-group users the popover renders a direct Week link instead of the switch form, since there is no other group to switch to.

## Open issues

### Task 1

- Phase 2 must assign `TabWeek` to `/pickem` and still add the back links on `/pickem` and `/record`.
- Living docs under `docs/` still describe the old six-tab bar and need the Phase 2 documentation update.
- The single-group header still renders a plain week link with no `/groups` route until the next task adds the universal switcher.

### Task 2

- Phase 2 still needs to relocate Pick-Em/Record Book destinations, set `TabWeek` on `/pickem` and back links on `/pickem` and `/record`, add `GET /groups/{id}/record`, and update living docs.

### Phase review fix

- Phase 2 still needs to set `TabWeek` and a back link on `/pickem`, add a back link on `/record`, add `GET /groups/{id}/record`, add Week and Record Book links on `/groups` cards, and update living docs under `docs/`.

## Next-phase notes

### Task 1

- Header layout and group switcher conditions were left untouched for the next task.
- `live-panel` empty state still uses `/` for "Your groups" and the resolved Week tab href for Week; only the copy label changed here.
- `screenNames["/groups/{id}/week"]` remains "This week" in engagement code, as the design says to keep it.

### Task 2

- `data-group-switcher` now renders on every page that has at least one group option; public share pages still omit it because they pass no groups.
- The single-group test name changed, so any references to `TestLayoutHidesGroupSwitcherForOneGroup` are gone.

### Phase review fix

- Tab icons are now selected by `NavTab.Icon` values `calendar`, `signal`, and `build`, which must match the `tab-icon-*` template blocks in `web/templates/layout.html`. Adding a bottom tab means setting both its icon name and its template block.
- The icon template blocks live in `web/templates/layout.html`, which every full-page render parses, so they are available to all layouts that render the bottom bar.

## Files touched

- `internal/web/build_unified_test.go`
- `internal/web/home_test.go`
- `internal/web/layout_test.go`
- `internal/web/live_test.go`
- `internal/web/page.go`
- `internal/web/page_internal_test.go`
- `internal/web/page_test.go`
- `internal/web/pickem_test.go`
- `internal/web/routes_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/tailwind/input.css`
- `web/templates/layout.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, phase-1-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint 9.9s, test 6.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
