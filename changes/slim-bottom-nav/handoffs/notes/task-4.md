## Done

- Updated `internal/web/pickem.go` so `GET /pickem` sets `TabWeek` and points the header back arrow at the active group's week page.
- Updated `internal/web/record.go` so `GET /record` keeps `TabRecord` and points the header back arrow at the active group's week page.
- Updated `cmd/server/navigation_test.go` to expect `/pickem` and `/record` to render back arrows to the active group's week, and added assertions in `internal/web/pickem_test.go` and `internal/web/record_test.go` for the active Week tab and back links.
- Updated living docs (`docs/reference/routes.md`, `docs/concepts/groups.md`, `docs/concepts/pick-em.md`, `docs/concepts/record-book.md`, `docs/concepts/slips.md`) for the three-tab bottom bar, universal group switcher, per-group Record Book redirect, and back-arrow behavior.

## Deviations

- Raised `docs/reference/routes.md`'s line budget from 910 to 920 and noted the new navigation and redirect rules there, so the reference doc passes `good-vibes docs lint`.
- Also updated `internal/web/record_test.go` (not named in the task) to assert `/record` renders the back arrow to the active group's week.
- Resolved the active group in `recordBook` before the nil record-service early return so the back link renders whenever a group is on the context.

## Open issues

- None.

## Next-phase notes

- `/pickem` and `/record` are now inner screens in `pc_trail`; the full-page navigation table covers every signed-in GET route.

## Commit

feat(web): nest pick-em and record under week

Pick-Em and Record Book now open as inner screens with back arrows to the active group's week, matching the slimmer three-tab bottom navigation and keeping every tabbed screen anchored to Week.
