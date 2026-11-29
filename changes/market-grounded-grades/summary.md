---
slug: market-grounded-grades
run: 20261128-184042-market-grounded-grades
outcome: done
generated: 2026-11-29T00:22:10Z
---

# Run summary: market-grounded-grades

## Outcome

- Status: done
- Branch: market-grounded-grades
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-high approved (issues: 0)

## Totals

- Tasks: 17 of 17
- Phases: 6
- Checkpoints: 18
- Duration: 1h58m
- Cost: $—
- Fresh input tokens: 7074672
- Cache read tokens: 158323695
- Cache write tokens: 0
- Output tokens: 1171095

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 157432444 | $— |
| gemini-4-neon-high | 9137018 | $— |

## Phases

### Phase 1: Market-only fair reference and leg-count-neutral price

Tasks:

- [x] Add `FairRef` resolution in `internal/analyzer`. - Resolve in order: Tier 1/2 sharp (with game-line shift), Tier 3 consensus at the leg's line, a new line-keyed Tier 4 same-book two-way de-vig in `sharp.go`, and a one-sided estimate for ANYTIME_TD from a `V2Config` typical hold (capped at B with an "Unverified Price" descriptor). - Stop feeding nfelo, MarketScript, the prop model, and the retail ÷ 1.045 fallback into the letter's probability. - Mark legs with no reference `ThinData` with no letter. - Tests: the game-line, prop, ANYTIME_TD, and thin-data cases from Verification.
- [x] Replace the leg and slip Price & Vig math with `evToPriceScore` over per-leg EV against fair references. - Feed `FairRef.Prob` into the copula for `jointFair`, and take the n-th root of the ticket's EV so leg count never moves the letter. - Remove the parlay drag step, the "Compounding N legs" stability deduction, the slip-level chalk drag, and any slip-level longshot cap or nudge driven by leg count alone. - Expose `TicketHoldPct` on slip grades, and render it only in the drawer's Market Reality box as neutral text ("Book's cut on the whole ticket: ~N%"), never on the glance card. - Render the "Not enough data to grade" pill and the slip-level thin message. - Tests: the leg-count-neutral case, the SGP undercut case, and render tests at the GradeView level.
- [x] Docs: rewrite the grading sections of `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` (fair reference order, per-leg price curve, leg-count neutrality, book cut as a fact, thin data). Update `docs/reference/odds-math.md` for the Tier 4 two-way de-vig. Update the `/docs/grading` guide template and `RuleDocs`/rubric output. Change the highlights copy to name fair-price selection.

Phase totals: 3 checkpoints, 24m4s, $—, 42093472 input / 288571 output / 40802591 cache read / 0 cache write tokens

Checkpoints: task-1, task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Why the line is here, unpriced risk, and Hit Chance

Tasks:

- [x] Add `Kind` (explains or unpriced) and `Against` to `OverlayFinding`, following the overlay table. - Only the leg's own player Out/Doubtful/Questionable and `ContextSignal`s flagged `Unpriced` may cap the letter; every other overlay stops changing the score. - Move model-market divergence out of overlays. - Delete the Stability pillar, its chalk penalty, and the CV/skew deductions. Add the display-only Hit Chance meter and the single chalk payout note in Price & Vig. - Tests: the wind-unchanged-score, Questionable, and Out cases.
- [x] Replace Context Radar with "Why the line is here." - `ContextNote` gets `Explains` and `Against` and drops its tags. - Add the glance-card heads-up line, showing the strongest `Against` note even on A grades. - Remove the "Already in the line" Why popover. Update the model card copy. - Tests assert no "Already in the line" or "Likely Priced In" strings remain in templates or output.
- [x] Docs: amend the glossary's **Build grade** term to say it scores price against the fair reference, script fit, and unpriced risk (no priced-in context). Add the **Fair reference** term. Update `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md`, `docs/concepts/docs-hub.md` (bubble anchors), and `docs/concepts/slips.md` for the new sections.

