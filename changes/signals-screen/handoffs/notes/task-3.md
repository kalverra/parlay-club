## Done

- Added `signalsState` and both GET routes in `internal/web/signals.go`: `GET /slips/{id}/pick/signals` renders the full screen and `GET /slips/{id}/pick/signals/list` returns `#signals-body` with `HX-Push-Url`. Both load through `loadSlip`, `slips.LoadPicks` with `GamesAlways`, and `Board.LoadWeek`, make no paid sync calls, and redirect locked or graded slips to the pick board.
- Added `signals.html` and `signals-body` / `signal-row` markup with tabs and counts, a Filters disclosure for market, game, window, and sort, the term-tip note and caveat, truthful reason wording per signal, `+ Add` forms with `from=signals` and `#signals-state`, `Outside rules` badges, `Show more`, and all three empty states.
- Added the reason wording helpers in `signals.go` (EV, Good Price including no-read and hold cases, and Promising Picks cues with Under/L5/median cases), plus tests for every wording row, state URL and hidden-field round trips, defaults and bounds, research-link `from` round trip, Build back link and hidden Boost bar, locked redirects, Versus rows, hidden-leg privacy, Show more, empty states, and zero sync calls.
- Moved the tray sheet and its close button out of `pick.html` into the shared `pick-tray-sheet` partial in `partials.html`, used by both pick and Signals pages.
- Registered `Signals` in `screenNames`, the list route in `nonScreenRoutes`, both routes in the client timing allowlists (`client_timing.go`, `app.js`, `scripts/weekly-stats.py`), the full-page route table in `cmd/server/navigation_test.go`, and documented both routes and parameters in `docs/reference/routes.md`.

## Deviations

- The design says `signalsState`'s own parameters use names `pickFields` does not, but the parameter table requires `sig`, which `pickFields` already owns. Kept `sig` as specified and cleared the wrapped `pickState.Signal` so the old pick-board signal filter cannot leak into Signals state or URLs.
- `scripts/weekly-stats.py` was already missing `/slips/{id}/pairs` from its `CLIENT_TIMING_ROUTES` copy, which failed `test_client_timing_route_allowlist_matches_go`; added it alongside the two new Signals routes.
- For `Good Price` reasons, better-than and match-median rows use the numeric `· 4.5% hold` form from the design table, while `, low hold` is used only on worse-than-median rows when hold is known and at or under 5%. Unknown hold is omitted everywhere.

## Open issues

- None.

## Next-phase notes

- The row `+ Add` form is already wired to `POST /slips/{id}/legs` with `from=signals`, `hx-include="#signals-state"`, `hx-target="#signals-body"`, and `hx-swap="outerHTML"`. `SignalRowView` has an `Added` field and the template renders a `data-signal-added` badge when it is true; the `addLeg` `from=signals` case still needs implementing.
- `#signals-body` does not yet have the `board-updated from:body` refetch trigger. Add `hx-get`/`hx-trigger` on `#signals-body` and include `#signals-state` (or carry the list URL via an exported field/state method) in the next task.
- Phone audit selectors are ready: rows use `[data-signal-row]`, the Good Price tab is `?sig=good_price`, and the tab link carries `data-signal-tab="good_price"`. The Filters dropdown body is position-absolute inside the details; verify its 360px fit during the audit.
- `SignalsPage.Boost` is intentionally zero-valued so the shared tray sheet hides the Boost bar; the active goal still round-trips through `#pick-state` and `signalsState`'s kept board fields.

## Commit

feat(web): Add dedicated Signals screen

Friends need one phone-first place to see every signal match with a truthful reason, so the Signals screen builds on the board's typed list and keeps the shared dock and tray.
