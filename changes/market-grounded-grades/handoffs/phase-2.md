# Phase 2: Phase 2: Why the line is here, unpriced risk, and Hit Chance

## Done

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

## Deviations

### Task 4

Kept `PillarContextTraps` in `LegGrade.Pillars` and `SlipGrade.Pillars` alongside `PillarHitChance` (with `explains` findings emitting `ScoreDelta = 0`) until the remaining Phase 2 tasks replace `Context & Traps` and the weighted rollup with the score-plus-explained-factors drawer.

## Open issues

### Task 4

- `EngineV2` still uses `rollupLegScore` over `Price & Vig`, `Script Fit`, and `Context & Traps` (reweighted after removing Stability) until the remaining Phase 2 tasks replace the weighted rollup with `evToPriceScore` + explained factors.
- `ContextNote` still uses `Tag` / `PricedIn` until the "Why the line is here" task updates `diagnostics.go` and the drawer templates.

### Task 5

- `EngineV2` still uses the weighted pillar rollup (`Price & Vig`, `Script Fit`, `Context & Traps`) until the remaining Phase 2 task replaces it with `evToPriceScore` plus explained factors.
- Living docs under `docs/` (`docs/reference/analyzer-rules.md`, `docs/concepts/analyzer.md`, `docs/concepts/docs-hub.md`) still mention `Context Radar` / `Already in the line` and will need updating when docs are refreshed for Phase 2.

### Task 6

- `EngineV2` still uses `Context & Traps` and the weighted pillar rollup (`65%/35%`, `55%/15%/30%`, `50%/30%/20%`) until the Phase 2/3 tasks replace the weighted rollup with `evToPriceScore` plus explained factors and gated model leans; `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` document the current worktree behavior.

## Next-phase notes

### Task 4

- `OverlayFinding.Kind` (`FindingKindExplains` / `FindingKindUnpriced`) and `OverlayFinding.Against` are populated on all overlay findings and ready for `ContextNote` / "Why the line is here" rendering.
- `PillarHitChance` is already in `Pillars` as a neutral, display-only meter; removing `PillarContextTraps` from `Pillars` will leave the three final display meters (`Price & Vig`, `Script Fit`, `Hit Chance`).

### Task 5

- `BuildDiagnostics.ContextRadar` and `GradeView.ContextRadar` retain their Go field names while holding up to 4 `ContextNote` / `ContextNoteView` items with `Label`, `Explains`, and `Against`.
- `GradeView.HeadsUp` is populated from the first `Against` note in `ContextRadar` and renders on all graded glance cards (including `Compact` leg cards and A grades).

### Task 6

- When gated model leans (`ModelLean`, `gates.json`) and score-plus-explained-factors replace the weighted rollup, update `docs/concepts/analyzer.md`, `docs/reference/analyzer-rules.md`, and `web/templates/analyzer_guide.html` together.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/docs-hub.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `internal/analyzer/diagnostics.go`
- `internal/analyzer/diagnostics_test.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_test.go`
- `internal/analyzer/overlays.go`
- `internal/analyzer/overlays_test.go`
- `internal/board/explorer_test.go`
- `internal/board/highlights_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/research_test.go`
- `web/templates/analyzer_guide.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5, task-6
- Verify: verify passed: test 11.6s; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
