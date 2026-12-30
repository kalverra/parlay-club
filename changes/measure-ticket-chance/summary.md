---
slug: measure-ticket-chance
run: 20261230-220552-measure-ticket-chance
outcome: done
generated: 2026-12-30T22:55:25Z
---

# Run summary: measure-ticket-chance

## Outcome

- Status: done
- Branch: measure-ticket-chance
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)
- Final verdict: docs:opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 11
- Duration: 47m28s
- Cost: $1.52
- Fresh input tokens: 2468172
- Cache read tokens: 34591090
- Cache write tokens: 0
- Output tokens: 354277

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 9481476 | $0.95 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 27932063 | $0.56 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 28m12s | 59% |
| Worker commands | 5m10s | 11% |
| Worker other | 44s | 2% |
| Gate checks | 2m7s | 4% |
| Review | 10m1s | 21% |
| Other | 1m15s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `gofmt -w internal/eval/tickets.go internal/eval/pairs.go internal/eval/loader_internal_test.go && good-vibes verify --exec -- go test -race ./...` | lint | 1 | 58s |
| `good-vibes verify test` | other | 4 | 39s |
| `good-vibes verify lint` | other | 3 | 35s |
| `mkdir -p /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/eval-out && /usr/bin/time -p go run ./cmd/eval --db /Users/adamhamrick/Projects/parlay-club/data/prod-clone/prod-2026-12-29.db --format snapshot --out /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/eval-out/market-eval.json && ls -l /private/var/folders/2l/06jbymcj3mn7yp510wxm_jq40000gn/T/opencode/eval-out/market-eval.json` | other | 1 | 20s |
| `sleep 20` | other | 1 | 20s |

Duplicate work:

- `go test -short ./...`: 1 run, 11s; the gate ran `test` 8 times, 59s.
## Phases

### Phase 1: Count each prop once

Tasks:

- [x] Resolve one team and athlete ID per player name per game before `buildCanonicalLegs` groups rows, using the roster first and the game's own rows second. Cover the duplicate, shared-name, and never-known cases in `loader_internal_test.go`.
- [x] Bump `SnapshotVersion` to `v3`, test that a `v2` payload reads as a clean miss, and update the loader description in `docs/concepts/analyzer.md`, trimming prose there to stay inside its line budget.

Phase totals: 3 checkpoints, 9m59s, $0.17, 6551402 input / 86058 output / 5888000 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

### Task 1: Resolve one team and athlete ID per player name per game before `buildCanonicalLegs`…

- Added `resolvePlayers` in `internal/eval/loader.go` to build one identity per normalized player name before `buildCanonicalLegs` groups rows.
- Roster lookup still wins, then a single home/away team seen on the game's own rows fills blank teams, merging those rows into one leg with one median.
- Names seen on both home and away teams stay apart, each keeping its own team and team-specific roster identity.
- Names never seen on a team keep a blank team and no athlete ID.
- Added duplicate, shared-name, and never-known tests in `loader_internal_test.go`.

### Task 2: Bump `SnapshotVersion` to `v3`, test that a `v2` payload reads as a clean miss, and…

- Bumped `SnapshotVersion` from `v2` to `v3` in `internal/eval/cache.go`.
- Switched the GCS and file version-mismatch tests to send a `v2` payload and added a direct `v2` decode-miss assertion.
- Rewrote the loader description in `docs/concepts/analyzer.md` to cover roster-first player resolution and merged medians, trimming prose back to the 340-line budget.

### Phase review fix

- Added `canonicalRow` as the one eligibility predicate shared by `resolvePlayers` and `buildCanonicalLegs`, and removed the redundant `TOTAL` team reset in `buildCanonicalLegs`.
- Expanded the shared-name test to include a same-named roster player on each team plus a blank-team row, asserting each team row keeps its own athlete ID and position while the blank row stays blank.
- Clarified `resolvePlayers`'s comment to state that the returned slice matches `rows` by index and that blank rows of a shared name stay blank.
- Recorded parent-revision and phase-1 clone figures (coverage, leg calibration, Price tag, Parlay grades) in `task-1.md`.
- Restored the conditional clauses for the build preview and the `board-updated` event name in `docs/concepts/analyzer.md`.

