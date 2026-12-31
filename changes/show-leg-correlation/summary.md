---
slug: show-leg-correlation
run: 20261231-034511-show-leg-correlation
outcome: done
generated: 2026-12-31T04:39:31Z
---

# Run summary: show-leg-correlation

## Outcome

- Status: done
- Branch: show-leg-correlation
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 52m7s
- Cost: $1.22
- Fresh input tokens: 1639489
- Cache read tokens: 40362962
- Cache write tokens: 0
- Output tokens: 289575

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 6767891 | $0.79 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 35524135 | $0.43 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 38m6s | 73% |
| Worker commands | 4m33s | 9% |
| Gate checks | 1m0s | 2% |
| Review | 7m14s | 14% |
| Other | 1m14s | 2% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 1 | 1m1s |
| `good-vibes verify lint` | other | 4 | 1m0s |
| `good-vibes verify test` | other | 4 | 51s |
| `mkdir -p data && go run ./cmd/eval --db "$HOME/Projects/parlay-club/data/prod-clone/prod-2026-12-29.db" --format snapshot --out data/market-eval.json && ls -lh data/market-eval.json` | other | 1 | 20s |
| `node /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/phone-pairs.mjs` | other | 3 | 14s |

## Phases

### Phase 1: Read a slip's pairs

Tasks:

- [x] Change `gameFavDogTeams` to take legs and the two teams, and prove the estimator's output does not change.
- [x] Add `ReadPairs` with its state rules, chance-range check, and ordering, plus the state table tests and the name-agreement test.

Phase totals: 2 checkpoints, 9m0s, $0.09, 3357291 input / 63893 output / 3058112 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Change `gameFavDogTeams` to take legs and the two teams, and prove the estimator's…

- `gameFavDogTeams` now takes `[]PairLeg` plus the home and away team names; the estimator and linter adapt their `EvaluatedLeg` slices through `pairLegsFrom`.
- Added the shared `PairLeg` view (`Leg`, `Chance`, `Alt`) and changed `otherGameTeam` to take the two team names directly.
- Added `TestGameFavDogTeams` for spread resolution and moneyline fallback, and `TestPairDiscoveryOutputWithSpreadAndMoneylineFallback` pinning the estimator's full archetype output and key counts/lifts for a fixture covering spreads, moneylines, totals, and same-team props.
- Checked the fixture's marshaled summary before and after the refactor: identical.

### Task 2: Add `ReadPairs` with its state rules, chance-range check, and ordering, plus the state…

- Added `internal/eval/pairread.go` with `PairState` (`PairLinked`, `PairNoLink`, `PairNotMeasured`), `PairRead`, and the pure `ReadPairs(legs, estimates)` reader.
- `ReadPairs` skips `book_refuses` pairs, applies the not-measured rules (OTHER market, missing non-total team, missing chance, alternate spread, missing estimate, chance outside the archetype's side range), classifies linked pairs by interval, 2-point lift, and whole-percent difference, and returns linked pairs by strongest absolute shrunk lift first, then no-link and not-measured pairs in slip order.
- Added shared slip-side favorite resolution that ignores alternate spread lines, and used the existing `gameFavDogTeams`, `pairArchetype`, and `analyzer.Lint` paths so reader and estimator names cannot drift.
- Added state table tests covering every rule, boundary chances, 1.9/2.1 lifts, zero-touching intervals, clamped ranges, swapped chance-range sides, ordering, and a name-agreement test over a fixture slate covering spreads, moneylines, totals, same-player, same-team, and opponent pairs in both leg orders.

### Phase 2: Show the read on the slip screen

Tasks:

- [x] Add `GET /slips/{id}/pairs` and the `slip-pairs` partial with all copy states and the `pair-readout` term context. Register the route in the timing and non-screen lists, and cover route, Versus, no-report, and copy cases.
- [x] Add `ShowPairs` and the slot to the open and pre-kickoff locked layouts, clear it on share pages, and test that the slip page never loads the report. Update `docs/reference/routes.md`, the hub section of `docs/concepts/slips.md`, and the report's readers in `docs/concepts/docs-hub.md`, trimming where a line budget is tight. Do the phone check.

Phase totals: 3 checkpoints, 42m40s, $1.12, 38439301 input / 221458 output / 37117320 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
