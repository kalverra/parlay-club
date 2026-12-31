## Done

- Added `GET /slips/{id}/pairs` in `internal/web/pairs.go` and the `slip-pairs` partial with the title, `correlation` term tip, `pair-readout` context note, linked up/down states, narrow "about" versus wide range percents, sample disclosure, top three linked pairs with both directions represented, `All {N} pairs` details, no-link and not-measured copy, both quiet lines, and the closing note with directional additions.
- The handler requires an OPEN or LOCKED slip, a non-live slip, and two counting legs in one game; it reads only `Mine` on Versus, calls `eval.ReadPairs` with analyzer chances and the leg's `IsAlt`, and answers 200 with an empty body when the slip is ineligible, the report is missing or empty, the cache errors (logged as a warning), or no reads remain.
- Registered the route in `clientTimingRoutes`, `web/static/app.js`, `nonScreenRoutes`, the server navigation non-page list, and the partial registry, and regenerated `web/static/app.css`.
- Added tests for the copy states and view selection, neutral rendered markup and whole-percent/no-x-in-y copy, open and locked rendering, empty answers for live/graded/single-leg/cross-game slips, outsider 404, nil report/load error/empty estimates, Versus viewer isolation before and after reveal, and extended the hidden-leg route walk.

## Deviations

- Linked rows also show the pair's two leg names (`{legA} + {legB}`). The design's copy table showed names only on no-link and not-measured rows, but the proposal's goal and the Versus verification require the card to name each pair on the ticket.

## Open issues

None.

## Next-phase notes

- The route is ready for the slot: it returns an empty 200 body for every no-show case, so `hx-swap="outerHTML"` can remove the slot.
- `ShowPairs`, the open/pre-kickoff locked slot, share-page clearing, the slip-page never-loads-report test, docs updates, and the phone check are still Task 4.
- `slipFixture` now keeps its `deps` so tests can swap `EvalCache` and rebuild the handler; `versusLobbyFixture` has an `evalCache` field wired into its handler.

## Commit

feat(web): add slip pair readout route

Members can now see how same-game legs move together in past games without slowing the slip page or changing its numbers. The fragment stays empty when no report or measurement is available, so the screen looks the same as before.