### Phase 2: Estimate every pair

Tasks:

- [x] Add `clusteredError` with its hand-worked and copied-pairs tests.
- [x] Replace `PairCorrelationRow` and the Wilson interval with `PairEstimate`, `MinPairGames`, shrinkage, and chance ranges. Skip props with no team, turn the candidate lists into methods, and move the existing pair tests over with the new fixtures.
- [x] Print games and shrunk lift in the CLI's pair section, and rewrite the pair bullet in `docs/concepts/analyzer.md`.

Phase totals: 3 checkpoints, 8m44s, $0.13, 5573271 input / 63240 output / 5091578 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `clusteredError` with its hand-worked and copied-pairs tests.

- Added `internal/eval/clustered.go` with the additive `sums [6]float64` type and leave-one-game-out jackknife `clusteredError`, sorting game IDs for deterministic arithmetic and returning `ok=false` below the minimum or when any leave-one-out stat is undefined.
- Added `DefaultMinPairGames = 20` in `internal/eval/types.go`.
- Added `clusteredErrorWithMin` so fixtures can lower the minimum game count without changing the production signature.
- Added `internal/eval/clustered_internal_test.go` covering the hand-worked three-game case (SE 1/3), the minimum-games boundary, an undefined leave-one-out, and doubled pairs inside each game leaving the error unchanged.

### Task 4: Replace `PairCorrelationRow` and the Wilson interval with `PairEstimate`…

- Replaced `PairCorrelationRow` and the Wilson interval with `PairEstimate`, `ChanceRange`, and a single sorted `Estimates` list on `PairDiscoverySummary`; added `MinPairGames` to `Options` and `min_games`, `seen_archetypes`, and `estimates` to the JSON summary.
- Added leave-one-game-out lift errors, per-relationship empirical-Bayes shrinkage (`τ² = max(0, mean(L²) - mean(s²))`), raw and shrunk lifts, intervals around the shrunk lift, and pooled 5th-to-95th percentile predicted-chance ranges.
- Added `RedCandidates()` and `GreenCandidates()` methods that return estimates whose intervals clear zero, strongest shrunk lift first, so the candidate lists are no longer duplicated in JSON.
- Skipped props with still-blank teams before pairing while keeping them in leg calibration, and added games/unknown-team filtering plus `MinPairGames` coverage in tests.
- Moved the existing pair tests to the new estimates API and added fixtures for shrinkage, 30 pairs over 5 games, and unknown-team props; adjusted the CLI pair table only enough to compile against the removed `Direction`, `ZScore`, and `CoveredByLinter` fields.

### Task 5: Print games and shrunk lift in the CLI's pair section, and rewrite the pair bullet in…

- The CLI pair discovery heading now prints `min_games`, and each candidate row prints its game count (`Games`) and shrunk lift (`ShrunkLift%`) beside the raw lift and 95% interval.
- Added `TestWritePairDiscovery` covering the heading and new columns.
- Rewrote the pair correlation discovery bullet in `docs/concepts/analyzer.md` to describe per-relationship shrinkage, leave-one-game-out jackknife intervals, the 20-game floor, candidate views, chance ranges, and linter coverage.

### Phase 3: Calibrate tickets

Tasks:

- [x] Add the same-game and cross-game samplers, `TicketCalibration`, and its place on `Report`, with the skew, tied, and determinism tests and a check that Parlay grades do not move.
- [x] Add the CLI's `TICKET CALIBRATION` section with its test and a bullet in `docs/concepts/analyzer.md`. Run the report on the production clone and record the Done when numbers in the handoff.

Phase totals: 2 checkpoints, 9m26s, $0.13, 5407148 input / 74680 output / 4969356 cache read / 0 cache write tokens

Checkpoints: task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add the same-game and cross-game samplers, `TicketCalibration`, and its place on…

