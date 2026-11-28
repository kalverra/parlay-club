# Phase 1: Phase 1: Market-only fair reference and leg-count-neutral price

## Done

### Task 1: Add `FairRef` resolution in `internal/analyzer`. - Resolve in order: Tier 1/2 sharp (with game-line shift), Tier 3 consensus at the leg's line, a new line-keyed Tier 4 same-book two-way de-vig in `sharp.go`, and a one-sided estimate for ANYTIME_TD from a `V2Config` typical hold (capped at B with an "Unverified Price" descriptor). - Stop feeding nfelo, MarketScript, the prop model, and the retail ÷ 1.045 fallback into the letter's probability. - Mark legs with no reference `ThinData` with no letter. - Tests: the game-line, prop, ANYTIME_TD, and thin-data cases from Verification.

- Added `FairSource`, `FairRef`, `ThinData`, and `ThinReason` to `LegGrade` (and `ThinData`/`ThinReason` to `SlipGrade`) in `internal/analyzer/grade.go`.
- Added line-keyed `SharpLineKey`, `BuildSharpLineBenchmarks`, and Tier 4 same-book two-way Power de-vigging in `internal/analyzer/sharp.go`, wired into `Game.SharpByLine` via `LoadContext` and `attachPreKickoffOddsSignals`.
- Implemented `resolveFairRef` in `internal/analyzer/grade_v2.go` resolving Tier 1/2 sharp (with game-line shift), Tier 3 consensus at the leg's line, Tier 4 same-book two-way de-vig, and `ANYTIME_TD` one-sided estimates from `V2Config.AnytimeTDTypicalHold` (capped at B / 84 with `"Unverified Price"` descriptor).
- Removed `GameLineMarketBlend`, `nfelo`, `MarketScript`, prop model, and retail `÷ 1.045` fallbacks from the letter's probability, and marked legs with no reference `ThinData` with no letter and a neutral `"Not enough data to grade"` pill.
- Added `internal/analyzer/fair_ref_test.go` covering game-line, prop Tier 4 two-way, `ANYTIME_TD`, and `ThinData` cases, and updated existing test fixtures that previously relied on retail/model fallbacks without market odds.

### Task 2: Replace the leg and slip Price & Vig math with `evToPriceScore` over per-leg EV against fair references. - Feed `FairRef.Prob` into the copula for `jointFair`, and take the n-th root of the ticket's EV so leg count never moves the letter. - Remove the parlay drag step, the "Compounding N legs" stability deduction, the slip-level chalk drag, and any slip-level longshot cap or nudge driven by leg count alone. - Expose `TicketHoldPct` on slip grades, and render it only in the drawer's Market Reality box as neutral text ("Book's cut on the whole ticket: ~N%"), never on the glance card. - Render the "Not enough data to grade" pill and the slip-level thin message. - Tests: the leg-count-neutral case, the SGP undercut case, and render tests at the GradeView level.

- Replaced leg and slip `Price & Vig` math with `evToPriceScore(ev, cfg)` over `V2Config.PriceCurveAnchors` against `FairRef.Prob`, feeding `FairRef.Prob` into the copula (`estimateSlipJoint`) and taking the n-th root of `jointFair * combinedDecimal` for slip `perLegEquivEV`.
- Removed `ParlayFreeLegs` / `ParlayVigDragStep`, the `"Compounding N legs"` stability deduction, slip-level chalk drag (`chalkCount > 1` deductions and `ruleChalkDrag`), `PillLegBloat` / `PillHeavyChalk` slip pills, and the leg-count-only cleanup nudge.
- Exposed `TicketHoldPct` on `SlipGrade` and rendered it solely inside the drawer's Market Reality box as neutral text (`"Book's cut on the whole ticket: ~N%"`), never on the glance card.
- Wired `ThinData` and `ThinReason` into `GradeView`, `build-grade-l1`, and `research_bet.html` to render the neutral `"Not enough data to grade"` pill and the slip-level thin message (`"Not enough data to grade the whole ticket"`).
- Added `TestV2_LegCountNeutralAndTicketHold`, `TestV2_SGPUndercutScoresLowerThanCrossGame`, and `TestGradeView_TicketHoldAndThinDataRendering`, and updated affected v2/board/eval test expectations.

