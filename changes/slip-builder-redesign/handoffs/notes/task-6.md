# Task 6 handoff

## Done

- Wrapped the tray's existing `slip-compounding-card` staircase in a `details` disclosure whose summary reads `How chance adds up` followed by the ladder percents (`data-tray-ladder`, `data-tray-ladder-summary`).
- Dropped the sheet's `Your picks` header and kept the pick count as a progress line below the legs (`data-tray-progress`).
- Updated the tray payout and review assertions in `pick_test.go` to pin the disclosure and the removed header.
- Rewrote the tray and dock paragraph in `docs/reference/routes.md` to describe the shared chance and profit, stake chips, and the `How chance adds up` disclosure.

## Deviations

- Multiplier and total return were already removed from the sheet hero in Task 4, so this task only dropped the `Your picks` header and moved the progress count below the legs to match `docs/concepts/slips.md`.

## Open issues

- None.

## Next-phase notes

- Phase 3 still owns the leg disclosure rows, heads-up lines from analyzer copy, and rendering `slip-review-tags` without the card wrapper; the ladder disclosure and `slip-compounding-card` layout are ready to sit alongside those rows.
- `docs/concepts/slips.md` still describes the tray's **Hit chance by legs** card and review strip in pre-redesign terms; Phase 3 updates that paragraph.

## Commit

feat(web): fold the sheet ladder into a disclosure

The slip sheet opened with a "Your picks" header and showed the hit-chance staircase as a permanent card that pushed the legs down. The staircase now lives behind a "How chance adds up" summary with its percents, and the pick count sits below the legs.
