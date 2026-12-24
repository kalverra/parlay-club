# Task 1 handoff

## Done

- `POST /groups/switch` now sets `pc_group` and answers with `HX-Redirect` (or a 303 for a plain post) to a constructed landing path: `/record` with a known `mode` and positive numeric `season` from `/record` or `/record/members/{id}`, `/pickem` without the old `week` from `/pickem`, and `/groups/{id}/week` everywhere else. It never echoes `HX-Current-URL`.
- The lone group name in the top bar now links to `/groups/{id}/week` instead of `/groups`.
- Added table tests for every landing case, missing/bad headers, foreign hosts, bad seasons, unknown modes, and non-members; added a full server-level test that switches from a group 1 slip and week page, follows the redirect, and confirms `pc_group` stays on group 2.
- Updated `docs/concepts/groups.md` and `docs/reference/routes.md` for the new switch behavior and header link.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can build the back arrow and trail on top of the redirect flow; the layout's `hx-post="/groups/switch"` form already sends `HX-Current-URL` automatically.
- `refresh` in `internal/groups/handlers.go` is still used by invite reset, so it remains.

## Commit

feat(groups): land switches on the picked group

Picking a group while on another group's slip used to answer `HX-Refresh`, which reloaded that slip and switched `pc_group` back to the old group. The switch now redirects to a screen owned by the picked group, preserving the useful Record Book filters and dropping stale Pick-Em weeks.
