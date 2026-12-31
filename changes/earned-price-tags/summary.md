---
slug: earned-price-tags
run: 20261231-161640-earned-price-tags
outcome: done
generated: 2026-12-31T16:50:17Z
---

# Run summary: earned-price-tags

## Outcome

- Status: done
- Branch: earned-price-tags
- Close-out: written
- Close: pending
- Final verdict: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 31m4s
- Cost: $2.41
- Fresh input tokens: 2022668
- Cache read tokens: 47146714
- Cache write tokens: 0
- Output tokens: 262315

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/minimax-m4 | 25263433 | $2.04 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 24168264 | $0.37 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 19m36s | 63% |
| Worker commands | 3m56s | 13% |
| Worker other | 1m5s | 3% |
| Gate checks | 2m13s | 7% |
| Review | 2m53s | 9% |
| Other | 1m21s | 4% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `gofmt -w internal/board/highlights.go internal/board/highlights_test.go && git diff --stat && good-vibes verify --exec -- go test -race ./...` | lint | 1 | 1m8s |
| `go test -short ./...` | test | 6 | 58s |
| `good-vibes verify lint` | other | 1 | 25s |
| `go test ./internal/web/` | test | 3 | 17s |
| `go test ./internal/eval/... ./cmd/eval/... ./internal/replay/... ./internal/record/... ./internal/web/...` | test | 2 | 11s |

Duplicate work:

- `go test -short ./...`: 6 runs, 58s; the gate ran `test` 5 times, 49s.
## Phases

### Phase 1: Decide the tag from evidence

Tasks:

- [x] Split the hold row into a scoring measured `hold_drag` and a note-only `hold_drag_est` (new stable code, impact 0, detail that says the number is a guess and does not move the tag); leave `baselineHold` and `LegHold` alone; make `Facts()` return moving rows first and then informational rows, capped at three, so a leg can show both "no market read" and "hold is a guess"; update the analyzer tests for rows, impacts, the score invariant, and `Facts()`.
- [x] Replace the cutpoint function with the evidence decision (`valueGoodMinScore`, `valueRipOffHoldPoints`, `Rip Off` checked first), rework `valueVerdicts` and the fallbacks so a nothing-measured `Fair Price` says so, update `Catalog()` with both hold rows and the new section rule, and update the analyzer copy tests.
- [x] Docs: rewrite the Price tag section of `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`, rewrite the glossary `Price tag` entry and the `Signal` entry's `Good Price` definition, and update the Price tag answers in the web docs copy so no surface still states cutpoints or a score.

Phase totals: 3 checkpoints, 14m32s, $0.27, 18075297 input / 110274 output / 17084976 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Split the hold row into a scoring measured `hold_drag` and a note-only `hold_drag_est`…

- Split the hold row so measured two-way hold stays `hold_drag` (same points) and the baseline guess becomes `hold_drag_est` with impact 0 and a detail that calls it a guess and says it does not move the tag; `baselineHold` and `LegHold` are unchanged.
- `ValueGrade.Facts()` now returns moving rows sorted by absolute impact first, then informational rows in original order, capped at three, so a leg can show both `hold_drag_est` and `price_thin`.
- Updated analyzer tests for measured vs. estimated rows, zero-impact score invariant, and `Facts()` ordering, both info rows, and the three-row cap.
- Updated existing board, research, and web test expectations that depended on estimated hold moving the score or tag.

### Task 2: Replace the cutpoint function with the evidence decision (`valueGoodMinScore`…

- Replaced the cutpoint tag decision with the evidence rule: `Good Price` needs a positive measured row and a score of 88 or higher; `Rip Off` needs a material measured negative (chalk, poor price, or 3+ hold points over 5%) or two negatives; everything else is `Fair Price`. `Rip Off` is checked first and `hold_drag_est` never scores or decides.
- Reworked verdicts so a nothing-measured `Fair Price` reads "No market read yet. Nothing was measured against this price.", while a measured fair leg reads "Fair price. Nothing measured wrong."; `hold_drag_est` never becomes the deciding row.
- Added the `hold_drag_est` catalog entry with points `0`, clarified `hold_drag` as measured-only, and rewrote the `value_grade` section rule around the evidence rule instead of cutpoints.
- Updated analyzer tests for the tag boundaries, verdict copy, catalog entries, and positive-row/boundary cases; adjusted board, replay, and web fixtures and expectations so the full short suite passes under the new tag mix.

### Task 3: Docs: rewrite the Price tag section of `docs/reference/analyzer-rules.md` and…

- Rewrote the Price tag sections in `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`: `hold_drag` is measured-only, `hold_drag_est` is a zero-impact note, tags follow the evidence rule with `Rip Off` first, and `Facts()` ordering, verdicts, and the `baselineHold` distinction for `LegHold` and the vig stack are documented.
- Rewrote the glossary `Price tag` entry and the `Signal` entry's `Good Price` definition in `GLOSSARY.md`.
- Updated the web docs copy in `internal/web/docs.go` (grading hub bullet, FAQ answer, `Good Price` and `Hold drag` glossary entries) and `web/templates/analyzer_guide.html` so user-facing copy no longer states the old cutpoints or a score-only definition.
- `good-vibes docs lint` reports zero errors and `go test -short ./...` passes.

