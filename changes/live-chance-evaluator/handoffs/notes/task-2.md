## Done

- Updated `buildGroupOverviewPage` in `internal/web/home.go` to filter `ws.Visible` with `legsForUser(ws.Visible, in.ViewerID)` when `ws.Slip.Mode.IsVersus()`, so Versus spotlight cards evaluate only the viewer's ticket and hide the live bar when the viewer has no legs.
- Added the `"versus spotlight evaluates only the viewer ticket"` subtest in `internal/web/home_overview_test.go` covering a slip member with legs (50% instead of combined 25%), a slip member with no legs (no live bar, status line preserved), and a non-member (no live bar, status line preserved).
- Updated the `/groups/{id}/week` spotlight description in `docs/concepts/groups.md` to document Versus ticket scoping.
- Verified with `go test -short ./internal/web -run 'TestBuildGroupOverviewPageStates|TestGroupWeekSpotlightLiveProgress'` and `good-vibes docs lint` (0 errors).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can move `internal/refresh/live_snapshots.go` to `progress.Week` (merging its two load paths) and add the snapshot half of the parity test, plus update `docs/reference/odds-math.md`.
