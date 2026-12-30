# Phase 2 fix: Per-member placement capture and market-aware movement evaluator

## Done

- `SetWager` now captures placement snapshots only on the nil-to-set transition of `placed_at`, leaving an existing placed quote final and aligned with `SetPlaced`, and its test asserts a second wager save keeps the stored -115 snapshot.
- Replaced the Versus snapshot-clear assertion with a pick-changing `UpdateLeg` so the leg row survives and the clear cannot pass through the foreign-key cascade; Ben's snapshot stays intact.
- Added `TestRemoveMemberClearsTheirPlacementSnapshots` covering a legless member's rows for another member's leg on a Co-Op slip.
- Added `sideNo = "NO"` beside the other side constants in `internal/analyzer/rules.go` and used it in `movementLineBuyDelta`.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `UpdateLeg` clears placement only when `pickChanged` is true; a same-selection line or price change leaves placement snapshots in place.
- `SetWager` on a non-OPEN slip still auto-places a member who has not placed, then snapshots once; later wager edits never rewrite that snapshot.

## Commit

fix(slips): keep placed quotes final and cover clears

A placed quote should describe when the member placed, not the last time they edited a stake, and the Versus clear must stay proven without the leg cascade hiding it. The new RemoveMember and side-constant changes close the remaining review gaps.