Phase totals: 3 checkpoints, 17m26s, $—, 11739642 input / 86877 output / 11202993 cache read / 0 cache write tokens

Checkpoints: task-4, task-5, task-6 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `Kind` (explains or unpriced) and `Against` to `OverlayFinding`, following the overlay table. - Only the leg's own player Out/Doubtful/Questionable and `ContextSignal`s flagged `Unpriced` may cap the letter; every other overlay stops changing the score. - Move model-market divergence out of overlays. - Delete the Stability pillar, its chalk penalty, and the CV/skew deductions. Add the display-only Hit Chance meter and the single chalk payout note in Price & Vig. - Tests: the wind-unchanged-score, Questionable, and Out cases.

- Added `FindingKind` (`explains`, `unpriced`) and `Against` to `OverlayFinding`, and `Unpriced` to `ContextSignal`, tagging every built-in overlay per the design table.
- Restricted letter caps (`72` for Danger, `84` for Warn) and context score deltas to `unpriced` findings (own player Out/Doubtful/Questionable and `Unpriced` `ContextSignal`s), leaving `explains` overlays score-neutral.
- Removed `modelMarketDivergenceOverlay` from `DefaultContextOverlays` and `overlays.go`.
- Deleted the `Stability & Tail Risk` pillar, its `V2Config` weights, the v2 chalk penalty/pill, and CV/skew deductions; added the display-only `Hit Chance` meter and single chalk payout note (`-300 pays 1.33×`) in `Price & Vig`.
- Added table-driven tests for wind-unchanged-score, Questionable cap (84), Out cap (72), and `Unpriced` vs. explained `ContextSignal`s, and updated `overlays_test.go`, `board`, and `web` tests.

### Task 5: Replace Context Radar with "Why the line is here." - `ContextNote` gets `Explains` and `Against` and drops its tags. - Add the glance-card heads-up line, showing the strongest `Against` note even on A grades. - Remove the "Already in the line" Why popover. Update the model card copy. - Tests assert no "Already in the line" or "Likely Priced In" strings remain in templates or output.

- Replaced `ContextNote.PricedIn` and `Tag` with `Explains` and `Against` in `internal/analyzer/diagnostics.go`, removed `TagAlreadyInLine` and `TagLikelyPricedIn`, and raised the context note cap from 2 to 4 while prioritizing `Against` findings within each severity tier.
- Added `GradeView.HeadsUp` in `internal/web/analyzer.go` and a `data-heads-up` line in `web/templates/partials.html` (`build-grade-l1`) so the strongest `Against` note appears under the grade on the glance card even on A grades.
- Replaced the drawer's `Context Radar` section with `Why the line is here` (showing `Explains` and a `Heads up` badge when `Against` is true) and removed the `already_priced_in` ("Already in the line") Why popover.
- Updated the model card copy in `internal/web/analyzer.go` and `web/templates/analyzer_guide.html` to describe `Why the line is here` and unpriced risk instead of `"Already in the line"`.
- Updated `internal/analyzer/diagnostics_test.go`, `internal/web/analyzer_test.go`, and `internal/web/research_test.go` with wind-unchanged-score `Against` coverage, A-grade `HeadsUp` coverage, and assertions that `"Already in the line"` and `"Likely Priced In"` do not appear in templates or rendered output.

### Task 6: Docs: amend the glossary's **Build grade** term to say it scores price against the fair reference, script fit, and unpriced risk (no priced-in context). Add the **Fair reference** term. Update `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md`, `docs/concepts/docs-hub.md` (bubble anchors), and `docs/concepts/slips.md` for the new sections.