- Added `internal/eval/tickets.go` with its own PCG-seeded same-game and cross-game 2–6 leg samplers by lean (`over`, `under`, `mixed`), distinct-ticket dedupe, no repeated or opposing legs, and same-game `book_refuses` exclusion.
- Added `TicketGap`, `TicketCalibrationRow`, `TicketChanceBucket`, and `TicketCalibration` to `internal/eval/types.go` and `Report.ticket_calibration`: six lean/size rows, 30 chance buckets by lean and scope, leave-one-game-out jackknife intervals, and same-minus-cross excess intervals computed on the difference itself.
- Wired ticket calibration into `EvaluateSlateWithContext` and added tests for skewed independent legs (matching gaps and excess covering zero), tied in-game legs (same-game excess clears zero while the cross-game gap stays put), deterministic JSON across two runs, and Parlay grades staying unchanged.
- Updated the `clusteredError` comment to state that `total` counts each observation once while `byGame` adds cross-game observations to every game they touch.

### Task 7: Add the CLI's `TICKET CALIBRATION` section with its test and a bullet in…

- Added the CLI `TICKET CALIBRATION` section after `PARLAY GRADES`, printing all six lean/size rows with same-game, cross-game, excess gaps and 95% intervals, plus a second table for the 30 chance buckets. Missing intervals print `too few`.
- Added `TestWriteTicketCalibration` and extended the text/JSON report test to cover the new section's placement and fields.
- Added a ticket calibration bullet to `docs/concepts/analyzer.md` and trimmed the pair bullet to stay within the body line budget (335 body lines).
- Ran the production clone snapshot: 20.05s, 1,248,097 bytes (~1.2 MB), 2,504 estimates from 2,915 seen archetypes, 64,438 canonical legs and 59,316 settled legs.
- Done-when numbers on the clone: two-leg all-Under same-game gap +7.2% (95% CI +3.6% to +10.8%), cross-game gap +7.0% (+2.3% to +11.8%), excess +0.2% (-2.6% to +3.0%). Receiving yards over with the same player's receptions over: raw lift +15.37%, shrunk lift +15.29% (95% CI +14.20% to +16.37%). No player prop counted twice in a game: loader duplicate tests pass and the canonical leg count matches the phase-1 merged total.

### Phase 4: Show it on the eval page

Tasks:

- [x] Add the ticket section with the neutral bar option, table, bucket disclosure, "Too few to say" state, and handler tests. Check it at 375px, and update the Market-Wide Eval entry in `docs/concepts/docs-hub.md`.

Phase totals: 3 checkpoints, 18m40s, $1.09, 19222694 input / 125804 output / 18388712 cache read / 0 cache write tokens

Checkpoints: task-8, phase-4-review-2, final Review fixes: 1 Integration checks: 0

#### Done

### Task 8: Add the ticket section with the neutral bar option, table, bucket disclosure, "Too few…

- Added the **Do whole tickets land as often as we say?** section after leg calibration on `/docs/market-eval`, with the intro copy, real-week note copy, and a six-bar same-game excess chart.
- Added a `Neutral` option to `buildDivergingBarChart`; the ticket chart now uses `fill-line-strong` instead of positive/danger colors because a positive excess is not good news.
- Added the five-column ticket table (`Ticket`, `We said`, `Same game`, `Different games`, `Same-game extra`), excess intervals on enough rows, and a predicted-chance bucket `<details>` disclosure; rows and buckets without `Enough` show `Too few to say`.
- Added handler tests for a full report, a sparse report with the real week count in the note, and the neutral chart; updated the theme SVG count from three to four.
- Checked the section at 375px in dark (RedZone) and light (Almanac) using Chrome device emulation: no page-level horizontal overflow, and both tables fit inside the card. Updated the Market-Wide Eval entry in `docs/concepts/docs-hub.md`.

### Phase review fix

- Combined `ticketExpectedText` and `ticketExpectedHint` into one `ticketExpected` function with a named `ticketExpectedSameThreshold` constant.
- Removed the unused `MarketEvalTicketBucketView.Games` field and its assignment.
- Added a `tooFewToSay` package constant and used it in all three places.
- Corrected the sparse-row test comment to say the chart has two bars.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
