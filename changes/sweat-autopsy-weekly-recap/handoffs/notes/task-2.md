## Done

- Added `Autopsy progress.SweatAutopsy` to `SlipView` and refactored `loadSlipCharts` into `loadSlipChartsAndAutopsy` (returning `slipSnapshotArtifacts`) in `internal/web/slips.go` so `LiveProbSnapshotsForSlip` runs once for both charts and settled non-Versus `WON`/`LOST` autopsies while keeping `buildSlipPage` under the gocyclo threshold.
- Added the phone-first `slip-autopsy` partial in `web/templates/partials.html` (peak/dip Hit chance, biggest swing and play note when snapshots exist, deciding leg/owner/odds, no personal wagers or admin controls) and rendered it below the hero card in `slip-panel` (`#slip-autopsy`) and `slip-share-view` (`data-slip-autopsy`, covering `#slip-share-card` and public `/s/{token}` without duplicate DOM IDs).
- Added handler tests in `internal/web/share_test.go` (`TestSweatAutopsyOnSettledAndSharedSlips`) verifying snapshot-backed `LOST` sole-killer autopsy rendering, wager omission on `#slip-share-card` and `/s/{token}`, snapshot-free `WON` degradation, and `PUSH` suppression.
- Documented **Sweat Autopsy** in `GLOSSARY.md` and `docs/concepts/slips.md`.

## Deviations

- `internal/web/share.go` delegates directly to `slipHandlers.slipPageData` (`buildSlipPage`), so attaching `Autopsy` in `internal/web/slips.go` wired `/s/{token}` automatically with no code change required in `internal/web/share.go`.

## Open issues

- None.

## Next-phase notes

- Phase 2 can add `LiveProbSnapshotsForSlips` and `SettledWeeksForGroup` in `internal/db`, then reuse `progress.BuildSweatAutopsy` in `internal/record/recap.go`.
- Phase 3 will add the standalone `#slip-autopsy-share-card` capture target and **Share Autopsy** button alongside `/recap`.

## Commit

feat(web): render Sweat Autopsy on settled and shared slips

Settled Co-Op and Single-Player slips now show peak/dip live Hit chance, biggest swing note, and deciding leg on the hub, share card dialog, and public share page using the existing snapshot read.