- Amended **Build grade** and added **Fair reference** in `GLOSSARY.md` to reflect price against `FairRef`, script fit, and unpriced risk (no priced-in context).
- Updated `docs/concepts/analyzer.md` for `Kind` (`explains` vs `unpriced`), `Against` / glance-card `Heads up` line, "Why the line is here", display-only `Hit Chance`, single chalk payout note in `Price & Vig`, and the three Layer 3 Why popovers + Model Card.
- Updated `docs/reference/analyzer-rules.md` for the 11-overlay `DefaultContextOverlays` table (with `Kind` and `model_market_divergence` removed), `ContextRadar` ("Why the line is here", capped at 4), `Hit Chance`, and current `EngineV2` pillar rollup weights and caps.
- Updated `docs/concepts/docs-hub.md` (with `/docs/grading` section/bubble anchors and "Why the line is here" framing) and `docs/concepts/slips.md` (drawer and pillar bar descriptions).

### Phase 3: Model lean behind the real-line gate

Tasks:

- [x] Add `ModelLean` to leg grades with the input-adequacy check (stats present, games played ≥ 1, at least 75% of features non-NaN). - Make nfelo a lean for SPREAD and ML under `nfelo:<MARKET>`. - Load the embedded `gates.json` in `internal/modelv2`, checking `ArtifactSHA256`; missing or mismatched means explain-only. - Apply the gated blend with `MaxLeanShift` only for passed markets. - Ship with no passed gates. - Tests: no-gate, matching-gate, and mismatched-hash fixtures; a nil lean for missing stats; a highlights test proving model-favored, worse-than-fair legs never surface.
- [x] Render the Model lean block in the drawer and the glance-card lean line (|model − fair| ≥ 4 points). - Copy: "Our model leans …", labeled "Explain-only until it beats real lines" or with the passed gate's sample note. - Add a CI test enforcing the gate provenance rules (archive source, n ≥ 250, positive skill and ROI, weeks after `CalWeeks`).
- [x] Docs: add the glossary terms **Model lean** and **Real-line gate**. Document the lean, the gate file, and the gate lifecycle in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

Phase totals: 3 checkpoints, 15m25s, $—, 17764950 input / 149655 output / 16679981 cache read / 0 cache write tokens

Checkpoints: task-7, task-8, task-9 Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add `ModelLean` to leg grades with the input-adequacy check (stats present, games played ≥ 1, at least 75% of features non-NaN). - Make nfelo a lean for SPREAD and ML under `nfelo:<MARKET>`. - Load the embedded `gates.json` in `internal/modelv2`, checking `ArtifactSHA256`; missing or mismatched means explain-only. - Apply the gated blend with `MaxLeanShift` only for passed markets. - Ship with no passed gates. - Tests: no-gate, matching-gate, and mismatched-hash fixtures; a nil lean for missing stats; a highlights test proving model-favored, worse-than-fair legs never surface.

- Added `GateFile`, `MarketGate`, `Provenance`, and embedded `internal/modelv2/artifacts/gates.json` loading (with SHA-256 verification against the decompressed `ArtifactBundle` payload, shipping with no passed gates).
- Added `ModelLean` and `LegGrade.Lean` in `internal/analyzer` with the prop input-adequacy check (stats present, `GamesPlayed >= 1`, and at least 75% non-NaN raw features).
- Wired `nfelo` as a `ModelLean` for `SPREAD` and `ML` under `nfelo:<MARKET>` and applied the gated blend bounded by `V2Config.MaxLeanShift` (`0.04`) only when a market's gate passes.
- Added tests for no-gate, matching-gate, and mismatched-hash fixtures in `internal/modelv2` and `internal/analyzer`, nil lean for missing/inadequate stats, and an `internal/board` highlights test proving model-favored, worse-than-fair legs never surface.

### Task 8: Render the Model lean block in the drawer and the glance-card lean line (|model − fair| ≥ 4 points). - Copy: "Our model leans …", labeled "Explain-only until it beats real lines" or with the passed gate's sample note. - Add a CI test enforcing the gate provenance rules (archive source, n ≥ 250, positive skill and ROI, weeks after `CalWeeks`).

