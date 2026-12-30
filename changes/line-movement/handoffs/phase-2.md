# Phase 2: Phase 2: Per-member placement capture and market-aware movement evaluator

## Done

### Task 2: Add `internal/analyzer/movement.go` (`EvaluateMovement`, `CompareQuote`, noise…

- Added `internal/analyzer/movement.go` with `QuotePoint`, `QuoteComparison`, `LineMovement`, `CompareQuote`, and `EvaluateMovement`, covering spread, total, team total, prop, moneyline, and anytime-TD movement with market, unplaced, and placed perspectives.
- Implemented the `.5` line threshold, `1.5` percentage-point implied-price threshold, exact-line alt handling, and `market.Other`/zero-price guards.
- Added `QuotePointFromPrice` for the raw implied `HitChance` fallback while preserving caller-supplied fair `HitChance` values through movement results.
- Added exhaustive table-driven tests in `internal/analyzer/movement_test.go` covering every market family, all three perspectives, threshold boundaries, jitter filtering, alt-line mismatches, paired headers, and `HitChance` preservation.

### Task 3: Hook `slips.Service.SetPlaced`, `SetWager`, and `clearPlacedForEdit` to capture and…

- Added `internal/slips/placement.go` to snapshot each target leg's live book quote, line, price, and Hit chance at placement, falling back to the stored leg quote when no quote exists.
- Hooked `slips.Service.SetPlaced`, `SetWager`, and `clearPlacedForEdit` to capture, refresh, and clear `leg_placement_snapshots` inside the existing write transactions, including staggered Co-Op placement and Versus own-leg isolation.
- Added viewer-only `PlacementSnapshots` to `slips.View` in `LoadView`, skipping the snapshot query entirely when `viewerID <= 0`.
- Added placement lifecycle, fallback, Versus isolation, Co-Op edit clearing, and `LoadView` privacy tests in `internal/slips/placement_test.go`, plus updated the `ViewStore` test fake.

### Phase review fix

- `SetWager` now captures placement snapshots only on the nil-to-set transition of `placed_at`, leaving an existing placed quote final and aligned with `SetPlaced`, and its test asserts a second wager save keeps the stored -115 snapshot.
- Replaced the Versus snapshot-clear assertion with a pick-changing `UpdateLeg` so the leg row survives and the clear cannot pass through the foreign-key cascade; Ben's snapshot stays intact.
- Added `TestRemoveMemberClearsTheirPlacementSnapshots` covering a legless member's rows for another member's leg on a Co-Op slip.
- Added `sideNo = "NO"` beside the other side constants in `internal/analyzer/rules.go` and used it in `movementLineBuyDelta`.

## Deviations

### Task 2

- Added `Moved bool` to `LineMovement`, plus exported `QuoteComparison` and `QuotePointFromPrice`. `Direction` is always neutral for the market perspective, so `Moved` distinguishes a neutral market shift from no change.
- A line move with no directional side (such as a paired total header passed with an empty side) still reports the market-perspective numeric shift, while unplaced and placed perspectives stay neutral instead of guessing a direction.

### Task 3

- The design mentions `slips.ViewerView`, which does not exist; `PlacementSnapshots` lives on `slips.View`.
- `SetWager` on a non-OPEN slip refreshes snapshots even when the member was already placed, preserving their existing `placed_at` timestamp.
- With no home book, placement quotes try FanDuel then DraftKings, then fall back to the stored leg quote; a set home book is tried alone before the stored fallback.
- `RemoveMember` also deletes that member's placement snapshots on the slip for hygiene even though leg/slip deletes already cascade.

### Phase review fix

- None.

## Open issues

### Task 2

- None.

### Task 3

- None.

### Phase review fix

- None.

## Next-phase notes

### Task 2

- APIs: `EvaluateMovement(market, side string, isAlt bool, perspective MovePerspective, from, to QuotePoint) LineMovement` and `CompareQuote(market, side string, isAlt bool, from, to QuotePoint) QuoteComparison`.
- `QuotePoint.Hit` is carried verbatim into `LineMovement.From` and `To`; resolve fair chances with `FairProbResolver.HitChance` or `GradeLeg`, and use `QuotePointFromPrice` only as the raw implied fallback.
- Check `movement.Moved` and `movement.NumericDir` for whether a real shift exists, especially under `MovePerspectiveMarket` where `Direction` stays `MoveNeutral`. Unplaced is favorable when `BuyDelta > 0`; placed flips the sign.
- `YES` and `NO` sides follow `OVER` and `UNDER` line-direction rules. Alt legs with mismatched lines return no movement.

### Task 3

- Read snapshots from `slips.View.PlacementSnapshots`; they are populated by `LoadView` for signed-in viewers and nil for viewer `0`. `LoadViews` does not load them yet, so any batched home/live surface that needs placed movement will need an explicit load or a batched store query.
- Snapshot fields are `Book` (normalized book key or empty on fallback), `Line`, `Price`, `HitPct` (`1..99` or nil), and `PlacedAt`; each viewer only sees their own member snapshots.
- `SetWager` on an OPEN slip still does not mark placed or snapshot; non-OPEN slips auto-mark placed and snapshot.

### Phase review fix

- `UpdateLeg` clears placement only when `pickChanged` is true; a same-selection line or price change leaves placement snapshots in place.
- `SetWager` on a non-OPEN slip still auto-places a member who has not placed, then snapshots once; later wager edits never rewrite that snapshot.

## Files touched

- `internal/analyzer/movement.go`
- `internal/analyzer/movement_test.go`
- `internal/analyzer/rules.go`
- `internal/slips/placement.go`
- `internal/slips/placement_test.go`
- `internal/slips/rules.go`
- `internal/slips/view.go`
- `internal/slips/view_test.go`
- `internal/slips/wagers.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3, phase-2-review-2
- Verify: verify passed: gv-fix 200ms, generate 600ms, mod 0s, lint 22.4s, test 7.1s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
