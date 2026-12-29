---
slug: profit-boost-builder
run: 20261229-163754-profit-boost-builder
outcome: done
generated: 2026-12-29T17:00:04Z
---

# Run summary: profit-boost-builder

## Outcome

- Status: done
- Branch: profit-boost-builder
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 20m19s
- Cost: $—
- Fresh input tokens: 1193055
- Cache read tokens: 15224476
- Cache write tokens: 0
- Output tokens: 181992

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 12101170 | $— |
| gemini-4-neon-medium | 4498353 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 13m14s | 65% |
| Gate checks | 1m22s | 7% |
| Review | 3m34s | 18% |
| Other | 2m9s | 11% |

## Phases

### Phase 1: Pure boost goal evaluator and optimizer constraints

Tasks:

- [x] Add `BoostGoal`, `BoostType`, `BoostStatus`, and `EvaluateBoostGoal` in `internal/board/boost.go` with tests covering `any`, `sgp`, `sgp_plus`, per-leg odds floors, combined odds minimums, required game checks, and boosted payout math.
- [x] Extend `board.OptimizeOptions`, `OptimizeParlays`, and `SelectHighlights` in `internal/board/optimizer.go` and `internal/board/highlights.go` to filter and complete Red-conflict-free qualifying combos when a `BoostGoal` is active, with unit tests for SGP, SGP+, min-odds floors, required games, and impossible constraints.

Phase totals: 2 checkpoints, 4m38s, $—, 2493445 input / 65372 output / 2232218 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `BoostGoal`, `BoostType`, `BoostStatus`, and `EvaluateBoostGoal` in…

- Added `BoostType` (`any`, `sgp`, `sgp_plus`), `BoostGoal`, `BoostLeg`, `BoostRule`, `BoostStatus`, `EvaluateBoostGoal`, and `EvaluateBoostGoalWithStake` in `internal/board/boost.go`.
- Implemented deterministic checks for minimum legs, `sgp` and `sgp_plus` game shapes (ignoring blank game IDs), required game rules (all legs for `sgp`, at least one leg otherwise), book-matched per-leg American odds floors with failing leg labels, combined odds minimums, straight vs. boosted payout previews via `parlay.Payout`, and the SGP haircut cushion heads-up note.
- Decomposed rule evaluation into small helpers (`countBoostGames`, `evalBoostShape`, `evalBoostLegFloor`, `evalBoostCombinedOdds`, `evalBoostMinCombined`, `populateBoostPayout`) to satisfy `gocyclo` and `golines`.
- Added unit tests in `internal/board/boost_test.go` covering helpers, inactive goals, `any`/`sgp`/`sgp_plus`, per-leg odds floors, required game checks, exact combined odds boundaries, empty tickets, and default/custom stake payout math.
- Verified with `golangci-lint run ./internal/board/...` (`0 issues.`) and `go test -short ./internal/board` (`PASS`).

### Task 2: Extend `board.OptimizeOptions`, `OptimizeParlays`, and `SelectHighlights` in…

- Added `Boost *BoostGoal` to `board.OptimizeOptions` in `internal/board/optimizer.go`, raising `TargetLegs` to at least `Boost.MinLegs` (defaulting to 3 for `sgp_plus` and 2 otherwise when unset), locking `SameGameOnly` and `RequiredGameID` for `sgp`, and using `MaxPerGame = 2` for `sgp_plus`.
- Filtered candidate rows and existing `SlipLegs` by book-matched `MinLegOdd` before pool selection, seeded `RequiredGameID` and `sgp_plus` game pairs in `buildOptimizerPool`, and checked `EvaluateBoostGoal` at DFS leaves and in `scoreOptimizerCombo` so only Red-conflict-free qualifying combos enter `topLeaves` and return book-matched `CombinedOdds`.
- Added `Boost *BoostGoal` to `board.HighlightOptions` in `internal/board/highlights.go` with helpers `resolveHighlightBoost`, `scoreHighlightRows`, `rowBookOdds`, `rowToBoostLeg`, and `meetsBoostMinLegOdd` to filter candidate rows, allow 3-leg `sgp_plus` combos even in `RiskSafe` mode, and require `EvaluateBoostGoal(...).Eligible` on returned combos.
- Added unit tests in `internal/board/optimizer_test.go` and `internal/board/highlights_test.go` covering `sgp`, `sgp_plus`, partial `SlipLegs` completion, `TargetLegs` bumping, book-matched `DK`/`FD` `MinLegOdd` floors, `RequiredGameID`, and impossible constraints.
- Verified with `go test -short ./internal/board` (`PASS`) and `golangci-lint run ./internal/board/...` (`0 issues.`).