- Added `Side` and `OppositeSide` labels to `analyzer.ModelLean` in `internal/analyzer/grade.go` and populated them in `internal/analyzer/grade_v2.go`.
- Added `ModelLeanView` and `buildModelLeanView` in `internal/web/analyzer.go` formatting `"Our model leans <Side>: <X>% vs. market <Y>%."`, defaulting the gate label to `"Explain-only until it beats real lines"`, and setting `ShowOnGlance` when `|model - fair| >= 4` percentage points.
- Rendered the Model lean block in the drawer (`data-model-lean`) and the glance-card lean line (`data-model-lean-glance`) in `web/templates/partials.html`, with rendering tests in `internal/web/analyzer_test.go`.
- Added `modelv2.ValidateGateProvenance` and `modelv2.ValidateMarketGateProvenance` in `internal/modelv2/gates.go` along with CI tests (`TestEmbeddedGates_ProvenanceRules`, `TestValidateGateProvenance`) in `internal/modelv2/gates_test.go` enforcing archive source, `n >= 250`, positive `LogLossSkill` and `FlatROI`, and evaluation weeks strictly after `CalWeeks`.

### Task 9: Docs: add the glossary terms **Model lean** and **Real-line gate**. Document the lean, the gate file, and the gate lifecycle in `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md`.

- Added **Model lean** and **Real-line gate** to [GLOSSARY.md](../../../../GLOSSARY.md).
- Documented the model lean, `internal/modelv2/artifacts/gates.json`, and the gate lifecycle (including the `stateDiagram-v2` lifecycle) in [docs/concepts/analyzer.md](../../../../docs/concepts/analyzer.md).
- Documented input adequacy, `ModelLean`, `GateFile`/`MarketGate`/`Provenance` schema, gated `MaxLeanShift` blending, UI rendering rules, and CI provenance validation in [docs/reference/analyzer-rules.md](../../../../docs/reference/analyzer-rules.md).
- Verified `good-vibes docs lint` passes with 0 errors.

### Phase 4: Real-line export and gate writer in the eval suite

Tasks:

- [x] Add `cmd/eval --export-lines <path>`. - Market-mode replay emits per-book JSONL rows: price, opposite price at the same line, `FairRef`, graded result, `fetched_at` before kickoff, and archive key and hash. - Report joined and dropped counts. - Tests use a fixture archive, including a post-kickoff snapshot that must be ignored.
- [x] Add `cmd/eval --write-gates <path>`. - Run the gated-blend engine variant over weeks strictly after the artifact's `CalWeeks` and write per-market `MarketGate` entries with provenance and the artifact hash. - Refuse overlapping or empty week ranges. - Add provenance (data source, samples, weeks, books) to every `SuiteReport` section and show it in Grading Results. - Tests: overlap refusal, the under-250 result, and report provenance rendering.
- [x] Docs: update `docs/guides/local-dev.md` (offline grading evals) with the export → train → gate workflow and `mise run eval-prod` flags. Update the evals ADR-linked concept text in `docs/concepts/analyzer.md`.

Phase totals: 3 checkpoints, 15m18s, $—, 27251112 input / 158948 output / 26245492 cache read / 0 cache write tokens

Checkpoints: task-10, task-11, task-12 Review fixes: 0 Integration checks: 0

#### Done

### Task 10: Add `cmd/eval --export-lines <path>`. - Market-mode replay emits per-book JSONL rows: price, opposite price at the same line, `FairRef`, graded result, `fetched_at` before kickoff, and archive key and hash. - Report joined and dropped counts. - Tests use a fixture archive, including a post-kickoff snapshot that must be ignored.

