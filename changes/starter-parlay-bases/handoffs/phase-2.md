# Phase 2: Phase 2: Upgrade empty-slip highlights on the slip hub and pick board

## Done

### Task 3: Add the `starter-bases-shelf` partial in `web/templates/partials.html` (with…

- Added the shared `starter-bases-shelf` partial in `web/templates/partials.html` with card badges, parlay grade, combined chance and odds, profit/boost previews, compact leg rows, SGP note, and `data-track="starter-base-add"` allowlisted in `internal/web/engagement.go`.
- Empty-slip hub highlights now serve `Loader.LoadStarterBases` through `slipStarterShelfView` when the viewer has no legs and at least two slots remain, removing the manual 2–6 leg bar and risk controls from unconstrained empty slips.
- Co-Op open-slot caps (`MaxLegs`), teammate visible legs (`SlipLegs`), Versus `ExactLegs` plus per-leg/ticket hit-chance bounds, and active Boost goals all flow into `StarterBaseOptions`; Best Fits stays in place once the viewer has legs, and one-slot empty slips fall back to clean single legs.
- Expanded `versusRuleBounds` to return both per-leg and ticket bounds and updated both current callers.
- Added hub integration tests for empty-slip load-to-Best-Fits, Co-Op teammate preservation/open-slot caps, Versus per-leg privacy, and Versus ticket bounds.

### Task 4: Surface `starter-bases-shelf` at the top of the empty pick-board slate…

- Added `pickStarterShelfView` in `internal/web/pick.go` and a `Starter` field on `PickSlateView`, rendering the shared `starter-bases-shelf` partial inside `#pick-slate-bases` at the top of the empty pick-board slate (with the same data in the `/pick/slate` refresh partial).
- Wired empty pick-board cards to `POST /slips/{id}/legs/batch` with `from=board`, `hx-include="#pick-state, #pick-q"`, `hx-target="#pick-body"`, and `hx-swap="outerHTML"`, so loading a base refreshes the board and triggers `tray-updated`/`slip-updated` for immediate dock/tray swaps.
- Upgraded empty-slip game detail (`#game-highlights`) in `buildPickDetail` and `GET /slips/{id}/highlights?game=...` to single-game `LoadStarterBases` with `SameGameOnly: true` and `MaxBases: 2`, scoping rows/games/legs to the open game and enforcing Co-Op, Versus, and Boost options.
- Added pick-board integration tests for empty-slate shelf load + dock/tray refresh, same-game detail shelf and batch-add, and Co-Op teammate preservation/open-slot caps.

### Phase review fix

- Keyed `board.Loader` starter cache entries by normalized `LockedGameID` so two locked single-game shelves in the same week never share an entry.
- Covered two different locked-game loads and a repeated locked-game cache hit in `TestLoaderStarterBaseCache`.
- Carried the engine's ticket-wide `CombinedChance` on `board.StarterBase` and used it for shelf cards so Hit chance matches combined odds, grade, and SGP notes when visible teammate legs exist.
- Added explicit `StarterBaseOptions.LockedGameID`; game-detail shelves now receive the viewer's full visible legs and full games map while locking suggestions to the open game.
- Restored legacy game-detail highlights for full-slate Boost goals and moved `starter-base-add` into alphabetical order.

## Deviations

### Task 3

- Explicit `risk` or `legs` query parameters on an empty slip still route through the legacy highlights path (unless a Boost goal is active) so the slump-nudge `Try Safe highlights` link and existing risk-query behavior keep working; plain empty-slip loads use the Starter Bases shelf.
- The single-slot empty-slip fallback forces single-leg highlights and disables parlay cards so it shows clean single legs rather than disabled parlay cards.
- Added `Matchup` to `LegHighlightView` and `RefreshURL` to `HighlightsView` to support the shelf cards and board-updated polling without new template-only helpers.

### Task 4

- The pick-slate shelf is hidden while a search query or kickoff-window filter is active so filtered slate results stay scoped to matching games; plain empty pick-board loads show it.
- Game detail filters `SlipLegs` to the open game before calling `BuildStarterBases`, because `SameGameOnly` locks to the first supplied slip leg and an out-of-game teammate leg would otherwise blank the shelf.
- Existing tests that asserted legacy empty-detail behavior (`Cleanest builds in this game`, `data-highlight-leg`, `data-value-pill`) were updated for Starter Bases; state-preservation tests use the legacy highlight form with an existing leg and the new board batch shelf for the empty-slip batch case.
- Explicit `risk` or `legs` query parameters on `/highlights?game=...` still route to the legacy game combos path, matching the hub's legacy risk-query behavior.
- Extracted the game-highlights handler branch into `renderGameHighlights` to keep `highlights` under the gocyclo limit.

## Open issues

### Task 3

- None.

### Task 4

- None.

## Next-phase notes

### Task 3

- `StarterShelfView` is reusable for the pick slate, game detail, and Build screen; set `PostURL`, `ActionLabel` (for draft creation), `From`, `Include`, and `HxTarget` as needed. The shelf partial renders section heading/cards and the batch-add form with hidden `legs[i][...]` fields.
- `HighlightsView.Starter` takes precedence in `highlights-strip`; when its `Bases` are empty the template keeps a hidden `#slip-highlights` polling wrapper rather than rendering a visible shelf.
- `starterBatchForms`/`starterBatchLegCount`/`starterBatchLegOdds` test helpers and seeded hub line odds live in `internal/web/starter_bases_hub_test.go` for reuse by pick-board tests.

### Task 4

- Build screen can reuse `starterShelfView` (or a similar helper) with `PostURL: "/slips/draft/legs/batch"`, `ActionLabel: "Start draft with base"`, and its own `From`/`HxTarget`/`HxSwap`; `pickStarterShelfView` is pick-board-specific because it sets `from=board` and targets `#pick-body`.
- `starterBatchForms`, `starterBatchLegCount`, `starterBatchLegOdds`, and seeded hub line odds live in `internal/web/starter_bases_hub_test.go`; new pick tests also add `seedStarterPickGames` and `starterBatchLegGameIDs` in `internal/web/starter_bases_pick_test.go` if useful.
- Empty game detail now renders `data-starter-bases` inside `#game-highlights` (no legacy risk controls); `/highlights?game=...&risk=...` still renders the legacy risk strip.

### Phase review fix

- `board.StarterBase.CombinedChance` holds the ticket-wide Hit chance over existing `SlipLegs` plus new `Legs`; reuse it for Build-screen cards instead of recombining only new legs.
- When scoping a shelf to one game, pass the viewer's full visible legs and set `StarterBaseOptions.LockedGameID`; the loader cache key now includes the locked game too.
- Game-detail shelves intentionally defer to legacy `gameHighlightsView` when a Boost goal needs the full slate (`boostNeedsFullSlate`).

## Files touched

- `internal/board/loader.go`
- `internal/board/starter_bases.go`
- `internal/board/starter_bases_test.go`
- `internal/board/starter_loader_test.go`
- `internal/web/engagement.go`
- `internal/web/pick.go`
- `internal/web/pick_state_test.go`
- `internal/web/pick_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/starter_bases_hub_test.go`
- `internal/web/starter_bases_pick_test.go`
- `web/static/app.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, phase-2-review-2, phase-2-review-3
- Verify: verify passed: gv-fix reused, generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
