# Phase 2: Phase 2: The Signals screen

## Done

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

## Deviations

### Task 3

- The design says `signalsState`'s own parameters use names `pickFields` does not, but the parameter table requires `sig`, which `pickFields` already owns. Kept `sig` as specified and cleared the wrapped `pickState.Signal` so the old pick-board signal filter cannot leak into Signals state or URLs.
- `scripts/weekly-stats.py` was already missing `/slips/{id}/pairs` from its `CLIENT_TIMING_ROUTES` copy, which failed `test_client_timing_route_allowlist_matches_go`; added it alongside the two new Signals routes.
- For `Good Price` reasons, better-than and match-median rows use the numeric `· 4.5% hold` form from the design table, while `, low hold` is used only on worse-than-median rows when hold is known and at or under 5%. Unknown hold is omitted everywhere.

### Task 4

- None.

### Task 5

- The note template used `<p>` around `term-tip`, whose `<details>` element is invalid inside a paragraph. Browsers auto-closed the `<p>`, left an empty paragraph, and pushed the first row to 159px. Changed the note to a flex `<div>` with baseline alignment; `go generate ./...` refreshed `web/static/app.css` for the new utility classes.

## Open issues

### Task 3

- None.

### Task 4

- None.

### Task 5

- None.

## Next-phase notes

### Task 3

- The row `+ Add` form is already wired to `POST /slips/{id}/legs` with `from=signals`, `hx-include="#signals-state"`, `hx-target="#signals-body"`, and `hx-swap="outerHTML"`. `SignalRowView` has an `Added` field and the template renders a `data-signal-added` badge when it is true; the `addLeg` `from=signals` case still needs implementing.
- `#signals-body` does not yet have the `board-updated from:body` refetch trigger. Add `hx-get`/`hx-trigger` on `#signals-body` and include `#signals-state` (or carry the list URL via an exported field/state method) in the next task.
- Phone audit selectors are ready: rows use `[data-signal-row]`, the Good Price tab is `?sig=good_price`, and the tab link carries `data-signal-tab="good_price"`. The Filters dropdown body is position-absolute inside the details; verify its 360px fit during the audit.
- `SignalsPage.Boost` is intentionally zero-valued so the shared tray sheet hides the Boost bar; the active goal still round-trips through `#pick-state` and `signalsState`'s kept board fields.

### Task 4

- Phone audit selectors still apply: rows use `[data-signal-row]`, the Good Price tab is `?sig=good_price` with `data-signal-tab="good_price"`, and rows now carry `data-signal-added` after an add.
- The `#signals-body` refetch uses the list route with hidden state fields, matching the pick slate pattern; it keeps the current filters after a tray removal fires `board-updated`.

### Task 5

- `scripts/phone-audit.mjs` now discovers the Signals route from the seeded sandbox slip and adds one route (`name: "Signals"`), so future layout changes to the screen are checked automatically.
- The audit checks visible `[data-signal-row]` heights and the first row's top only; reason clipping and `Filters` disclosure geometry at 360px remain manual checks.

## Files touched

- `cmd/server/navigation_test.go`
- `docs/reference/routes.md`
- `internal/board/signal_list.go`
- `internal/web/client_timing.go`
- `internal/web/engagement.go`
- `internal/web/engagement_test.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/signals.go`
- `internal/web/signals_internal_test.go`
- `internal/web/signals_test.go`
- `internal/web/slips.go`
- `internal/web/template_components_test.go`
- `scripts/phone-audit.mjs`
- `scripts/weekly-stats.py`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/signals.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5, phase-2-review-2
- Verify: verify passed: gv-fix 200ms, generate 600ms, mod 0s, lint changed: internal/web/signals.go, test 8.6s, betterleaks 100ms, weekly-stats-test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files)
- Rounds used: 2 of 3; verify failures: 0