- Added `analyzer.ResolveFairRef` and JSON tags on `analyzer.FairRef` (`internal/analyzer/grade.go`, `internal/analyzer/grade_v2.go`).
- Extended pre-kickoff archive odds loading in `internal/eval/replay.go` to retain `archive_key`, `archive_hash`, `fetched_at`, and resolved `playerID` (`espn_id`) without duplicating snapshot loading.
- Added `eval.ExportMarketLines`, `eval.ExportedLine`, and `eval.ExportLinesSummary` in `internal/eval/export.go` to emit per-book JSONL rows with `price`, `opposite_price` at the same line, `fair_ref`, graded `result` (`hit`/`miss`/`push` + `push` flag), pre-kickoff `fetched_at`, archive provenance, and joined/dropped counts.
- Added `cmd/eval --export-lines <path>` in `cmd/eval/main.go` (requiring `--db` and `--mode market`) with atomic file output and joined/dropped summary reporting.
- Added fixture-archive tests in `internal/eval/export_test.go` and CLI tests in `cmd/eval/main_test.go` verifying post-kickoff snapshots are ignored.

### Task 11: Add `cmd/eval --write-gates <path>`. - Run the gated-blend engine variant over weeks strictly after the artifact's `CalWeeks` and write per-market `MarketGate` entries with provenance and the artifact hash. - Refuse overlapping or empty week ranges. - Add provenance (data source, samples, weeks, books) to every `SuiteReport` section and show it in Grading Results. - Tests: overlap refusal, the under-250 result, and report provenance rendering.

- Added `ArtifactBundle.CalWeeks`, `DistModelArtifact.Provenance`, `MarketCalWeeks`, `AllCalWeeks`, `FormatGateWeek`, and `ValidateEvalWeeksAfterCalWeeks` in `internal/modelv2/artifact.go` and `internal/modelv2/gates.go`.
- Added `eval.EvaluateGates` in `internal/eval/gates.go` and `cmd/eval --write-gates <path>` in `cmd/eval/main.go`, running the gated-blend `EngineV2` variant over weeks strictly after the artifact's `CalWeeks`, refusing empty or overlapping week ranges, and writing `gates.json` with per-market `MarketGate` entries, provenance, and `ArtifactSHA256`.
- Added `DataSource` and `Books` tracking to `eval.ReplayDataset` (`internal/eval/types.go`, `internal/eval/replay.go`) and `Provenance` to `SuiteReport`, `Report`, `CalibrationMetrics`, `MarketExplanationMetrics`, `MarketBeatingMetrics`, and `DiffReport` (`internal/eval/metrics.go`).
- Rendered provenance in `cmd/eval` text/markdown outputs (`cmd/eval/main.go`) and across Grading Results sections (`internal/web/eval_results.go`, `web/templates/analyzer_results.html`).
- Added tests for overlap/empty-range refusal, under-250 `Passed=false` gate output, `SuiteReport` provenance, and Grading Results provenance rendering (`internal/eval/gates_test.go`, `cmd/eval/main_test.go`, `internal/web/eval_results_test.go`).

### Task 12: Docs: update `docs/guides/local-dev.md` (offline grading evals) with the export → train → gate workflow and `mise run eval-prod` flags. Update the evals ADR-linked concept text in `docs/concepts/analyzer.md`.

- Updated `docs/guides/local-dev.md` under Offline grading evals with `mise run eval-prod` flags (`--mode`, `--season`, `--from-week`, `--to-week`, `--format`, `--export-lines`, `--write-gates`) and the export → train → gate workflow while keeping the guide within its line budget.
- Updated the `Offline evals and engine comparison` section of `docs/concepts/analyzer.md` to document suite provenance in Grading Results (`/docs/evals`), `--export-lines`, and `--write-gates` over weeks strictly after `CalWeeks`.
- Verified `good-vibes docs lint` passes with `0 error(s)` and refreshed `docs/llms.txt` via `good-vibes docs index`.

### Phase 5: Train and validate on real lines only

Tasks:

