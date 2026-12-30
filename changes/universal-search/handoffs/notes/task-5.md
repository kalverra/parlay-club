## Done

- Removed the inline `#pick-q` slate search, `#pick-suggestions` listbox, and mobile `#pick-detail-q` filter from `web/templates/partials.html`, keeping `#pick-state` as a standalone hidden block inside `#pick-body`.
- Switched every `hx-include="#pick-state, #pick-q"` site to `hx-include="#pick-state"`, including shelf and starter-base forms.
- Retired `fieldQ` and `?q=` board filtering in `pick_state.go` / `pick.go`; legacy `?q=` parameters are ignored and dropped from pushed URLs while `ForSlate` clears `Q` defensively.
- Deleted `internal/web/suggest.go` (`GET /slips/{id}/pick/suggest`), its `search-suggestions` template/render registration, route-table entries, tests, and the dead pick-board combobox controller in `web/static/app.js`.
- Updated affected pick/board tests and documented the retired inline search plus the signed-in header search overlay/endpoint in `docs/reference/routes.md` and `docs/concepts/slips.md`.

## Deviations

None. No engagement allowlist entries were dead after the cleanup, so `engagementTapNames` stays unchanged; every allowlisted name is still used by a template control.

## Open issues

None.

## Next-phase notes

- All design TODO phases are implemented. Close out the change and fold it into an ADR with `good-vibes close` / `good-vibes done universal-search`.
- Full `go test -short ./...` and `good-vibes docs lint` pass (0 docs errors).

## Commit

refactor(search): retire inline pick-board search

Header search now covers games, players, and lines from one cached endpoint, so the pick board no longer needs its own search inputs or autocomplete route. Removing the old query filtering also keeps legacy bookmarks from trapping people in a filtered board.
