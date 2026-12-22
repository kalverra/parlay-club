# Phase 1: Phase 1: Sweat Autopsy builder and settled slip display

## Done

### Task 1: Implement pure `progress.BuildSweatAutopsy` in `internal/progress/autopsy.go` with unit…

- Implemented `progress.SweatAutopsy` and pure `progress.BuildSweatAutopsy` in `internal/progress/autopsy.go`.
- Filtered combined slip snapshots (`LegID == nil`), sorted chronologically by `(RecordedAt, ID)`, extracted live peaks/troughs (falling back to non-terminal rows when no `LIVE` point exists), and found the largest directional swing (`>= 500 bps`) with fallback to the largest absolute step.
- Added deciding-leg attribution: `Sole killer` (single lost leg, with `SoleKillerUserID`), `Legs missed` (multiple lost legs), and `Clutch leg` (longest-odds winning leg, tiebreaking by lowest `Leg.ID`).
- Added deterministic sharp-friend headlines and graceful zero-snapshot degradation while suppressing non-graded, `PUSH`, Versus, and empty slips.
- Added unit tests in `internal/progress/autopsy_test.go` covering suppression, `LOST` peak/swing/sole-killer, multi-loser `LOST`, `WON` survival dip and clutch-leg tiebreak, wire-to-wire `WON` with swing fallback, and zero-snapshot degradation.

### Task 2: Wire `Autopsy` into settled Co-Op/Single-Player views in `internal/web/slips.go` and…

- Added `Autopsy progress.SweatAutopsy` to `SlipView` and refactored `loadSlipCharts` into `loadSlipChartsAndAutopsy` (returning `slipSnapshotArtifacts`) in `internal/web/slips.go` so `LiveProbSnapshotsForSlip` runs once for both charts and settled non-Versus `WON`/`LOST` autopsies while keeping `buildSlipPage` under the gocyclo threshold.
- Added the phone-first `slip-autopsy` partial in `web/templates/partials.html` (peak/dip Hit chance, biggest swing and play note when snapshots exist, deciding leg/owner/odds, no personal wagers or admin controls) and rendered it below the hero card in `slip-panel` (`#slip-autopsy`) and `slip-share-view` (`data-slip-autopsy`, covering `#slip-share-card` and public `/s/{token}` without duplicate DOM IDs).
- Added handler tests in `internal/web/share_test.go` (`TestSweatAutopsyOnSettledAndSharedSlips`) verifying snapshot-backed `LOST` sole-killer autopsy rendering, wager omission on `#slip-share-card` and `/s/{token}`, snapshot-free `WON` degradation, and `PUSH` suppression.
- Documented **Sweat Autopsy** in `GLOSSARY.md` and `docs/concepts/slips.md`.

## Deviations

### Task 2

- `internal/web/share.go` delegates directly to `slipHandlers.slipPageData` (`buildSlipPage`), so attaching `Autopsy` in `internal/web/slips.go` wired `/s/{token}` automatically with no code change required in `internal/web/share.go`.

## Open issues

### Task 2

- None.

## Next-phase notes

### Task 1

Task 2 can call `progress.BuildSweatAutopsy(slip, legs, userNames, snapshots)` directly from `internal/web/slips.go` and `internal/web/share.go` using the snapshots already loaded by `LiveProbSnapshotsForSlip`.

### Task 2

- Phase 2 can add `LiveProbSnapshotsForSlips` and `SettledWeeksForGroup` in `internal/db`, then reuse `progress.BuildSweatAutopsy` in `internal/record/recap.go`.
- Phase 3 will add the standalone `#slip-autopsy-share-card` capture target and **Share Autopsy** button alongside `/recap`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/slips.md`
- `internal/progress/autopsy.go`
- `internal/progress/autopsy_test.go`
- `internal/web/record.go`
- `internal/web/share_test.go`
- `internal/web/slips.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix reused, changed: GLOSSARY.md, generate 500ms, mod 0s, lint reused, test 2.8s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 2
