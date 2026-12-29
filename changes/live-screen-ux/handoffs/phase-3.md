# Phase 3: Phase 3: Live-safe per-leg research toggle on `/live`

## Done

### Task 5: Add `GET /research/legs/{id}/preview` in `internal/web/research.go` (guarded by group…

- Added `research.Service.LoadTeamContext` in `internal/research/bet.go` to load cached game EPA, weather, and injuries without requiring pre-kickoff odds rows.
- Added `GET /research/legs/{id}/preview` in `internal/web/research.go` guarded by group membership and `slips.LegVisible` via `resolveVisibleLeg`, returning 404 for missing, malformed, foreign-group, or hidden pre-reveal Versus legs.
- Registered `research-leg-preview` in `internal/web/render.go`, `live-leg-research` in `internal/web/engagement.go`, and `/research/legs/{id}/preview` in `nonScreenRoutes` (`internal/web/engagement_test.go`) and `nonPageGETRoutes` (`cmd/server/navigation_test.go`).
- Added `LegView.LiveResearchURL` in `internal/web/slips.go`, defined `research-leg-preview` and `live-leg-research-disclosure` in `web/templates/partials.html`, and wired the lazy `Research ▾` `<details>` toggle onto `/live` and single-slip live leg rows (omitted on `OTHER`/unlinked legs and share views).
- Added post-kickoff handler tests in `internal/web/live_test.go`, Versus privacy coverage in `internal/web/versus_leg_privacy_test.go` and `internal/web/versus_route_walk_test.go`, and updated `docs/reference/routes.md` and `docs/concepts/slips.md`.

## Deviations

### Task 5

- Reused the existing `resolveVisibleLeg` helper in `internal/web/slips.go` instead of calling raw leg store methods directly, satisfying the AST guard in `internal/web/versus_call_guard_test.go`.
- Registered `live-leg-research` in `internal/web/engagement.go` and `research-leg-preview` in `internal/web/render.go` as required by the repo's engagement allowlist and partial registry.

## Open issues

None.

## Next-phase notes

### Task 5

All Phase 3 work for `live-screen-ux` is complete; ready for verification and close-out.

## Files touched

- `cmd/server/navigation_test.go`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/research/bet.go`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `internal/web/live_test.go`
- `internal/web/render.go`
- `internal/web/research.go`
- `internal/web/slips.go`
- `internal/web/versus_leg_privacy_test.go`
- `internal/web/versus_route_walk_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: gv-fix reused, generate reused, changed: web/static/app.css, mod 0s, lint 3.3s, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
