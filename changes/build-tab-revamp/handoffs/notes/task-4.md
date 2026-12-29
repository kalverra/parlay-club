# Task 4

## Done

- Renamed the `TabResearch` bottom-nav tab label to **Build** and pointed its `Href` to `/build` in `internal/web/page.go`.
- Added `GET /build` mapped to `h.research` alongside `GET /research` in `internal/web/research.go`, updated the page title to **Slip Builder**, and set `page.Wide = true`.
- Updated `web/templates/research.html` heading to **Slip Builder** and added `lg:h-full lg:overflow-y-auto lg:pb-20` on the root `<section>` so desktop content scrolls inside `layout.html`'s fixed-height wide `<main>`.
- Registered `/build` and unified both `/build` and `/research` under screen name `"Build"` in `internal/web/engagement.go`.
- Updated `internal/web/page_test.go`, `internal/web/layout_test.go`, `internal/web/engagement_test.go`, `internal/web/routes_test.go`, `internal/web/research_test.go`, and `cmd/server/navigation_test.go` to assert the **Build** tab, **Slip Builder** title, `/build` route, and `max-w-6xl` wide layout.

## Deviations

Did not pre-register unused Build `data-track` names in `engagementTapNames` because `TestTemplatesMarkEveryButtonAndSavingControl` in `internal/web/engagement_templates_test.go` fails if any allowlisted tap name is not yet used by a template control. Each `data-track` name should be added in the same task that introduces its button or control.

## Open issues

None.

## Next-phase notes

Task 5 can build the two-column desktop grid inside `web/templates/research.html` (replacing the temporary `lg:overflow-y-auto` on the root `<section>` with independent scrolling for the main pane and `#build-workbench`), and should add each new workbench `data-track` name to `engagementTapNames` alongside its template control.

## Commit

feat(web): rename Research tab to Build and add /build

Rename the bottom-bar tab to Build, title the page Slip Builder with the wide two-column layout enabled, and serve the same handler on both /build and /research so existing bookmarks keep working.
