---
slug: signals-screen
run: 20261231-144400-signals-screen
outcome: done
generated: 2026-12-31T15:38:07Z
---

# Run summary: signals-screen

## Outcome

- Status: done
- Branch: signals-screen
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 9
- Duration: 51m20s
- Cost: $3.26
- Fresh input tokens: 3079810
- Cache read tokens: 78761488
- Cache write tokens: 0
- Output tokens: 405479

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 32673827 | $2.61 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 49572950 | $0.65 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 23m45s | 46% |
| Worker commands | 5m17s | 10% |
| Worker other | 51s | 2% |
| Gate checks | 2m10s | 4% |
| Review | 16m8s | 31% |
| Other | 3m9s | 6% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 59s |
| `node scripts/phone-audit.mjs` | other | 4 | 57s |
| `good-vibes verify test` | other | 4 | 34s |
| `good-vibes verify lint` | other | 2 | 23s |
| `node scripts/phone-audit.mjs --all-themes` | other | 1 | 18s |

Duplicate work:

- `go test -short ./...`: 2 runs, 17s; the gate ran `test` 6 times, 51s.
- `python3 -m unittest scripts/weekly_stats_test.py`: 2 runs, 0s; the gate ran `weekly-stats-test` 1 time, 0s.
## Phases

### Phase 1: Signal lists that know why

Tasks:

- [x] Add `analyzer.ReadMarket` in `internal/analyzer/value.go`, sharing one comparison helper with `priceVsMarketRows`. Table-test better, even, worse, too few books, and unknown hold, and check it agrees with the `Price vs. market` row.
- [x] Add `RowStatsCues` and rebuild `RowHasStatsEdge` on it in `internal/board/signal_filter.go`, then add `BuildSignalList` with its query, sort, and reason types in a new `internal/board/signal_list.go`. Test filters, each sort with shuffled input, the limit, picked rows, and count parity with `BuildSlate`.

Phase totals: 2 checkpoints, 5m17s, $0.08, 3964481 input / 41637 output / 3652094 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `analyzer.ReadMarket` in `internal/analyzer/value.go`, sharing one comparison…

- Added `analyzer.MarketRead` and `analyzer.ReadMarket` in `internal/analyzer/value.go`, reporting books, whether a comparison exists, signed points versus the median, and hold in percentage points.
- Routed `priceVsMarketRows` and `priceThinRow` through `ReadMarket`, so the `Price vs. market` row and the exported read share one comparison.
- Added table tests in `internal/analyzer/value_test.go` for better, even, and worse prices, too few books, unknown hold (confirming it never uses the baseline estimate), no quote, and missing odds, each checked against the `Price vs. market` row.

### Task 2: Add `RowStatsCues` and rebuild `RowHasStatsEdge` on it in…

- Added `board.StatsCue`, `StatsCueKind`, and `RowStatsCues` in `internal/board/signal_filter.go`. Cues come back in fixed order (last five, usage, defense, teammate out), and `RowHasStatsEdge` now keeps its `OTHER` and `Rip Off` guards and checks `len(RowStatsCues(...)) >= 2`.
- Added `SignalSort` (with `ParseSignalSort`), `SignalReason`, `SignalLeg`, `SignalQuery`, `SignalList`, and `BuildSignalList` in `internal/board/signal_list.go`. It filters by signal, window, folded category, and in-scope game; counts the three signals over the window with `countSignals`; returns category and game counts before the market/game filters; sorts by strength, chance, or kickoff with deterministic ties; and builds reasons only for the kept legs.
- Added tests in `internal/board/signal_list_test.go` for cue order and under-bet cues, count parity with `BuildSlate` with and without a window, filters, folding, picked-row exclusion, the limit, exact order for each sort, reason payloads, and shuffled-input stability across every signal and sort.

### Phase 2: The Signals screen

Tasks:

- [x] Add `signalsState`, both routes, the reason wording, and `signals.html` with tabs, filters, sorts, rows, "Show more", and empty states, in a new `internal/web/signals.go`. Move the tray sheet into a shared partial. Register the page in `screenNames`, the list in `nonScreenRoutes`, and both in the timing route lists in `client_timing.go`, `app.js`, and `scripts/weekly-stats.py`. Test wording, state round trips, locked-slip redirects, Versus rows, privacy, and no sync calls. Add both routes and their parameters to `docs/reference/routes.md`.
- [x] Add the `from=signals` case to `addLeg` with the row, full-slip, and no-match responses, and the `board-updated` refetch on `#signals-body`. Test each response, the 422 refusals, and a Draft slip.
- [x] Add the screen to `scripts/phone-audit.mjs` on its `Good Price` tab. Measure `[data-signal-row]` height against the existing row limits and the first row's top against 128px from the top of the page, and fail when no row is found. Fix what it reports.

Phase totals: 4 checkpoints, 28m43s, $1.80, 55214132 input / 236650 output / 53393798 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, phase-2-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 3: Add `signalsState`, both routes, the reason wording, and `signals.html` with tabs…

