---
slug: live-prob-accuracy
run: 20261214-183315-live-prob-accuracy
outcome: done
generated: 2026-12-14T18:54:26Z
---

# Run summary: live-prob-accuracy

## Outcome

- Status: done
- Branch: live-prob-accuracy
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 3 of 3
- Phases: 3
- Checkpoints: 4
- Duration: 20m20s
- Cost: $—
- Fresh input tokens: 1006804
- Cache read tokens: 10924292
- Cache write tokens: 0
- Output tokens: 116720

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 8698256 | $— |
| gemini-4-neon-medium | 3349560 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 15m57s | 78% |
| Gate checks | 3s | 0% |
| Review | 2m32s | 12% |
| Other | 1m48s | 9% |

## Phases

### Phase 1: Ingest ESPN remaining timeouts and add timeout-aware Q4 bleed

Tasks:

- [x] Add `internal/db/migrations/0036_game_timeouts.sql` (`home_timeouts`, `away_timeouts` on `games`), parse both fields in `internal/ingest/espn/scoreboard.go`, persist them in `internal/db/games.go` and `internal/refresh`, update `effectiveRemainingFraction` in `internal/progress/situation.go` to bleed earlier when the trailing defense has 0–1 timeouts left, update `docs/reference/schema.md`, and add fixture and unit tests.

Phase totals: 1 checkpoints, 3m20s, $—, 2449132 input / 22213 output / 2230159 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/db/migrations/0036_game_timeouts.sql` (`home_timeouts`, `away_timeouts`…

- Added `internal/db/migrations/0037_game_timeouts.sql` with nullable `home_timeouts` and `away_timeouts` columns on `games`, and updated `internal/db/games.go` and `internal/refresh/sources.go` to persist and scan both fields.
- Updated `internal/ingest/espn/scoreboard.go` to parse `homeTimeouts` and `awayTimeouts` from live `situation` payloads, clamping values to `0..3` and leaving them `nil` for scheduled/final games.
- Updated `effectiveRemainingFraction` in `internal/progress/situation.go` to start one-score Q4 victory-formation bleed earlier when the trailing defense has 0 (`120s -> 95s`) or 1 (`95s -> 65s`) timeouts remaining, falling back to `75s -> 40s` when 2+ or `nil`.
- Updated `docs/reference/schema.md` and added fixture/unit tests in `internal/ingest/espn/scoreboard_test.go`, `internal/db/games_test.go`, and `internal/progress/situation_test.go`.
- Dropped an unused `progress.SlipProgress` return value from `buildLiveProbSamples` in `internal/refresh/live_snapshots.go` (and updated `internal/refresh/live_snapshots_test.go`) to clear a pre-existing `unparam` lint issue.

### Phase 2: Anchor live hit chances to de-vigged Fair references

Tasks:

- [x] Add `EvalOptions` and `EvaluateLegWithOptions` in `internal/progress/progress.go`, wire de-vigged `HitChance.Prob` from cached odds into both `internal/web/slips.go` and `internal/refresh/live_snapshots.go` via a shared helper, and add tests proving pre-game review, live cards, and recorded snapshots share the same baseline.

Phase totals: 1 checkpoints, 7m12s, $—, 3140189 input / 29665 output / 2910303 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Add `EvalOptions` and `EvaluateLegWithOptions` in `internal/progress/progress.go`, wire…

- Added `EvalOptions` and `EvaluateLegWithOptions` in `internal/progress/progress.go`, anchoring `PreGameProb` (and `anchorProb`) to `opts.FairProb` when in `(0, 1)` while keeping `EvaluateLeg` delegating with zero options.
- Added shared helpers `FairProbsFromReview` and `FairProbsForLegs` in `internal/analyzer/fair_ref.go` so both the web handler and snapshot recorder resolve `HitChance.Prob` through `hitChanceFor` / `ResolveFairRef`.
- Wired de-vigged `HitChance.Prob` into `evaluateSlipProgress` in `internal/web/slips.go` (from the already-computed `analyzer.ReviewSlip`) and into `recordLiveSnapshots` / `recordLiveSnapshotsForSlips` in `internal/refresh/live_snapshots.go` (via one `OddsForWeek` SQLite query per week).
- Added unit and integration tests in `internal/progress/progress_test.go`, `internal/analyzer/fair_ref_test.go`, `internal/refresh/live_snapshots_test.go`, and `internal/web/slips_unit_test.go` verifying pre-game review, live cards, and recorded snapshots share the same baseline.

### Phase 3: Q4 blowout starter-pull dampening and observed-pace blending

Tasks:

- [x] Add Q4 blowout starter-pull dampening (`|margin| >= 21`) in `internal/progress/situation.go` and bounded post-Q1 observed-pace blending (`0%–20%` weight, clamped `0.4×–1.8×`) in `internal/progress/progress.go`, update `docs/reference/odds-math.md`, and add unit tests in `internal/progress/progress_test.go` and `internal/progress/props_test.go`.

Phase totals: 2 checkpoints, 9m21s, $—, 6201560 input / 61871 output / 5679524 cache read / 0 cache write tokens

Checkpoints: task-3, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add Q4 blowout starter-pull dampening (`|margin| >= 21`) in…

- Added Q4 blowout starter-pull dampening (`blowoutDampener`) in `internal/progress/situation.go`, scaling Q4 leads of 21–27 by `0.40` and 28+ by `0.25` for passing/receiving/scoring props, Q4 leads of 21+ by `0.60` for rushing/scrimmage props, and Q4 deficits of 24+ by `0.65`, while keeping Q1–Q3 and OT neutral (`1.0`).
- Added bounded post-Q1 observed-pace blending (`blendObservedPace`) in `internal/progress/progress.go` and wired `elapsed = 1.0 - baseRemFrac` through `evaluateTotal`, `evaluateTeamTotal`, `evaluatePlayerProp`, `evaluateMonotonicNormalTotal`, and `evaluateNormalOverUnder` (`0%–20%` weight ramping over `elapsed` `0.25..0.75`, observed pace clamped to `0.4×–1.8×` of prior `muFull`).
- Updated `docs/reference/odds-math.md` to document `EvalOptions.FairProb`, timeout-aware Q4 bleed, `blendObservedPace`, `blowoutDampener`, and `EvaluateLegWithOptions`.
- Added unit tests `TestObservedPaceBlend` in `internal/progress/progress_test.go` and `TestBlowoutStarterPullDampening` in `internal/progress/props_test.go`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
