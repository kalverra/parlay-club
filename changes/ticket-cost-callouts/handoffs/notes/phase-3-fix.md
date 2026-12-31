# Phase 3 fix

## Done

- Restored the screen-reader severity label in the `leg-link` summary and the opened severity header, and set `SeverityLabel` on the callout view (`Red` for `CalloutConflict`, `Yellow` otherwise).
- Removed `calloutKindFallback`; `calloutView` now reads `callout.Kind` directly from the analyzer.
- Dropped the dead `seenLink` second-pass de-duplication in `finalizeTicketCheck`.
- Matched `docs/reference/analyzer-rules.md` to the catalog's `Injury status` label and noted that the live finding's `Short` is the player's listed status.
- Stabilized `TestSingleflightFailureLogsOnce/runFlightEnrich` by waiting for every caller goroutine to start before releasing the held flight, so the test no longer fails when callers are scheduled late.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`LegLinkView` now always carries `SeverityLabel` for findings and callouts, and the `leg-link` partial renders it both as screen-reader text in the closed row and as a visual header in the opened body.

## Commit

fix(web): restore leg severity and steady flight test

Severity could only be seen through color on leg-link rows, the callout view re-derived a kind the analyzer already sets, and the singleflight test released callers before they had started. Restoring the label, reading the analyzer's kind, and synchronizing the test keep the rows accessible, the mapping in one module, and the suite reliable.
