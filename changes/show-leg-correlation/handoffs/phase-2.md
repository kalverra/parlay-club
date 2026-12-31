# Phase 2: Phase 2: Show the read on the slip screen

## Done

### Task 3: Add `GET /slips/{id}/pairs` and the `slip-pairs` partial with all copy states and the…

- Added `GET /slips/{id}/pairs` in `internal/web/pairs.go` and the `slip-pairs` partial with the title, `correlation` term tip, `pair-readout` context note, linked up/down states, narrow "about" versus wide range percents, sample disclosure, top three linked pairs with both directions represented, `All {N} pairs` details, no-link and not-measured copy, both quiet lines, and the closing note with directional additions.
- The handler requires an OPEN or LOCKED slip, a non-live slip, and two counting legs in one game; it reads only `Mine` on Versus, calls `eval.ReadPairs` with analyzer chances and the leg's `IsAlt`, and answers 200 with an empty body when the slip is ineligible, the report is missing or empty, the cache errors (logged as a warning), or no reads remain.
- Registered the route in `clientTimingRoutes`, `web/static/app.js`, `nonScreenRoutes`, the server navigation non-page list, and the partial registry, and regenerated `web/static/app.css`.
- Added tests for the copy states and view selection, neutral rendered markup and whole-percent/no-x-in-y copy, open and locked rendering, empty answers for live/graded/single-leg/cross-game slips, outsider 404, nil report/load error/empty estimates, Versus viewer isolation before and after reveal, and extended the hidden-leg route walk.

### Task 4: Add `ShowPairs` and the slot to the open and pre-kickoff locked layouts, clear it on…

- Added `SlipView.ShowPairs`, rendered the lazy `data-slip-pairs-slot` after the review block on open and pre-kickoff locked layouts, and cleared `ShowPairs` in `NewShareHandler`. The slot eligibility check lives in `showsSlipPairs` so `buildSlipPage` stays under the cyclomatic-complexity gate.
- Added tests for the slot on open and locked pages, its absence on live, graded, and share pages, and for the slip page and panel never touching `EvalCache.Get` (using a source that fails the test if loaded).
- Updated `docs/reference/routes.md`, the hub section of `docs/concepts/slips.md`, and the report readers and `correlation` context note in `docs/concepts/docs-hub.md`, trimming nearby prose to keep the route and slips line budgets.
- Ran the phone check against the production clone report (`EVAL_REPORT_FILE` generated from the 2026-12-29 backup) on slips with 1, 3, and 15 pairs at 375px in `paper-turf` (dark) and `almanac` (light): zero horizontal overflow, no card overflow, 44px disclosure targets, and the 15-pair card keeps the top three linked pairs with both directions represented behind `All 15 pairs`.

## Deviations

### Task 3

- Linked rows also show the pair's two leg names (`{legA} + {legB}`). The design's copy table showed names only on no-link and not-measured rows, but the proposal's goal and the Versus verification require the card to name each pair on the ticket.

## Open issues

None.

## Next-phase notes

### Task 3

- The route is ready for the slot: it returns an empty 200 body for every no-show case, so `hx-swap="outerHTML"` can remove the slot.
- `ShowPairs`, the open/pre-kickoff locked slot, share-page clearing, the slip-page never-loads-report test, docs updates, and the phone check are still Task 4.
- `slipFixture` now keeps its `deps` so tests can swap `EvalCache` and rebuild the handler; `versusLobbyFixture` has an `evalCache` field wired into its handler.

### Task 4

- The slot only appears in the open and pre-kickoff locked layouts (the `LOCKED` branch and open `else` branch); live, graded, Versus lobby/revealed, and share templates do not render it.
- Phone-check fixtures live only in the gitignored `data/` clone copy; the production report was generated to `data/market-eval.json` and is also gitignored.

## Files touched

- `cmd/server/navigation_test.go`
- `docs/concepts/docs-hub.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/client_timing.go`
- `internal/web/docs.go`
- `internal/web/engagement_test.go`
- `internal/web/pairs.go`
- `internal/web/pairs_internal_test.go`
- `internal/web/pairs_test.go`
- `internal/web/render.go`
- `internal/web/share.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/versus_lobby_test.go`
- `internal/web/versus_route_walk_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 200ms, generate 500ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
