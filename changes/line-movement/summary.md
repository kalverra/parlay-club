---
slug: line-movement
run: 20261230-173439-line-movement
outcome: done
generated: 2026-12-30T18:13:58Z
---

# Run summary: line-movement

## Outcome

- Status: done
- Branch: line-movement
- Close-out: written
- Close: pending
- Final verdict: no final review

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 9
- Duration: 38m0s
- Cost: $1.65
- Fresh input tokens: 2273396
- Cache read tokens: 57737098
- Cache write tokens: 0
- Output tokens: 381796

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 10007473 | $1.05 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 50384817 | $0.61 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 19m0s | 50% |
| Worker commands | 4m5s | 11% |
| Worker other | 57s | 3% |
| Gate checks | 2m39s | 7% |
| Review | 11m16s | 30% |
| Other | 3s | 0% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify lint` | other | 3 | 39s |
| `good-vibes verify lint test` | other | 2 | 33s |
| `go test -short ./...` | test | 3 | 30s |
| `good-vibes verify test` | other | 2 | 19s |
| `COOKIE=$(awk '$6=="pc_session"{print $7}' /tmp/pc.cookies)` | other | 3 | 11s |

Duplicate work:

- `go test -short ./...`: 3 runs, 30s; the gate ran `test` 7 times, 57s.
## Phases

### Phase 1: Schema, pre-game odds history, and placement snapshot storage

Tasks:

- [x] Add migration `0052_line_movement.sql` creating `odds_history` and `leg_placement_snapshots`, wire deduplicated pre-kickoff primary-market (`is_alt = 0`) snapshot recording into `Store.UpsertOdds`, add first-seen week history queries (`FirstSeenOddsForWeek`) and placement snapshot CRUD on `db.Store`, prune settled-week `odds_history` in `Store.PruneSettledWeeks`, update `internal/sandbox/reset.go` and `internal/prodclone/rewind.go`, update `docs/reference/schema.md` and `docs/concepts/data-refresh.md`, and add store, prune, sandbox, and rewind tests.

Phase totals: 2 checkpoints, 7m10s, $0.34, 9782915 input / 73952 output / 9453306 cache read / 0 cache write tokens

Checkpoints: task-1, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Add migration `0052_line_movement.sql` creating `odds_history` and…

- Added `0052_line_movement.sql` creating `odds_history` and `leg_placement_snapshots` with their indexes.
- Wired deduplicated pre-kickoff primary (`is_alt = 0`) snapshot recording into `Store.UpsertOdds` inside the existing write transaction, with no extra API calls, and pruned settled-week `odds_history` in `Store.PruneSettledWeeks`.
- Added `Store.OddsHistoryForGame`, `Store.FirstSeenOddsForWeek`, and placement snapshot CRUD (`UpsertLegPlacementSnapshots`, `LegPlacementSnapshotsForSlipUser`, `DeleteLegPlacementSnapshots`, `DeleteLegPlacementSnapshotsForSlip`).
- Updated sandbox reset, prodclone rewind/unsynced-slate cleanup, `docs/reference/schema.md`, and `docs/concepts/data-refresh.md`.
- Added store, first-seen query, placement CRUD, prune, sandbox reset, and prodclone rewind tests.

### Phase review fix

- Dropped `line_key` from the `recordOddsHistory` dedup lookup and its lookup index, so it compares line and price against the newest snapshot for the selection and records a line that reverts to an earlier number.
- Skipped incoming rows with `Price == 0` so a missing quote never becomes a permanent opening snapshot.
- Added tests for line reversion, zero-price skipping, and placement snapshot upsert/delete rollback inside an outer `store.Tx`.
- Listed `odds_history` and `leg_placement_snapshots` in the sandbox replay reset table list and updated the schema doc for the lookup index and zero-price rule.

### Phase 2: Per-member placement capture and market-aware movement evaluator

Tasks:

- [x] Add `internal/analyzer/movement.go` (`EvaluateMovement`, `CompareQuote`, noise thresholds, and `HitChance` integration) with exhaustive table-driven unit tests across spreads, totals, moneylines, props, alt lines, and all three perspectives (`market`, `unplaced`, `placed`).
- [x] Hook `slips.Service.SetPlaced`, `SetWager`, and `clearPlacedForEdit` to capture and clear `leg_placement_snapshots` (respecting Co-Op staggered placement and Versus member isolation), attach viewer-only `PlacementSnapshots` in `slips.LoadView` (omitted when `viewerID == 0`), and add service and privacy tests.

Phase totals: 3 checkpoints, 10m39s, $0.41, 9224223 input / 114165 output / 8819068 cache read / 0 cache write tokens

Checkpoints: task-2, task-3, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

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

### Phase 3: Unified movement badge across pick board, open slips, and placed slips

Tasks:

- [x] Attach cached first-seen opening quotes to primary rows in `internal/board/loader.go` and add `internal/web/movement.go` + shared `{{template "line-movement" ...}}` partial in `web/templates/partials.html` (pairing every before/after price via `price-chance`), wiring it into pick-board rows and tray drift strips while keeping **Sync line** intact, with board and pick handler tests.
- [x] Wire `{{template "line-movement" ...}}` into open slip legs and locked/placed slip legs (replacing numeric-only `LegDriftView` while preserving split-book attribution, the quiet export drift count, and share-page redaction of per-member placement snapshots), update `docs/concepts/slips.md`, and add slip/export/share rendering tests.

Phase totals: 4 checkpoints, 19m49s, $0.89, 40739608 input / 190557 output / 39266140 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, phase-3-review-2, phase-3-review-3 Review fixes: 2 Integration checks: 0

#### Done

### Task 4: Attach cached first-seen opening quotes to primary rows in `internal/board/loader.go`…

- `board.Loader` now caches `FirstSeenOddsForWeek` per week and `OddsVersion`, attaching `OpeningLine`/`OpeningPrice` to primary `board.Row`s in both `LoadWeek` and `LoadGame` (each row uses its primary book's opening quote; alt rows stay untouched).
- Added `internal/web/movement.go` with `LineMovementView` and market/unplaced builders, plus the shared `{{template "line-movement" ...}}` partial that renders directional pills and a one-tap detail disclosure with every before/after price paired through `price-chance`.
- Wired neutral `Opened → Now` movement onto pick-board rows (paired O/U line shifts on the group header, per-row line and price shifts on single-side rows) and upgraded picked board/tray drift strips to the shared movement view while keeping the one-tap **Sync line** form.
- Added board loader tests for first-seen opening attachment, caching/invalidation, per-book openings, and alt exclusion, plus pick handler tests for neutral market movement and the upgraded picked/tray movement with Hit chances.

### Task 5: Wire `{{template "line-movement" ...}}` into open slip legs and locked/placed slip legs…

- Added `buildLegMovementViews` in `internal/web/movement.go` to compare saved/original legs or viewer placement snapshots against current stored odds, preferring the placement book then the viewer's home book and falling back to the stored leg quote; split-book line moves keep `FD`/`DK` attribution and open slips include the first-seen opening quote.
- Wired `{{template "line-movement" ...}}` through `LegView.Movement` into open Co-Op and Versus leg rows, locked/placed Co-Op leg rows, revealed Versus locked tickets, and public share member rows, removing the rendered numeric `LegDriftView` pill while preserving the export card's quiet moved-leg count.
- Kept placement snapshots viewer-only (nil for viewer `0`) and hid them on the authenticated share-card preview too, so share surfaces always render the unplaced comparison.
- Updated `docs/concepts/slips.md` with the line-movement model and added open-slip, placed-perspective, and public-share redaction rendering tests in `internal/web/line_movement_test.go`.

### Phase review fix

- `savedLegQuotePoint` was folded into `legStoredQuotePoint`, which now handles both baseline and fallback use with the stored `(leg.Line, leg.Odds)` pair, so a re-synced leg no longer invents a saved quote from `original_line` plus the new line's price or keeps the "sync to update your slip" caption when it already matches the market; `original_line` still feeds the export footer's moved-leg count only.
- `buildLegMovementViews` evaluates the baseline against every candidate book quote and uses the first quote that clears the movement threshold, preserving split-book `FD`/`DK` attribution even when the preferred book still sits at the baseline.
- Placement snapshots now default their Hit chance to implied (`NoVig` false) because `hit_pct` does not persist whether it came from the fair resolver or the raw price fallback.
- Removed the write-only `PickRowView.DriftNote` and `TrayLegView.DriftNote` fields, their assignments, and the unreachable `pick-drift-strip` fallback branch, and clarified in `docs/concepts/slips.md` that the first-seen opening row is open-slip only.
- Added tests for re-synced legs, single-book moves, and the authenticated share-card preview's `hidePlacement` path, and updated the locked drift test to auto-sync after its initial badge; ran the 375px browser check in both `paper-turf` and `redzone` on the open slip, pick board, and locked placed slip with no horizontal overflow and readable disclosure text.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
