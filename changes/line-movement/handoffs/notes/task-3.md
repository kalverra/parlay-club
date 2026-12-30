# Task 3: Per-member placement capture and market-aware movement evaluator

## Done

- Added `internal/slips/placement.go` to snapshot each target leg's live book quote, line, price, and Hit chance at placement, falling back to the stored leg quote when no quote exists.
- Hooked `slips.Service.SetPlaced`, `SetWager`, and `clearPlacedForEdit` to capture, refresh, and clear `leg_placement_snapshots` inside the existing write transactions, including staggered Co-Op placement and Versus own-leg isolation.
- Added viewer-only `PlacementSnapshots` to `slips.View` in `LoadView`, skipping the snapshot query entirely when `viewerID <= 0`.
- Added placement lifecycle, fallback, Versus isolation, Co-Op edit clearing, and `LoadView` privacy tests in `internal/slips/placement_test.go`, plus updated the `ViewStore` test fake.

## Deviations

- The design mentions `slips.ViewerView`, which does not exist; `PlacementSnapshots` lives on `slips.View`.
- `SetWager` on a non-OPEN slip refreshes snapshots even when the member was already placed, preserving their existing `placed_at` timestamp.
- With no home book, placement quotes try FanDuel then DraftKings, then fall back to the stored leg quote; a set home book is tried alone before the stored fallback.
- `RemoveMember` also deletes that member's placement snapshots on the slip for hygiene even though leg/slip deletes already cascade.

## Open issues

- None.

## Next-phase notes

- Read snapshots from `slips.View.PlacementSnapshots`; they are populated by `LoadView` for signed-in viewers and nil for viewer `0`. `LoadViews` does not load them yet, so any batched home/live surface that needs placed movement will need an explicit load or a batched store query.
- Snapshot fields are `Book` (normalized book key or empty on fallback), `Line`, `Price`, `HitPct` (`1..99` or nil), and `PlacedAt`; each viewer only sees their own member snapshots.
- `SetWager` on an OPEN slip still does not mark placed or snapshot; non-OPEN slips auto-mark placed and snapshot.

## Commit

feat(slips): snapshot placed leg quotes per member

Placement movement needs each member's own line, price, and Hit chance so staggered Co-Op placements and private Versus tickets can be judged against the market later. This captures snapshots when members place or save wagers on non-open slips, clears them on unplace/edit, and exposes only the viewer's own rows.