### Phase 2: Pick board Boost Goal bar, dock/tray checklist, and wager prefill

Tasks:

- [x] Add boost query fields to `internal/web/pick_state.go`, render the collapsible 3-tap Boost Goal bar (with DK/FD presets and clear action) on `web/templates/pick.html` / `partials.html`, add the solo "+ Use a profit boost" shortcut on `web/templates/week.html`, and register all new `data-track` names in `internal/web/engagement.go`, with handler tests in `internal/web/`.
- [x] Surface the live Boost Goal eligibility checklist, boosted payout preview, and SGP cushion heads-up in the pick dock, tray, and highlights (`internal/web/pick.go`, `web/templates/partials.html`), wire `sessionStorage` + `?book=&boost=` prefill into `GET /slips/{id}/wagers/me` (`internal/web/wagers.go`, `web/static/app.js`), and update `docs/concepts/slips.md` and `GLOSSARY.md` (`Boost goal`).

Phase totals: 3 checkpoints, 15m16s, $—, 13768047 input / 113805 output / 12874595 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add boost query fields to `internal/web/pick_state.go`, render the collapsible 3-tap…

- Added the 7 boost goal query fields (`bb`, `bp`, `bt`, `bl`, `bo`, `blo`, `bg`) with validation/clamping, `WithBoost`, and `NonBoostHiddenFields` in `internal/web/pick_state.go` so boost state round-trips through URLs, `#pick-state`, and pick board actions while staying omitted on normal URLs.
- Added `PickBoostBarView` and `buildPickBoostBar` in `internal/web/pick_boost.go`, registered the `pick-boost-bar` partial in `internal/web/render.go`, wired `Boost`, `boost_open=1`, and OOB `boost_sync=1` updates in `internal/web/pick.go`, and rendered the collapsible 3-tap Boost Goal bar (presets `DK 25% SGP+`, `FD 30% 3+ Leg`, `50% SGP`, `Clear`, and custom controls) on `web/templates/pick.html` and `web/templates/partials.html`.
- Added the solo `+ Use a profit boost` shortcut linking to `/slips/draft?week={id}&boost_open=1` on `web/templates/week.html` (`internal/web/home.go`) and forwarded `boost_open=1` in `startDraftSlip` (`internal/web/slips.go`).
- Registered `boost-goal-toggle`, `boost-goal-preset`, `boost-goal-clear`, and `boost-goal-apply` in `internal/web/engagement.go`.
- Added boost round-trip/validation tests in `internal/web/pick_state_internal_test.go` and handler tests in `internal/web/pick_boost_test.go`, and scoped `TestPickBoardWiresHTMXIndicators` in `internal/web/pick_test.go` to `#pick-slate` so it checks the search form rather than the Boost Goal bar above `#pick-body`. Verified with `good-vibes verify lint` (0 issues) and `good-vibes verify test` (PASS).

### Task 4: Surface the live Boost Goal eligibility checklist, boosted payout preview, and SGP…

- Added `Boost *BoostGoal` to `board.SuggestionOptions` in `internal/board/suggestions.go` and forwarded it to both `OptimizeParlays` and `SelectHighlights`.
- Added `attachDockBoost`, `boostQuerySuffix`, and `boostGoalPtr` in `internal/web/pick_boost.go`; wired boost goal evaluation into `pickPageData`, `pickDock`, `pickTray`, and OOB `pick-dock` updates on `boost_sync=1` in `internal/web/pick.go`.
- Passed active boost goals through `gameHighlightsView`, `slipHighlightsWithBoost`, and `GET /slips/{id}/highlights` in `internal/web/slips.go`, and updated `highlights-strip`, `pick-dock`, and `pick-tray` in `web/templates/partials.html` to include `#pick-state`, render live pass/fail rule chips, boosted return previews, below-floor leg names, and the SGP cushion heads-up note.
- Added `sessionStorage` boost prefill handoff (preserving across Draft commit) and `GET`-only `?book=&boost=` injection for `/slips/{id}/wagers/me` in `web/static/app.js`, and added `wagerViewWithPrefill` in `internal/web/slips.go` so unsaved wagers prefill without overwriting saved wagers.
- Updated `docs/concepts/slips.md` (with `budget.max_lines: 840`) and added `Boost goal` to `GLOSSARY.md`. Added handler and static-asset tests in `internal/web/pick_boost_test.go`. Verified with `good-vibes docs lint` (0 errors), `good-vibes verify lint` (0 issues), and `good-vibes verify test` (PASS).

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
