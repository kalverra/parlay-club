# Phase 3: Phase 3: Remove inline pick-board search bars and retire slip-only suggest route

## Done

### Task 5: Remove `#pick-q`, `#pick-suggestions`, and `#pick-detail-q` from…

- Removed the inline `#pick-q` slate search, `#pick-suggestions` listbox, and mobile `#pick-detail-q` filter from `web/templates/partials.html`, keeping `#pick-state` as a standalone hidden block inside `#pick-body`.
- Switched every `hx-include="#pick-state, #pick-q"` site to `hx-include="#pick-state"`, including shelf and starter-base forms.
- Retired `fieldQ` and `?q=` board filtering in `pick_state.go` / `pick.go`; legacy `?q=` parameters are ignored and dropped from pushed URLs while `ForSlate` clears `Q` defensively.
- Deleted `internal/web/suggest.go` (`GET /slips/{id}/pick/suggest`), its `search-suggestions` template/render registration, route-table entries, tests, and the dead pick-board combobox controller in `web/static/app.js`.
- Updated affected pick/board tests and documented the retired inline search plus the signed-in header search overlay/endpoint in `docs/reference/routes.md` and `docs/concepts/slips.md`.

### Phase review fix

- Replaced the retired search copy in the slate empty state with an active window message that points back to Any time, and added an HTTP test for a window filter that leaves no cards.
- Added a narrowed-category branch to the open-game empty state (naming the active category and pointing to All), updated its test, and noted the window empty state in `docs/concepts/slips.md`.
- Removed the dead `q` hidden input from the pick swap sheet and the no-op `s.Q = ""` clear in `ForSlate` while keeping the retired inputs, suggest route, and `fieldQ` wiring gone.

## Deviations

### Task 5

None. No engagement allowlist entries were dead after the cleanup, so `engagementTapNames` stays unchanged; every allowlisted name is still used by a template control.

## Open issues

None.

## Next-phase notes

### Task 5

- All design TODO phases are implemented. Close out the change and fold it into an ADR with `good-vibes close` / `good-vibes done universal-search`.
- Full `go test -short ./...` and `good-vibes docs lint` pass (0 docs errors).

### Phase review fix

- The pick board now has no inline search wiring; empty states cover the active signal, window, and category filters.

## Files touched

- `cmd/server/navigation_test.go`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/build_unified_test.go`
- `internal/web/engagement_test.go`
- `internal/web/featured_shelf.go`
- `internal/web/featured_shelf_mount_test.go`
- `internal/web/featured_shelf_test.go`
- `internal/web/pick.go`
- `internal/web/pick_state.go`
- `internal/web/pick_state_internal_test.go`
- `internal/web/pick_state_test.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `internal/web/routes.go`
- `internal/web/slips_unit_test.go`
- `internal/web/starter_bases_pick_test.go`
- `internal/web/suggest.go`
- `internal/web/suggest_test.go`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint 9.2s, test 6.7s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