- [x] Delete the synthetic market grid from `ml/train.py`. - Add `--real-lines` to `ml/export.py`: join by `espn_id`/season/week, tune the blend weight (range [0, 1]) and calibrator on the first 60% of real weeks, and validate on the last 40%. - Record per-market `provenance`, `cal_weeks`, and `real_line_status`; use identity calibrators for insufficient markets. - Restrict the model-vs-market gates to sufficient markets. Add the outcome-fit gate against a naive EWMA-centered distribution. - Tests: fixture real lines, the no-real-lines path, and an assertion that no synthetic `p_market` path exists.
- [x] Extend the artifact schema in `internal/modelv2` and `ml/export.py` for per-market provenance and `cal_weeks`. - Evaluate the copula SGP check on real same-game pairs when there are at least 100. - Add a provenance column to `ml/reports/latest.md`. Regenerate parity vectors. - Regenerate the artifact when the nflverse cache is available; otherwise leave the artifact and note it in the handoff, since an unregenerated artifact is still explain-only.
- [x] Docs: update `docs/concepts/analyzer.md` (distributional models, market blending) and `docs/reference/analyzer-rules.md` (model families) to describe real-line calibration and the insufficient state.

Phase totals: 3 checkpoints, 17m48s, $—, 25745261 input / 221776 output / 24713452 cache read / 0 cache write tokens

Checkpoints: task-13, task-14, task-15 Review fixes: 0 Integration checks: 0

#### Done

### Task 13: Delete the synthetic market grid from `ml/train.py`. - Add `--real-lines` to `ml/export.py`: join by `espn_id`/season/week, tune the blend weight (range [0, 1]) and calibrator on the first 60% of real weeks, and validate on the last 40%. - Record per-market `provenance`, `cal_weeks`, and `real_line_status`; use identity calibrators for insufficient markets. - Restrict the model-vs-market gates to sufficient markets. Add the outcome-fit gate against a naive EWMA-centered distribution. - Tests: fixture real lines, the no-real-lines path, and an assertion that no synthetic `p_market` path exists.

The worker wrote no notes.

### Task 14: Extend the artifact schema in `internal/modelv2` and `ml/export.py` for per-market provenance and `cal_weeks`. - Evaluate the copula SGP check on real same-game pairs when there are at least 100. - Add a provenance column to `ml/reports/latest.md`. Regenerate parity vectors. - Regenerate the artifact when the nflverse cache is available; otherwise leave the artifact and note it in the handoff, since an unregenerated artifact is still explain-only.

- Extended `internal/modelv2.DistModelArtifact` (`RealLineStatus`), `ValidationSummary` (`OutcomeFitNLL`, `NaiveEWMANLL`, `SufficientMarkets`, `SGPCount`, `SGPStatus`, `ClasswiseECE`, `StabilityMAE`), and `Validate()` to enforce per-market `provenance` and `cal_weeks` rules.
- Extended `ml/export.py` (`build_artifact_bundle_dict` and `validate_artifact_bundle_dict`) to export and validate the new validation summary fields, `cal_weeks`, `real_line_status`, and archive provenance.
- Added unit tests for `evaluate_real_sgp_log_loss` (`< 100` vs `>= 100` pairs) in `ml/tests/test_copula.py`, and provenance guard tests in `internal/modelv2/artifact_test.go` and `internal/modelv2/gates_test.go`.
- Updated `internal/modelv2/parity_test.go` (`TestEmbeddedTrainedArtifactAndValidationGates`) to gate market-comparison assertions on `SufficientMarkets` and `SGPStatus == "sufficient"` while always checking the outcome-fit NLL gate.
- Regenerated `internal/modelv2/artifacts/v2.json.gz`, `internal/modelv2/testdata/parity_vectors.json`, and `ml/reports/latest.md` (with the Provenance column) from the local nflverse cache, and updated `internal/modelv2/artifacts/gates.json` to the new artifact SHA-256 (empty `markets`, explain-only).

### Task 15: Docs: update `docs/concepts/analyzer.md` (distributional models, market blending) and `docs/reference/analyzer-rules.md` (model families) to describe real-line calibration and the insufficient state.

