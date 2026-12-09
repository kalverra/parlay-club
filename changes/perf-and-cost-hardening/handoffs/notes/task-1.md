# Task 1: Slim `activity` and `shareCard` partial handlers

## Done

- Refactored `activity` in `internal/web/slips.go` to load only `Store.ActivityForSlip` and map rows with `activityViews`, bypassing `slipPageData` and all odds, game, leg, vote, and review queries.
- Refactored `shareCard` in `internal/web/slips.go` to call `shareCardData` (`buildSlipPage` with `includeExtras: false`), skipping `ActivityForSlip`, `VotesForSlip`, `siblingSlips`, `EnsureSlipShareToken`, `lockedNextKickoff`, and `highlightsURL`.
- Updated `changes/perf-and-cost-hardening/design.md` (`Approach` §1) to reflect that `slip-share-card` renders `slip-review`, leg review pills, and split-line badges.
- Added `TestActivityPartialEquivalenceAndNoOddsQuery` and `TestShareCardPartialEquivalence` in `internal/web/slips_unit_test.go` verifying byte-for-byte HTML equivalence with `slipPageData` and confirming `activity` never queries `odds`.

## Deviations

- The design originally proposed skipping `LoadSlipSignals` and `slipSplitLinesForLegs` in `shareCard` (while noting to verify every field read by `slip-share-card` in `web/templates/partials.html`). Inspecting `slip-share-view` showed it renders `slip-review`, `leg-review-pills`/`leg-live-review-pills`, and `split-line-badge`, so `shareCardData` keeps `LoadSlipSignals`, `ReviewSlip`, and `slipSplitLinesForLegs` (which already uses `OddsForGame`) to preserve rendered output equivalence. As a result, `shareCard` still triggers `OddsForWeek` indirectly via `LoadSlipSignals` until Phase 1 Task 2 scopes `LoadSlipSignals` to the slip's `games`.

## Open issues

- `shareCard` still hits `Store.OddsForWeek` through `analyzer.LoadSlipSignals` until Task 2 updates `LoadSlipSignals` to load odds only for the slip's `games`.

## Next-phase notes

- None.

## Commit

perf(web): slim activity and share-card slip partials

Avoid loading full slip page state on HTMX partial refreshes for activity and share-card views so each endpoint only fetches the data its template renders.
