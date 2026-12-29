# Phase 2: Phase 2: Pick board Boost Goal bar, dock/tray checklist, and wager prefill

## Done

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

## Deviations

### Task 3

- Placed `PickBoostBarView` and its builders in a new `internal/web/pick_boost.go` file instead of appending to `internal/web/pick.go`.
- Added a one-shot `boost_sync=1` query param on preset, clear, and apply requests so `#pick-boost-bar` swaps out-of-band without disturbing normal search/filter swaps or polluting `Hx-Push-Url`.
- Added `SelectedBook` and `SelectedType` string fields to `PickBoostBarView` so `html/template` compares strings cleanly against `board.BoostType`.

### Task 4

- Wager prefill lives in `internal/web/slips.go` (`getWager` / `wagerViewWithPrefill`) because this repo has no `internal/web/wagers.go` file.
- Placed `attachDockBoost`, `boostQuerySuffix`, and `boostGoalPtr` in `internal/web/pick_boost.go` alongside Task 3's boost bar helpers.
- Kept the existing `pickDockData(ctx, slip)` signature and added `pickDockDataWithBoost` to avoid churning unrelated callers.
- Removed the now-unused `slipHighlights` wrapper after routing `highlights` through `slipHighlightsWithBoost`.

## Open issues

None.

## Next-phase notes

### Task 3

- Task 4 can read `state.Boost` directly in `internal/web/pick.go` (`dockFrom`, tray, and highlights) and pass `boost_sync` / OOB dock updates as needed when a Boost Goal is applied or cleared.
- Remember that `html/template` escapes `+` as `&#43;` in HTML text when writing web assertions.

### Task 4

- All Phase 1 and Phase 2 tasks are complete; ready for final gate and closeout.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/slips.md`
- `internal/board/suggestions.go`
- `internal/web/engagement.go`
- `internal/web/home.go`
- `internal/web/pick.go`
- `internal/web/pick_boost.go`
- `internal/web/pick_boost_test.go`
- `internal/web/pick_state.go`
- `internal/web/pick_state_internal_test.go`
- `internal/web/pick_test.go`
- `internal/web/render.go`
- `internal/web/slips.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/week.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: GLOSSARY.md, docs/concepts/slips.md, generate changed: web/static/app.css, mod 0s, lint reused, test 5.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