- Updated `docs/concepts/analyzer.md` under distributional prop models, real-line calibration, and copula script scoring to describe `--real-lines` chronological 60/40 calibration/validation, the `insufficient` state, outcome-fit NLL checks, and the 100-pair copula SGP threshold.
- Updated `docs/reference/analyzer-rules.md` under `Prop Distributions, Shrinkage, and Calibration` with the `DistModelArtifact` / `ArtifactBundle` provenance fields, sample thresholds (`>= 2` weeks, `>= 40` calibration rows, `>= 250` validation rows, `>= 100` SGP pairs), and identity calibrator / skipped-gate behavior when `insufficient`.
- Verified `good-vibes docs lint` passes with 0 errors and no warnings on the edited files.

### Phase 6: Post-game honesty and line movement

Tasks:

- [x] Soften the `ClassifyProcessOutcome` summaries per the design table across slips, `/record`, and member history. - Add the per-leg line-move metric to slips-mode evals by grade band, shown in Grading Results with provenance. - Tests: record render strings and line-move math (same book vs. consensus fallback, mismatched line skipped).
- [x] Docs: amend the glossary's **Process vs. Outcome** definition to describe price-based process (no claims of flagged traps). Update `docs/concepts/record-book.md` and the Grading Results section of `docs/concepts/analyzer.md`.

Phase totals: 3 checkpoints, 28m10s, $—, 32245246 input / 225651 output / 30691090 cache read / 0 cache write tokens

Checkpoints: task-16, task-17, final Review fixes: 0 Integration checks: 0

#### Done

### Task 16: Soften the `ClassifyProcessOutcome` summaries per the design table across slips, `/record`, and member history. - Add the per-leg line-move metric to slips-mode evals by grade band, shown in Grading Results with provenance. - Tests: record render strings and line-move math (same book vs. consensus fallback, mismatched line skipped).

- Softened `ClassifyProcessOutcome` summaries in `internal/analyzer/diagnostics.go` per the design table across settled slips, `/record`, and `/record/members/{id}` (`internal/analyzer/diagnostics_test.go`, `internal/web/record_test.go`).
- Added per-leg line-move computation (`LineMove` on `eval.ReplayedLeg`) in slips-mode replay (`internal/eval/replay.go`, `internal/eval/types.go`), matching the leg's book from the archived snapshot at `legs.created_at` when unique or falling back to pre-kickoff consensus at the exact same line, and skipping mismatched lines.
- Aggregated `LineMoveCount` and `AvgLineMove` per grade band on `eval.BandStats` (`internal/eval/metrics.go`) and surfaced the `Line Move` column in Grading Results (`internal/web/eval_results.go`, `web/templates/analyzer_results.html`) with section provenance and in `cmd/eval` band tables (`cmd/eval/main.go`).
- Added unit and integration tests for line-move math (`internal/eval/linemove_test.go`, `internal/eval/replay_test.go`) and Grading Results slips/market rendering (`internal/web/eval_results_test.go`).

### Task 17: Docs: amend the glossary's **Process vs. Outcome** definition to describe price-based process (no claims of flagged traps). Update `docs/concepts/record-book.md` and the Grading Results section of `docs/concepts/analyzer.md`.

- Amended the **Process vs. Outcome** definition in `GLOSSARY.md` to describe price-based pre-kickoff process (fair-priced `A`–`B` vs. steep-priced `C`–`F`) without claims of flagged traps.
- Updated `docs/concepts/record-book.md` to list the softened price-based Process vs. Outcome summaries under Graded slips.
- Updated the Post-game Process vs. Outcome and Offline evals / Grading Results sections of `docs/concepts/analyzer.md` to document the softened Process vs. Outcome copy and the slips-mode per-leg Line Move metric in Grading Results (`/docs/evals`) and `cmd/eval` band tables.
- Verified with `good-vibes docs lint` (0 errors).

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
