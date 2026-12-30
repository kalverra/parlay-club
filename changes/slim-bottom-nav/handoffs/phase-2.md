# Phase 2: Phase 2: Relocate Pick-Em under Week and Record Book on group pages

## Done

### Task 3: Add `GET /groups/{id}/record` in `internal/groups/handlers.go` (membership-checked…

- Added membership-checked `GET /groups/{id}/record` in `internal/groups/handlers.go`, which sets `pc_group` and 303-redirects to `/record`.
- Registered the route in `nonScreenRoutes` (`internal/web/engagement_test.go`) and `nonPageGETRoutes` (`cmd/server/navigation_test.go`).
- Added compact **Week** and **Record Book** links to every group card in `web/templates/groups.html`.
- Added handler tests for the new route's cookie switch, redirect, and 404 for non-members, plus assertions for card links and Week's no-slips Record Book link.

### Task 4: Update `/pickem` (`internal/web/pickem.go`) to set `TabWeek` and `Back` to the active…

- Updated `internal/web/pickem.go` so `GET /pickem` sets `TabWeek` and points the header back arrow at the active group's week page.
- Updated `internal/web/record.go` so `GET /record` keeps `TabRecord` and points the header back arrow at the active group's week page.
- Updated `cmd/server/navigation_test.go` to expect `/pickem` and `/record` to render back arrows to the active group's week, and added assertions in `internal/web/pickem_test.go` and `internal/web/record_test.go` for the active Week tab and back links.
- Updated living docs (`docs/reference/routes.md`, `docs/concepts/groups.md`, `docs/concepts/pick-em.md`, `docs/concepts/record-book.md`, `docs/concepts/slips.md`) for the three-tab bottom bar, universal group switcher, per-group Record Book redirect, and back-arrow behavior.

## Deviations

### Task 3

- `web/templates/week.html` already rendered its Group Record card with an unconditional `/record?season=...` link before any slips settle, so no template change was needed there; added a regression assertion to `TestGroupWeekQuietStateWithoutAWeekSaysSo` instead.
- The new GET route also needed an entry in `cmd/server/navigation_test.go`'s `nonPageGETRoutes` so the full-page route table test passes.

### Task 4

- Raised `docs/reference/routes.md`'s line budget from 910 to 920 and noted the new navigation and redirect rules there, so the reference doc passes `good-vibes docs lint`.
- Also updated `internal/web/record_test.go` (not named in the task) to assert `/record` renders the back arrow to the active group's week.
- Resolved the active group in `recordBook` before the nil record-service early return so the back link renders whenever a group is on the context.

## Open issues

### Task 3

- Task 4 still needs `/pickem` to set `TabWeek` and a back link to Week, `/record` to set a back link to Week, and the living docs updates.

### Task 4

- None.

## Next-phase notes

### Task 3

- `GET /groups/{id}/record` uses the existing `memberGroupID` helper, so invalid IDs and non-members both return 404 without setting the group cookie.
- The route uses the same `h.redirect` helper as other group actions, so HTMX requests receive `HX-Redirect` and plain requests receive 303.

### Task 4

- `/pickem` and `/record` are now inner screens in `pc_trail`; the full-page navigation table covers every signed-in GET route.

## Files touched

- `cmd/server/navigation_test.go`
- `docs/concepts/groups.md`
- `docs/concepts/pick-em.md`
- `docs/concepts/record-book.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/groups/handlers.go`
- `internal/groups/handlers_test.go`
- `internal/web/engagement_test.go`
- `internal/web/home_test.go`
- `internal/web/pickem.go`
- `internal/web/pickem_test.go`
- `internal/web/record.go`
- `internal/web/record_test.go`
- `web/templates/groups.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/concepts/groups.md, docs/concepts/pick-em.md, docs/concepts/slips.md, docs/reference/routes.md, generate 500ms, mod 0s, lint 8.6s, test 7.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