### Phase 2: Make every reader follow the new rule

Tasks:

- [x] Check the board readers (highlights pools, Quick Picks, the Signals `Good Price` tab, the optimizer, the explore tag filter) against the new tags, fix any surface that hard-codes the old score or cutpoints or that now reads a score in its copy, and pin with tests that each pool still fills from `Fair Price` and never emits `Rip Off`.
- [x] Bump `eval.SnapshotVersion` so no stale market-eval snapshot is served, keep policy rows printing when a `Good Price` policy finds no legs, confirm a replayed settled slip reports the new tags in the Record Book, and update the affected record, replay, eval, and web tests.

Phase totals: 2 checkpoints, 8m27s, $0.20, 5894147 input / 32526 output / 5508326 cache read / 0 cache write tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Check the board readers (highlights pools, Quick Picks, the Signals `Good Price` tab…

- Changed the balanced and longshot highlight pools to prefer `Good Price`, widen to `Fair Price` to fill, and never emit `Rip Off`; the balanced fit path now filters to Good/Fair as well, and Safe keeps its existing Fair fallback.
- Verified the optimizer, Quick Picks, Signals `Good Price` tab, and explorer tag filter follow the Price tag instead of a score, and updated the highlights strip copy to say Good Price or Fair Price where pools now fall back.
- Removed the score from the glossary `Signal` definition and updated the analyzer docs for Fair fallback highlights; kept `docs/concepts/analyzer.md` within its 340-line concept budget.
- Added tests pinning Fair Price fills and no `Rip Off` output for every highlights risk mode and the fit path, every optimizer mode, Quick Picks, plus tests that the explorer and Signals filters read tags rather than high scores.
- `go test -short ./...` and `good-vibes docs lint` pass; no analyzer docs error remains.

### Task 5: Bump `eval.SnapshotVersion` so no stale market-eval snapshot is served, keep policy…

- Bumped `eval.SnapshotVersion` from `v3` to `v4` so persisted market-eval snapshots with old Price tags are invalidated, and pinned `"v4"` in a test; stale fixture payloads now represent `v3`.
- Pinned that Good Price policy rows still print with zero slips in the text report, the eval report, and the market-eval web page, including a zero-slip Good Price row in the web sample report.
- Confirmed replayed settled slips report the new tags through both `replay.BuildRecordGrades` and the Record Book report: measured positive rows earn `Good Price`, measured hold alone stays `Fair Price`, estimated hold stays `Fair Price`, and heavy chalk stays `Rip Off`.
- Updated the affected eval, replay, and web tests, including the Record Book replay-grade report assertions for `Fair Price`.

### Phase 3: Measure the archive before and after

Tasks:

- [x] Run `go run ./cmd/eval --db <prod clone> --format text` before and after the change and write the new tag mix, per-tag decided legs and ROI, Parlay letter mix, and `Good Price` policy sample counts into the phase handoff; name any follow-up the numbers call for (Parlay letter bands, a shelf that stopped filling) without implementing it.

Phase totals: 2 checkpoints, 7m35s, $1.94, 25015425 input / 116015 output / 24398336 cache read / 0 cache write tokens

Checkpoints: task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Run `go run ./cmd/eval --db <prod clone> --format text` before and after the change and…

- Ran `go run ./cmd/eval --db data/prod-clone/prod-2026-12-29.db --format text` before and after the change against the same 2026-12-29 prod clone; before matched the design baseline exactly and data coverage was identical.
- Recorded the new `PRICE TAG PAYOUT EFFICIENCY`: `Good Price` 395 decided legs (0.67% of 59,316), 50.4% hit, −4.0% ROI; `Fair Price` 48,845 (82.4%), 42.5% hit, −10.6% ROI; `Rip Off` 10,076 (17.0%), 70.8% hit, −6.7% ROI. That is within the simulated ~1% / ~17% expectation (no constants tuned).
- Recorded the new `PARLAY GRADES` letter mix on 8,750 synthetic slips: A 5,701, B 3,015, C 34, D 0, F 0 (before: A 2,817, B 5,702, C 228, D 3, F 0). A rose from 32.2% to 65.2%, so the Parlay letter bands need a follow-up.
- Recorded `Good Price` policy sample counts before → after: 2-leg Safe 37 → 8, 3-leg Balanced 30 → 19, 3-leg Longshot 26 → 5, Cross-game 2-leg 48 → 32, 4-leg Safe 18 → 3, 5-leg Safe 13 → 2, 6-leg Safe 9 → 1, 5-leg Balanced 17 → 10, 5-leg Longshot 15 → 1. Every policy row still prints with nonzero slips.
- Wrote the full measurement into `changes/earned-price-tags/handoffs/phase-3.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
