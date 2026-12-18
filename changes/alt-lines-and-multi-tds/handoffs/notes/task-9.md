## Done

- Wired `board.BuildDualBookWithAlts` into pick-board Category/Player detail views, single-row `pickPairRow` (`LineGroupForLeg`) HTMX refreshes (`internal/web/pick.go`), and standalone/slip Player Lines views (`internal/web/player.go`), while keeping Grade grouping, `gameHighlightsView`, optimizer, and Research Explorer primary-only.
- Added `PickAltGroupView`, `PickLineGroupView.Alts`/`PickedAlt`/`AltToggleLabel`, `PickRowView.IsAlt`, and `PlayerResearchAltGroupView` so in-group rung swaps set `UpdateID` across primary and alternate options, `ANYTIME_TD` 2+/3+ tiers label as `2+ TDs` / `3+ TDs`, and market-row metadata (`FromMarket`) propagates to alt options.
- Updated `pick-line-group`, `pick-market-btn-body`, `pick-ticket-cell`, and `player-line-group` (`web/templates/partials.html`) to render an always-visible `data-picked-alt-bar` with one-tap remove, a tucked `<details data-alt-drawer>` (`Alt lines (N)` / `2+ / 3+ TDs`), and `is_alt=1` hidden inputs on alt add/swap forms.
- Added handler and markup tests `TestPickBoardTuckedAltDrawerAndPickedAltBar` (`internal/web/pick_test.go`) and `TestPlayerLinesTuckedAltDrawer` (`internal/web/player_test.go`), and verified `golangci-lint run ./... --fix` and `go test -short ./...`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 10 can now wire `is_alt=1` persistence through `POST /slips/{id}/legs`, `PUT /legs/{id}`, batch add, `/bets/add-sheet`, and the custom leg form, plus optional exact-line `line` query param handling on `/research/bet` and `/research/bet/preview`.
