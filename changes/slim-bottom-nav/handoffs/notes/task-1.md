# Task 1 note

## Done

- Narrowed `navTabs` in `internal/web/page.go` to **Week**, **Live**, and **Build**, added `const maxNavTabs = 5`, and kept the retired tab constants so screens without a bar tab still render the bar with no false active state.
- Added 18px inline SVG icons for Week, Live, and Build in `web/templates/layout.html` and an accent top-rail indicator for `aria-current="page"` tabs in `web/tailwind/input.css`.
- Raised `--tab-bar-h` to `3.25rem` and regenerated `web/static/app.css`; updated the compiled CSS assertions in `web/embed_test.go`.
- Changed the `live-panel` empty-state action copy in `web/templates/partials.html` from `This week` to `Week`.
- Updated navigation, layout, route, and home tests to assert the three labels, icons, active-tab marking, the max-5 cap, and the absence of false active tabs for `/`, `/record`, `/pickem`, and `/docs`.

## Deviations

- Design named `page_test.go`, `layout_test.go`, `routes_test.go`, and `home_test.go`, but the markup/CSS change also required small assertion updates in `live_test.go`, `build_unified_test.go`, `pickem_test.go`, and `embed_test.go`.
- Because `maxNavTabs` stays unexported as designed, added a package-internal guard test in `internal/web/page_internal_test.go` alongside the public three-tab and max-5 assertions in `page_test.go`.
- `/pickem` currently has no active bottom tab until Phase 2 switches it to `TabWeek`; `pickem_test.go` now asserts the slim bar renders there rather than asserting a false active tab.

## Open issues

- Phase 2 must assign `TabWeek` to `/pickem` and still add the back links on `/pickem` and `/record`.
- Living docs under `docs/` still describe the old six-tab bar and need the Phase 2 documentation update.
- The single-group header still renders a plain week link with no `/groups` route until the next task adds the universal switcher.

## Next-phase notes

- Header layout and group switcher conditions were left untouched for the next task.
- `live-panel` empty state still uses `/` for "Your groups" and the resolved Week tab href for Week; only the copy label changed here.
- `screenNames["/groups/{id}/week"]` remains "This week" in engagement code, as the design says to keep it.

## Commit

feat(nav): slim bottom bar to three icon tabs

Six text tabs crowded every label on a phone and pushed week and record destinations into the bar. The bottom bar now carries only Week, Live, and Build with icons and an active accent rail, leaving room for the upcoming group switcher and record links.
