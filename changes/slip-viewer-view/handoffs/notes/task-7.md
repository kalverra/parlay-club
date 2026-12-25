# Task 7 handoff

## Done

- Added a call guard test in `internal/web` that parses non-test Go files and fails on any `LegsForSlip`, `LegsForSlips`, or `LegByID` call outside the allowlisted `loadLeg` and manage-slip settings callers.
- Added a route walk test that discovers every registered GET slip or leg route, signs in as the opponent on an unrevealed Versus slip, and checks no response carries the hidden leg's selection, player, player ID, or line; after reveal the same walk sees the pick on the slip page.
- Unexported `VisibleLegsForViewer` to `visibleLegsForViewer` and moved its direct test coverage onto `LoadPicks`.
- Updated "Slip modes and Versus slips" in `docs/concepts/slips.md` and added a "Versus privacy" section with a mermaid diagram under Cross-cutting concerns in `ARCHITECTURE.md`.

## Deviations

- The design allowlist mentioned "recent graded slips (already revealed)", but after Tasks 5 and 6 no raw leg read remains for recent graded slips; the allowlist covers `loadLeg` and the two manage-slip callers instead.

## Open issues

- None.

## Next-phase notes

- The route walk cancels the `/slips/{id}/events` SSE stream on its first flush and substitutes a seeded public roster player for `{playerID}` routes so the walk exercises real handlers without waiting on stream deadlines.
- `good-vibes docs lint` reports no errors; only pre-existing warnings outside this task's docs.

## Commit

test(web): guard Versus slip privacy

Viewer views keep raw legs inside internal/slips, but nothing stopped a future handler from reading them directly or a new route from exposing a hidden pick. The call guard and route walk lock those doors, the visibility helper is unexported, and the docs describe the boundary.
