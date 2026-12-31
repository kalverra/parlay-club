## Done

- Made a failed `LoadAddTargets` read on bet research answer 500 through `BetResearchView.AddTargetsError`, matching the chooser, instead of rendering a false "no open slips" reason.
- Removed the unused `Kind` field from `BetAddTargetView`; templates and code now use `IsDraft` alone.
- Added a reader test proving a missing requested slip ID is skipped while the open slips and draft target still return with no error.
- Reworded the `betAddTargetViews` and `betAddReasonText` comments to cover both the chooser and the research page.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `renderBet` refuses the page with 500 when `BetResearchView.AddTargetsError` is set, so the add block never renders from a failed read.
- `BetAddTargetView` uses `IsDraft` alone; `Kind` is gone.

## Commit

fix(web): align add-target read errors

A failed add-target read on bet research used to render a false reason sentence while the chooser returned 500. Both surfaces now fail the same way, the view keeps one draft marker, and a stale or deleted requested slip is proven harmless.
