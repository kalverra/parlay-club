---
slug: live-chance-evaluator
run: 20261229-020103-live-chance-evaluator
outcome: done
generated: 2026-12-29T02:11:55Z
---

# Run summary: live-chance-evaluator

## Outcome

- Status: done
- Branch: live-chance-evaluator
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 3
- Duration: 9m50s
- Cost: $—
- Fresh input tokens: 565800
- Cache read tokens: 5952497
- Cache write tokens: 0
- Output tokens: 69077

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 5126030 | $— |
| gemini-4-neon-medium | 1461344 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 6m16s | 64% |
| Gate checks | 38s | 6% |
| Review | 1m32s | 16% |
| Other | 1m24s | 14% |

## Phases

### Phase 1: One evaluator for the pages

Tasks:

- [x] Add `progress.Week` with per-game fair references and a benchmark. Move the slip page, group overview, and Live to it with the page half of the parity test, then delete `EvaluateSlipFromGames` and `FairProbsFromReview`.
- [x] Show only the viewer's own ticket for a Versus slip on This week, with tests for a member, a member with no legs, and a non-member. Update the spotlight text in `docs/concepts/groups.md`.

Phase totals: 2 checkpoints, 5m4s, $—, 4373329 input / 35202 output / 4120438 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `progress.Week` with per-game fair references and a benchmark. Move the slip page…

- Made `analyzer.FairProbResolver` group odds by game ID and build sharp/line benchmarks per game on first use.
- Added `progress.Week` (`NewWeek`, `Game`, `Evaluate`) and `SlipEvaluation.EarliestLiveKickoff`; deleted `progress.EvaluateSlipFromGames`.
- Moved the slip page (`buildSlipPage`), group overview (`buildGroupOverviewPage`), and Live (`buildLiveSlipCard` via `progressByWeek`) to `progress.Week`.
- Verified `analyzer.FairProbsFromReview` matched `progress.NewWeek` across all 24 legs in all 4 sandbox stages (`morning`, `early-loss`, `all-clear`, `sunday-complete`), then deleted `analyzer.FairProbsFromReview`.
- Added `BenchmarkWeekEvaluateSlipPage` (~4.85 ms/op, ~8.0 MB/op for 16 games / ~10,496 odds rows / 4 legs across 3 games) and `TestLiveChanceParityAcrossPages` covering 50/50 market (-150 leg -> 50%), live score change parity, and nil-odds fallback (60%).

### Task 2: Show only the viewer's own ticket for a Versus slip on This week, with tests for a…

- Updated `buildGroupOverviewPage` in `internal/web/home.go` to filter `ws.Visible` with `legsForUser(ws.Visible, in.ViewerID)` when `ws.Slip.Mode.IsVersus()`, so Versus spotlight cards evaluate only the viewer's ticket and hide the live bar when the viewer has no legs.
- Added the `"versus spotlight evaluates only the viewer ticket"` subtest in `internal/web/home_overview_test.go` covering a slip member with legs (50% instead of combined 25%), a slip member with no legs (no live bar, status line preserved), and a non-member (no live bar, status line preserved).
- Updated the `/groups/{id}/week` spotlight description in `docs/concepts/groups.md` to document Versus ticket scoping.
- Verified with `go test -short ./internal/web -run 'TestBuildGroupOverviewPageStates|TestGroupWeekSpotlightLiveProgress'` and `good-vibes docs lint` (0 errors).

### Phase 2: One evaluator for snapshots

Tasks:

- [x] Move the recorder to `progress.Week`, merge its two load paths, and add the snapshot half of the parity test. Update "Hit-chance charts and sparklines" and the `internal/progress` list in `docs/reference/odds-math.md`.

Phase totals: 1 checkpoints, 4m21s, $—, 2029692 input / 30496 output / 1746677 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Move the recorder to `progress.Week`, merge its two load paths, and add the snapshot…

- Replaced `evaluateSlipForSnapshots`, `indexGamesAndBoxes`, `buildLiveProbSamples`, and `buildLiveProbSamplesWithFairProbs` in `internal/refresh/live_snapshots.go` with `progress.Week` (`eval.Evaluate`, `eval.EarliestLiveKickoff`, and `week.Game`).
- Merged the two week-loading paths in `recordLiveSnapshots` and `recordLiveSnapshotsForSlips` into `loadSnapshotWeek` / `snapshotWeekData` and unified per-slip recording in `recordSlipSnapshots`.
- Updated `TestBuildLiveProbSamplesEventNotesFromPlaysAndSettlements` in `internal/refresh/live_snapshots_test.go` to construct `progress.Week` directly and call `buildLiveProbSamplesFromEval`.
- Extended `TestLiveChanceParityAcrossPagesAndSnapshots` in `internal/web/live_chance_parity_test.go` to verify recorded snapshot parity with the slip page, This week, and Live (50% with a 50/50 market at -150, moving together on score change, and 60% with no odds).
- Updated "Hit-chance charts and sparklines" and the `internal/progress` API table in `docs/reference/odds-math.md`.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