- Added `signalsState` and both GET routes in `internal/web/signals.go`: `GET /slips/{id}/pick/signals` renders the full screen and `GET /slips/{id}/pick/signals/list` returns `#signals-body` with `HX-Push-Url`. Both load through `loadSlip`, `slips.LoadPicks` with `GamesAlways`, and `Board.LoadWeek`, make no paid sync calls, and redirect locked or graded slips to the pick board.
- Added `signals.html` and `signals-body` / `signal-row` markup with tabs and counts, a Filters disclosure for market, game, window, and sort, the term-tip note and caveat, truthful reason wording per signal, `+ Add` forms with `from=signals` and `#signals-state`, `Outside rules` badges, `Show more`, and all three empty states.
- Added the reason wording helpers in `signals.go` (EV, Good Price including no-read and hold cases, and Promising Picks cues with Under/L5/median cases), plus tests for every wording row, state URL and hidden-field round trips, defaults and bounds, research-link `from` round trip, Build back link and hidden Boost bar, locked redirects, Versus rows, hidden-leg privacy, Show more, empty states, and zero sync calls.
- Moved the tray sheet and its close button out of `pick.html` into the shared `pick-tray-sheet` partial in `partials.html`, used by both pick and Signals pages.
- Registered `Signals` in `screenNames`, the list route in `nonScreenRoutes`, both routes in the client timing allowlists (`client_timing.go`, `app.js`, `scripts/weekly-stats.py`), the full-page route table in `cmd/server/navigation_test.go`, and documented both routes and parameters in `docs/reference/routes.md`.

### Task 4: Add the `from=signals` case to `addLeg` with the row, full-slip, and no-match…

- Added the `from=signals` case to `addLeg` in `internal/web/slips.go`, backed by `renderSignalsAddedLeg` in `internal/web/signals.go`. A normal add reloads the viewer's week, finds the row whose `Picked` matches the new leg ID, rebuilds its typed reason, and returns that single row marked `Added` with `Hx-Trigger: tray-updated, slip-updated`.
- Full-slip and no-matching-row adds return the whole `#signals-body` with `Hx-Retarget: #signals-body`; refused adds keep the existing 422 responses and add nothing.
- Added `board.SignalReasonFor` so the add response uses the same reason builder as `BuildSignalList`, and registered `signal-row` in `partialFiles`.
- Changed the row add form to target `closest li` so a normal add swaps one row and full-slip replies retarget the body; `#signals-body` now refetches `GET /slips/{id}/pick/signals/list` with `#signals-state` on `board-updated from:body`.
- Added tests for the row swap and triggers, last-slot retarget, no-match body response, 422 refusals (full slip, kicked-off game, Versus range), a Draft slip, and the refetch markup.

### Task 5: Add the screen to `scripts/phone-audit.mjs` on its `Good Price` tab. Measure…

- Added the Signals screen on its `Good Price` tab (`?sig=good_price`) to `scripts/phone-audit.mjs`.
- Measured every visible `[data-signal-row]` against the existing row height limits (64px at 412+, 80px at 360) and the first row's top against 128px from the top of the page, failing when no row is rendered.
- Fixed the Signals note layout so the first row starts within the 128px budget; all 210 checks pass across all themes, including the Good Price route.

### Phase review fix

- Showed the no-lines state only while a game in the slip's scope is still upcoming; all-kicked-off and empty scopes now fall through to the signal-empty state.
- Skipped `Hx-Push-Url` on `#signals-body`'s own `board-updated` refetch (`Hx-Trigger: signals-body`) so tray changes do not push history, with test coverage for both pushed and unpushed requests.
- Reused `isBoostField` inside `isSignalsBoardField` so new Boost parameters stay in Signals state and URLs.
- Removed the unused `SignalsBodyView` `SlipID`, `Total`, and `Limit` fields.

### Phase 3: Point the chips at it and retire the filter

Tasks:

- [x] Turn the chips into links to the Signals screen and remove the `sig` filter, the 8-leg preview, and the code listed under "Retiring the board's signal filter". Replace the filter tests in `pick_test.go`, `build_unified_test.go`, `featured_shelf_test.go`, `pick_state_internal_test.go`, and `signal_filter_test.go` with chip-link, count, and ignored-`sig` tests. In the same task, update `docs/concepts/slips.md` and `docs/reference/routes.md` (both still say `Stats Edge`), add the screen to `docs/concepts/phone-ui.md`, and add a **Signal** term to `GLOSSARY.md` that covers `+EV`, `Good Price`, and `Promising Picks` and says a signal is a hint, not a prediction.

Phase totals: 3 checkpoints, 16m46s, $1.38, 22552405 input / 122823 output / 21635518 cache read / 0 cache write tokens

Checkpoints: task-6, phase-3-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 6: Turn the chips into links to the Signals screen and remove the `sig` filter, the 8-leg…

- Turned the pick board and Build signal chips (`+EV`, `Good Price`, `Promising Picks`) into plain links to the Signals screen carrying the board's kept state (window, risk, Build, boost) without the open game.
- Removed `fieldSignal`, `board.Query.Signal`, `GameDetail.Signal`, `filterCardsBySignal`, `gameHasUnpickedSignal`, `filterRowsBySignal`, `applyDetailSignal`, `signalFilterExplainer`, `buildPickSignalLegs`, the 8-leg preview, the slate/detail signal status fields and template blocks, and the now-empty `pickEditableState` helper.
- Replaced the filter tests in `pick_test.go`, `build_unified_test.go`, `featured_shelf_test.go`, `pick_state_internal_test.go`, and `signal_filter_test.go` with chip-link, count parity, and ignored-`sig` coverage; lowered `TestPickTemplatesUseSharedInclude`'s expected write-form floor from 7 to 6 for the removed preview form.
- Updated `docs/concepts/slips.md`, `docs/reference/routes.md`, `docs/concepts/phone-ui.md`, and `GLOSSARY.md` (new **Signal** term, replacing stale `Stats Edge` wording).

### Phase review fix

- Dropped the retired `?sig=` parameter from the `GET /slips/{id}/pick/shelf` row in `docs/reference/routes.md`.
- Changed the board signal strip's `aria-label` from "Signal filters" to "Signals" in `web/templates/partials.html` and updated the template assertion in `internal/web/static_test.go`.
- Reworded the `SignalFilter` const comment in `internal/board/board.go` to describe the signals the Signals screen tabs and board chips name, not a removed pick-board filter.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
