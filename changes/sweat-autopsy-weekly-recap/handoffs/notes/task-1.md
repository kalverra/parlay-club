## Done

- Implemented `progress.SweatAutopsy` and pure `progress.BuildSweatAutopsy` in `internal/progress/autopsy.go`.
- Filtered combined slip snapshots (`LegID == nil`), sorted chronologically by `(RecordedAt, ID)`, extracted live peaks/troughs (falling back to non-terminal rows when no `LIVE` point exists), and found the largest directional swing (`>= 500 bps`) with fallback to the largest absolute step.
- Added deciding-leg attribution: `Sole killer` (single lost leg, with `SoleKillerUserID`), `Legs missed` (multiple lost legs), and `Clutch leg` (longest-odds winning leg, tiebreaking by lowest `Leg.ID`).
- Added deterministic sharp-friend headlines and graceful zero-snapshot degradation while suppressing non-graded, `PUSH`, Versus, and empty slips.
- Added unit tests in `internal/progress/autopsy_test.go` covering suppression, `LOST` peak/swing/sole-killer, multi-loser `LOST`, `WON` survival dip and clutch-leg tiebreak, wire-to-wire `WON` with swing fallback, and zero-snapshot degradation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Task 2 can call `progress.BuildSweatAutopsy(slip, legs, userNames, snapshots)` directly from `internal/web/slips.go` and `internal/web/share.go` using the snapshots already loaded by `LiveProbSnapshotsForSlip`.
