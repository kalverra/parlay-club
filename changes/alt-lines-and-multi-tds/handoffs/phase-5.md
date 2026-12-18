# Phase 5: Phase 5: Phone-first tucked alt UI, Player Lines, Bet Research exact lines, and slip forms

## Done

### Task 9: Wire `BuildDualBookWithAlts` into pick-board Category/Player views, single-row…

- Wired `board.BuildDualBookWithAlts` into pick-board Category/Player detail views, single-row `pickPairRow` (`LineGroupForLeg`) HTMX refreshes (`internal/web/pick.go`), and standalone/slip Player Lines views (`internal/web/player.go`), while keeping Grade grouping, `gameHighlightsView`, optimizer, and Research Explorer primary-only.
- Added `PickAltGroupView`, `PickLineGroupView.Alts`/`PickedAlt`/`AltToggleLabel`, `PickRowView.IsAlt`, and `PlayerResearchAltGroupView` so in-group rung swaps set `UpdateID` across primary and alternate options, `ANYTIME_TD` 2+/3+ tiers label as `2+ TDs` / `3+ TDs`, and market-row metadata (`FromMarket`) propagates to alt options.
- Updated `pick-line-group`, `pick-market-btn-body`, `pick-ticket-cell`, and `player-line-group` (`web/templates/partials.html`) to render an always-visible `data-picked-alt-bar` with one-tap remove, a tucked `<details data-alt-drawer>` (`Alt lines (N)` / `2+ / 3+ TDs`), and `is_alt=1` hidden inputs on alt add/swap forms.
- Added handler and markup tests `TestPickBoardTuckedAltDrawerAndPickedAltBar` (`internal/web/pick_test.go`) and `TestPlayerLinesTuckedAltDrawer` (`internal/web/player_test.go`), and verified `golangci-lint run ./... --fix` and `go test -short ./...`.

### Task 10: Persist `is_alt` through `POST /slips/{id}/legs`, `PUT /legs/{id}`, batch add…

- Persisted `is_alt` through `legFromValues` (`POST /slips/{id}/legs`, `PUT /legs/{id}`, and `POST /slips/{id}/legs/batch`), `GET /bets/add-sheet` (`BetAddSheetView.IsAlt` and `betAddSheetHref`), and `research_bet.html` add/related forms, plus added `td_tier` (`Anytime TD (1+)`, `2+ TDs`, `3+ TDs`) and an `Alt line` checkbox to `leg-form` (`web/templates/partials.html`, `internal/web/slips.go`).
- Confirmed `isProtectionEligibleLeg` (`internal/web/protection.go`) covers `OVER` alt player props and `2+` / `3+` TDs (`ANYTIME_TD` + `YES`), and added unit tests in `internal/web/market_wiring_unit_test.go`.
- Added optional `line` query param handling to `/research/bet` and `/research/bet/preview` (`internal/web/research.go`), passing exact `line` for `is_alt` rows/legs across pick board, Player Lines, slip hub, tray, and previews while keeping primary links line-free, resolving via `BuildDualBookWithAlts`, and filtering "Compare all N books" (`buildBetPricing`) to the exact line.
- Updated `docs/concepts/slips.md` and `docs/concepts/export.md` (passing `good-vibes docs lint` with 0 errors), added handler tests in `internal/web/slips_test.go` and `internal/web/research_test.go`, and verified `good-vibes verify lint` and `good-vibes verify test`.

### Phase review fix

The worker wrote no notes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 9

- Task 10 can now wire `is_alt=1` persistence through `POST /slips/{id}/legs`, `PUT /legs/{id}`, batch add, `/bets/add-sheet`, and the custom leg form, plus optional exact-line `line` query param handling on `/research/bet` and `/research/bet/preview`.

### Task 10

All Phase 5 tasks are complete.

## Files touched

- `docs/concepts/export.md`
- `docs/concepts/slips.md`
- `internal/web/market_wiring_unit_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/player.go`
- `internal/web/player_test.go`
- `internal/web/research.go`
- `internal/web/research_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/static/app.css`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-9, task-10, phase-5-review-2
- Verify: verify passed: gv-fix 200ms, generate 800ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
