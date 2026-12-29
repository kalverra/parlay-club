### Done

- Added `pickStarterShelfView` in `internal/web/pick.go` and a `Starter` field on `PickSlateView`, rendering the shared `starter-bases-shelf` partial inside `#pick-slate-bases` at the top of the empty pick-board slate (with the same data in the `/pick/slate` refresh partial).
- Wired empty pick-board cards to `POST /slips/{id}/legs/batch` with `from=board`, `hx-include="#pick-state, #pick-q"`, `hx-target="#pick-body"`, and `hx-swap="outerHTML"`, so loading a base refreshes the board and triggers `tray-updated`/`slip-updated` for immediate dock/tray swaps.
- Upgraded empty-slip game detail (`#game-highlights`) in `buildPickDetail` and `GET /slips/{id}/highlights?game=...` to single-game `LoadStarterBases` with `SameGameOnly: true` and `MaxBases: 2`, scoping rows/games/legs to the open game and enforcing Co-Op, Versus, and Boost options.
- Added pick-board integration tests for empty-slate shelf load + dock/tray refresh, same-game detail shelf and batch-add, and Co-Op teammate preservation/open-slot caps.

### Deviations

- The pick-slate shelf is hidden while a search query or kickoff-window filter is active so filtered slate results stay scoped to matching games; plain empty pick-board loads show it.
- Game detail filters `SlipLegs` to the open game before calling `BuildStarterBases`, because `SameGameOnly` locks to the first supplied slip leg and an out-of-game teammate leg would otherwise blank the shelf.
- Existing tests that asserted legacy empty-detail behavior (`Cleanest builds in this game`, `data-highlight-leg`, `data-value-pill`) were updated for Starter Bases; state-preservation tests use the legacy highlight form with an existing leg and the new board batch shelf for the empty-slip batch case.
- Explicit `risk` or `legs` query parameters on `/highlights?game=...` still route to the legacy game combos path, matching the hub's legacy risk-query behavior.
- Extracted the game-highlights handler branch into `renderGameHighlights` to keep `highlights` under the gocyclo limit.

### Open issues

- None.

### Next-phase notes

- Build screen can reuse `starterShelfView` (or a similar helper) with `PostURL: "/slips/draft/legs/batch"`, `ActionLabel: "Start draft with base"`, and its own `From`/`HxTarget`/`HxSwap`; `pickStarterShelfView` is pick-board-specific because it sets `from=board` and targets `#pick-body`.
- `starterBatchForms`, `starterBatchLegCount`, `starterBatchLegOdds`, and seeded hub line odds live in `internal/web/starter_bases_hub_test.go`; new pick tests also add `seedStarterPickGames` and `starterBatchLegGameIDs` in `internal/web/starter_bases_pick_test.go` if useful.
- Empty game detail now renders `data-starter-bases` inside `#game-highlights` (no legacy risk controls); `/highlights?game=...&risk=...` still renders the legacy risk strip.

### Commit

feat(web): add starter bases to pick board

Empty pick-board slates and empty game details now start from named single-game or slate Starter Bases, and loading one refreshes the pick board, dock, and tray so players can swap immediately.
