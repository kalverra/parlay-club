# Phase 1: Phase 1: Group menu goes where it says

## Done

### Task 1: Make `POST /groups/switch` answer with the landing table above, and link a lone group's…

- `POST /groups/switch` now sets `pc_group` and answers with `HX-Redirect` (or a 303 for a plain post) to a constructed landing path: `/record` with a known `mode` and positive numeric `season` from `/record` or `/record/members/{id}`, `/pickem` without the old `week` from `/pickem`, and `/groups/{id}/week` everywhere else. It never echoes `HX-Current-URL`.
- The lone group name in the top bar now links to `/groups/{id}/week` instead of `/groups`.
- Added table tests for every landing case, missing/bad headers, foreign hosts, bad seasons, unknown modes, and non-members; added a full server-level test that switches from a group 1 slip and week page, follows the redirect, and confirms `pc_group` stays on group 2.
- Updated `docs/concepts/groups.md` and `docs/reference/routes.md` for the new switch behavior and header link.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- Phase 2 can build the back arrow and trail on top of the redirect flow; the layout's `hx-post="/groups/switch"` form already sends `HX-Current-URL` automatically.
- `refresh` in `internal/groups/handlers.go` is still used by invite reset, so it remains.

## Files touched

- `cmd/server/groups_switch_test.go`
- `docs/concepts/groups.md`
- `docs/reference/routes.md`
- `internal/groups/handlers.go`
- `internal/groups/handlers_test.go`
- `internal/web/layout_test.go`
- `web/templates/layout.html`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
