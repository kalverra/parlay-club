## Done

- Wired `analyzer.BuildSlumpNudge` into `slipPageData` (`internal/web/slips.go`) via `loadSlumpNudge` for open slips only, skipping `LegsForSlips` and `loadRecordGrades` when the active `LOST` streak is below `analyzer.MinSlumpStreak`.
- Added `SlumpNudgeView` to `SlipPage` and rendered a compact phone-first `data-slump-nudge` card in `web/templates/partials.html` above `#slip-highlights` with a one-tap **Try Safe highlights** HTMX button (`hx-get="/slips/{{.Slip.ID}}/highlights?risk=safe"`).
- Added handler tests (`TestSlipSlumpNudge`) in `internal/web/slips_test.go` covering 3+ straight losses, locked/graded suppression, and `WON`/`PUSH` streak resets.
- Documented the slump heads-up in `docs/concepts/analyzer.md`.

## Deviations

- The web page struct is `SlipPage` (not `SlipPageData`) in `internal/web/slips.go`.
- `replay.SlipReviewSummary` exposes `ParlayLetter` and `RedCodes` but not per-slip bloat or high-hold leg counts, so `loadSlumpNudge` populates `ParlayLetter`, `RedConflicts`, and `LegCount` (from `LegsForSlips`) and leaves `HasBloat` / `HighHoldLegs` at zero.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(web): render slump heads-up on open slips

Surface active losing-streak diagnostics and a one-tap Safe highlights
shortcut on open slips so groups in a skid get non-blocking build
feedback before locking in another ticket.
