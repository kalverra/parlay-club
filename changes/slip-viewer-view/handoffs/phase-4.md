# Phase 4: Phase 4: Lock the door

## Done

### Task 7: Add the route walk and the call guard, and unexport `VisibleLegsForViewer`. Update…

- Added a call guard test in `internal/web` that parses non-test Go files and fails on any `LegsForSlip`, `LegsForSlips`, or `LegByID` call outside the allowlisted `loadLeg` and manage-slip settings callers.
- Added a route walk test that discovers every registered GET slip or leg route, signs in as the opponent on an unrevealed Versus slip, and checks no response carries the hidden leg's selection, player, player ID, or line; after reveal the same walk sees the pick on the slip page.
- Unexported `VisibleLegsForViewer` to `visibleLegsForViewer` and moved its direct test coverage onto `LoadPicks`.
- Updated "Slip modes and Versus slips" in `docs/concepts/slips.md` and added a "Versus privacy" section with a mermaid diagram under Cross-cutting concerns in `ARCHITECTURE.md`.

### Phase review fix

- `loadLeg` now calls `resolveVisibleLeg` for the single leg lookup, group membership, and `slips.LegVisible` check, then `loadSlip` for active-group handling; the guard allowlist keeps only `resolveVisibleLeg`.
- The route walk now sets `game` and `player_id` alongside the other query values, so `pick/detail` and the research player override actually run.
- The after-reveal walk also asserts the `/research/players/{espnID}` response contains the leg's line.
- Added a test where a signed-in user outside a Co-Op slip's group requests the research player override and does not see the leg's line.
- Updated `ARCHITECTURE.md` to list the full query value set.

## Deviations

### Task 7

- The design allowlist mentioned "recent graded slips (already revealed)", but after Tasks 5 and 6 no raw leg read remains for recent graded slips; the allowlist covers `loadLeg` and the two manage-slip callers instead.

## Open issues

### Task 7

- None.

## Next-phase notes

### Task 7

- The route walk cancels the `/slips/{id}/events` SSE stream on its first flush and substitutes a seeded public roster player for `{playerID}` routes so the walk exercises real handlers without waiting on stream deadlines.
- `good-vibes docs lint` reports no errors; only pre-existing warnings outside this task's docs.

## Files touched

- `ARCHITECTURE.md`
- `docs/concepts/slips.md`
- `internal/research/player.go`
- `internal/slips/versus.go`
- `internal/slips/versus_test.go`
- `internal/slips/view.go`
- `internal/web/research.go`
- `internal/web/slips.go`
- `internal/web/versus_call_guard_test.go`
- `internal/web/versus_lobby_test.go`
- `internal/web/versus_route_walk_test.go`

## Run log

- Mode: 
- Checkpoints: task-7, phase-4-review-2, phase-4-review-3
- Verify: verify passed: gv-fix 100ms, generate 400ms, mod 0s, lint 6.9s, test 5.8s, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
