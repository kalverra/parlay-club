## Done

- Added membership-checked `GET /groups/{id}/record` in `internal/groups/handlers.go`, which sets `pc_group` and 303-redirects to `/record`.
- Registered the route in `nonScreenRoutes` (`internal/web/engagement_test.go`) and `nonPageGETRoutes` (`cmd/server/navigation_test.go`).
- Added compact **Week** and **Record Book** links to every group card in `web/templates/groups.html`.
- Added handler tests for the new route's cookie switch, redirect, and 404 for non-members, plus assertions for card links and Week's no-slips Record Book link.

## Deviations

- `web/templates/week.html` already rendered its Group Record card with an unconditional `/record?season=...` link before any slips settle, so no template change was needed there; added a regression assertion to `TestGroupWeekQuietStateWithoutAWeekSaysSo` instead.
- The new GET route also needed an entry in `cmd/server/navigation_test.go`'s `nonPageGETRoutes` so the full-page route table test passes.

## Open issues

- Task 4 still needs `/pickem` to set `TabWeek` and a back link to Week, `/record` to set a back link to Week, and the living docs updates.

## Next-phase notes

- `GET /groups/{id}/record` uses the existing `memberGroupID` helper, so invalid IDs and non-members both return 404 without setting the group cookie.
- The route uses the same `h.redirect` helper as other group actions, so HTMX requests receive `HX-Redirect` and plain requests receive 303.

## Commit

feat(groups): link groups to week and record

Groups now expose per-group Week and Record Book links, and the membership-checked record redirect makes those links switch the active group before opening the Record Book.
