## Done

- Folded the pre-kickoff locked `RiskVotes` result into a compact header badge (`data-risk-vote`, `data-risk-resolved`, `aria-label="Final slip risk vote"`) in `web/templates/partials.html`, omitting it when unvoted and removing the full-width `Slip risk vibe` bar.
- Updated the locked `#slip-panel` header subline to `N legs · M members` (with singular/plural handling) and moved single-slip `+ New slip` into the `⋯` overflow menu.
- Switched locked `Research` controls in `web/templates/partials.html` to `"Pill" false`.
- Updated `internal/web/slips_test.go` and `internal/web/next_test.go` to assert the header subline, overflow `+ New slip`, voted/unvoted risk badge behavior, and non-pill `Research` controls.
- Updated `docs/concepts/slips.md` to match the decluttered pre-kickoff locked card header, overflow menu, and risk-vibe badge.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 can add `original_line` to `legs` and `syncUnplacedLegLines` without further header or leg-chrome changes.
- Phase 3 will attach `LegDriftView` beside `.Selection` in the locked leg rows and declutter the inline `#slip-export` footer.

## Commit

feat(web): trim pre-lock slip header and leg chrome

Declutter the pre-kickoff locked slip card so the game-grouped picks and export actions stand out on phone screens. Moving single-slip creation into the overflow menu, folding voted risk posture into a header chip, and softening the research trigger removes visual noise without hiding any functionality.