### Task 3: Docs: rewrite the grading sections of `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` (fair reference order, per-leg price curve, leg-count neutrality, book cut as a fact, thin data). Update `docs/reference/odds-math.md` for the Tier 4 two-way de-vig. Update the `/docs/grading` guide template and `RuleDocs`/rubric output. Change the highlights copy to name fair-price selection.

- Rewrote the grading sections of `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document `FairRef` resolution order, `evToPriceScore` over `PriceCurveAnchors`, leg-count neutrality, neutral `TicketHoldPct` in Market Reality, and `ThinData` handling.
- Updated `docs/reference/odds-math.md` for Tier 4 same-book two-way Power de-vigging (`BuildSharpLineBenchmarks` and `SharpLineKey`).
- Updated `web/templates/analyzer_guide.html`, `internal/web/analyzer.go` (`buildModelCard`, `guidePillars`), `internal/analyzer/docs.go` (`GradeRubricFor` band descriptions), and `internal/web/analyzer_test.go` for `/docs/grading`.
- Updated highlights copy in `web/templates/partials.html`, `internal/board/highlights.go`, `docs/concepts/analyzer.md`, and `docs/concepts/slips.md` to name fair-price selection (`"Picks priced at or better than fair"` / `"Fair or better price"`).

## Deviations

### Task 2

`PriceCurveAnchors` includes `{0.08, 100}` and `{0.05, 96}` above `{0.02, 92}` so that strong +EV legs still reach A (85+) while the four-pillar weighted rollup remains active ahead of Phase 2.

### Task 3

Kept v1 `parlay_drag` and `chalk_drag` in `GradeRubricFor`'s `SlipFactors` (`internal/analyzer/docs.go`) because `EngineV1` and `TestGradeRubricForNonActiveRubric` still test the v1 additive rubric reference, while updating the band descriptions and the v2 guide sections.

## Open issues

### Task 1

`EngineV2` still uses the four-pillar weighted rollup (`rollupLegScore`) and `nfelo` overlay divergence in `EvaluateOverlays` until the remaining Phase 1 and Phase 2 tasks land, so a +100 fair-priced spread still rolls up to 81 (B) rather than 85+ (A) until `evToPriceScore` replaces the pillar rollup.

### Task 2

`EngineV2` still uses the four-pillar weighted rollup until the next task replaces it with `evToPriceScore` + explained script/risk factors.

### Task 3

`EngineV2` still uses the four-pillar weighted rollup (`rollupLegScore`) ahead of Phase 2's score-plus-explained-factors refactor, so the `/docs/grading` guide still lists the four v2 pillar weights until Phase 2 lands.

## Next-phase notes

### Task 1

`Game.SharpByLine` is populated by `BuildSharpLineBenchmarks`; tests constructing `analyzer.Game` directly can set either `Sharp` or `SharpByLine`.

### Task 2

`V2Config.PriceCurveAnchors` already holds the design's exact anchor points from `+2% -> 92` down to `-25% -> 42`; once the four-pillar rollup is removed, `+2%` and above can cap at `92` if desired.

### Task 3

When Phase 2 replaces the four-pillar rollup with base price score plus explained script/risk factors and gated model leans, update `guidePillars` and `web/templates/analyzer_guide.html` (`#pillars`, `#leg-grades`, `#slip-grade`) to match.

## Files touched

- `cmd/eval/main_test.go`
- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/analyzer.go`
- `internal/analyzer/diagnostics.go`
- `internal/analyzer/diagnostics_test.go`
- `internal/analyzer/docs.go`
- `internal/analyzer/fair_ref_test.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_test.go`
- `internal/analyzer/sharp.go`
- `internal/analyzer/signals.go`
- `internal/board/board_test.go`
- `internal/board/explorer_test.go`
- `internal/board/highlights.go`
- `internal/eval/cache_test.go`
- `internal/eval/metrics_test.go`
- `internal/eval/replay.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/eval_results_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/record_test.go`
- `internal/web/slips_test.go`
- `web/static/app.css`
- `web/templates/analyzer_guide.html`
- `web/templates/partials.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: generate 600ms, lint 7.2s, test 9.5s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
