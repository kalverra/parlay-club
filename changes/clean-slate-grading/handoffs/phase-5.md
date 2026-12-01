# Phase 5: Phase 5: Delete the old engine and the model

## Done

### Task 13: Delete `EngineV2`, `EngineV1`, `GradingEngine`, rubric, fit, roles, reach, on pace, diagnostics, overlays, `ContextSignal`, model lean, and every context warning (including `hook` and `chalk`), plus `internal/modelv2`, `ml/`, and the `train-v2` mise task; strip grading-only fields from `Game` and `PlayerStats` while keeping the research loaders.

- Deleted `EngineV2`, `EngineV1`, `GradingEngine`, `rubric`, fit, roles, reach, on pace, diagnostics, overlays, `ContextSignal`, model lean, price efficiency, breakdown, the old warning rules (including `hook` and `chalk`), and their tests.
- Kept the shared market seams: `ResolveFairRef` and its tiers now live in `fair_ref.go` without the model or game-line-shift paths, and `ProcessOutcome`/`ClassifyProcessResult` moved to `process.go`.
- Removed `internal/modelv2` and `ml/`, the `train-v2` mise task, the model `.gitattributes` lines, and the `ml` ignore entries.
- Stripped `Game.MarketScript`, `Game.HomeRoleDefense`/`AwayRoleDefense`, `Game.ContextSignals`, and `PlayerStats.Role`/`EWMA`/`ContextSignals`; replay and the signal loaders now fill only `Kickoff`, `Quotes`, `Sharp`, `SharpByLine`, injuries, position, games, and usage.
- Rebuilt `/docs/grading` from `analyzer.Catalog()` with the new anchors, deleted the dead `build-grade-l1`/`grade-breakdown` templates, and retargeted the docs-hub grading links.

### Task 14: Rebuild `/docs/grading` from `analyzer.Catalog()` with the new anchors, and repoint every help bubble, with docs handler tests.

- Added `?` help bubbles to the Hit chance and Value receipts (`#hit-chance`, `#value-grade`), the Parlay receipt (`#parlay-grade`), the pacing line (`#sweat-pacing`), and every construction banner (`#lint-<code>`).
- Added a `/docs/grading` handler test that walks `analyzer.Catalog()` and checks every entry's anchor, label, rule, and points, plus unique IDs, resolving in-page links, the docs tab state, and the back link.
- Kept the older `/analyzer/guide` bookmark covered by a route test over the four section anchors.
- Extended the help-bubble test to require the four new guide anchors and a lint anchor, and restored the pick-tray screen to its sweep.
- Updated `docs/concepts/docs-hub.md` and the guide section of `docs/reference/routes.md` so the documented bubble targets and catalog-driven page match the code.

### Task 15: Docs: rewrite `docs/reference/analyzer-rules.md` and trim `docs/reference/odds-math.md` to the math still used; in `GLOSSARY.md` remove Build grade, Grade breakdown, Price efficiency, Reach, On pace, Leg fit, Leg role, Model lean, and Real-line gate, and redefine Fair reference without the one-way letter cap; in `ARCHITECTURE.md` add a "Grading and review" cross-cutting section showing odds math, the three outputs, and the linter, with no model module.

- Rewrote `docs/reference/analyzer-rules.md` from 609 lines to 258 around the live review: hit chance, the Value grade and its hold baselines, the Parlay grade, sweat pacing, all 14 construction-lint codes, fair-reference resolution, and Process vs. Outcome.
- Trimmed `docs/reference/odds-math.md` to the math the app still calls: dropped the estimated same-game payout, price edge and fair EV, Shin de-vigging, and `FormatImpliedReality`, and repointed the implied-chance and "where it shows up" copy at the current surfaces.
- Removed Build grade, Grade breakdown, Price efficiency, Reach, On pace, Leg fit, Leg role, Model lean, and Real-line gate from `GLOSSARY.md`, and redefined Fair reference to say the one-way estimate is not capped and that no reference falls back to the price's implied chance.
- Added a "Grading and review" cross-cutting section to `ARCHITECTURE.md` showing odds math feeding Hit chance, Value grade, and Parlay grade, with the linter, pacing, the Record Book replay, and an explicit no-model note.
- Fixed the stale `analyzer.ScoreLeg` and "signal pill" lines in `docs/reference/routes.md` and the analyzer-rules link text in `docs/concepts/analyzer.md`, then ran `good-vibes docs lint` and `good-vibes docs index`.

## Deviations

### Task 13

- The task deletes the rubric and warning docs, so the `/docs/grading` handler could not stay on `GradeRubric()`/`RuleDocs()`. I rebuilt it from `Catalog()` in this task rather than leaving a broken route for the next task. Task 14 can still finish the guide copy and the help-bubble sweep.
- The docs hub grading section and its high-uncertainty FAQ described the four pillars and Reach. They now describe Hit chance, Value grade, Parlay grade, pacing, and the linter so its links resolve.
- Deleted the `Train the v2 grading model` section and the matching front-matter bits from `docs/guides/local-dev.md`, since `ml/` and `train-v2` no longer exist. No other doc prose was rewritten; `analyzer-rules.md` is still over budget for the docs phase.

### Task 14

- Task 13 had already rebuilt `/docs/grading` from `Catalog()`, so this task finished the guide copy, the bubble sweep, and the handler tests instead of rebuilding the page again. The "three outputs" heading counted four cards, so it now reads "The grades and pacing".
- The new bubbles sit inside receipts and banners, never in a `<summary>`, to keep the pills tappable at phone width. They use static `/docs/grading#...` links because the shared receipt partial has no slip path; `docs-hub.md` now says only bubbles that know the screen append `?from=`.

### Task 15

- `docs/reference/routes.md` and `docs/concepts/analyzer.md` were outside the named file list, but both still named deleted code (`ScoreLeg`) or described the old warning families. Leaving them would have shipped docs that contradict the new reference.
- The task said trim to "the math still used," so the odds doc dropped `PriceEdge`, `FairEV`, `DevigTwoWayShin`, and `FormatImpliedReality`. Those helpers still exist in `internal/parlay` with tests, but no app code calls them; a later cleanup can delete the functions or the docs can gain them back.
- `GLOSSARY.md` keeps the Correlation tax term even though the grade no longer computes `CorrTaxPct`. It describes a real book behavior and the task did not name it for removal.

## Open issues

### Task 13

- `internal/replay` still loads nflverse team/player data and nfelo for its coverage counts and player positions. None of it feeds `ReviewSlip`; Phase 6 can trim nfelo and a later cleanup can trim usage.
- `docs/reference/analyzer-rules.md` still names the deleted `diagnostics.go`, `internal/modelv2`, and gates file, and remains at 601 lines. The docs task owns that rewrite.
- `legModel` and the nfelo chip remain on the slip until Phase 6, as the design intends.

### Task 14

- The nfelo chip still carries a `#term-nfelo` bubble until Phase 6 removes the chip and the glossary term.
- `docs/reference/analyzer-rules.md` still errors in `good-vibes docs lint` at 601 lines and still names `diagnostics.go`, `internal/modelv2`, and its gates file; the next docs task owns that rewrite.
- The 375 px sandbox pass for the new receipt bubbles has not run in this worktree.

### Task 15

- `docs/reference/odds-math.md` no longer documents `PriceEdge`, `FairEV`, `DevigTwoWayShin`, or `FormatImpliedReality`; those exported helpers are now undocumented while still compiled.
- `ARCHITECTURE.md` still has its older placeholder Overview, Code map, and Invariants diagrams from before this change. This task only added the grading concern.
- The 375 px sandbox pass was not part of this docs-only task and has not run.

## Next-phase notes

### Task 13

- The guide template (`web/templates/analyzer_guide.html`) and `AnalyzerGuidePage` are catalog-driven now: section anchors are `#hit-chance`, `#value-grade`, `#parlay-grade`, `#sweat-pacing`, lint rows are `#lint-<code>`, and the pick-badge anchor stays `#suggestions`.
- `internal/web/analyzer.go` now holds only the guide, Process vs. Outcome, `gradeClass`, the nfelo chip, `safeReturnPath`, and `formatImpliedHuman`. The old `GradeView`, pillars, factors, reach, on-pace, signal-pill, and model-lean views are gone.
- `analyzer.Catalog()` is the single source for guide rows; adding a lint or explanation code without a catalog entry will leave it out of the guide.
- `PlayerEWMAUsage` and `PlayerRoleProfile` stay because research's opponent-depth comparison uses them; only the grading readers were removed.

### Task 14

- `analyzer.Catalog()` drives the guide rows and the handler test now walks the same slice, so a new scoring or lint code gets test coverage as soon as it gets a catalog entry.
- Task 15 should rewrite `docs/reference/analyzer-rules.md` to the new outputs and linter, trim `docs/reference/odds-math.md`, and fix the glossary and architecture terms. The guide section of `routes.md` and the docs-hub bubble table are already current.
- The bubble test targets stayed at `#hit-chance`, `#value-grade`, `#parlay-grade`, `#sweat-pacing`, and any `lint-` anchor; keep those anchors if the guide template changes.

### Task 15

- Phase 6 still owns the nfelo chip, the in-app `#term-nfelo` glossary entry, and the nfelo references in `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and `docs/reference/sandbox-replay.md`. The root `GLOSSARY.md` has no nfelo term, so it needs no Phase 6 edit.
- `good-vibes docs index` regenerated `docs/llms.txt` and the area files; the analyzer and odds-math summaries now match the rewritten docs.
- If a later task deletes the unused parlay helpers, add a line back to the odds-math API table only for the functions that remain.

## Files touched

- `.dockerignore`
- `.gitattributes`
- `.gitignore`
- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/docs-hub.md`
- `docs/guides/local-dev.md`
- `docs/llms.txt`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `docs/reference/routes.md`
- `internal/analyzer/analyzer.go`
- `internal/analyzer/analyzer_test.go`
- `internal/analyzer/breakdown.go`
- `internal/analyzer/breakdown_test.go`
- `internal/analyzer/combo_rules.go`
- `internal/analyzer/combo_rules_test.go`
- `internal/analyzer/diagnostics.go`
- `internal/analyzer/diagnostics_test.go`
- `internal/analyzer/docs.go`
- `internal/analyzer/fair_ref.go`
- `internal/analyzer/fair_ref_test.go`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_fit.go`
- `internal/analyzer/grade_v2_fit_test.go`
- `internal/analyzer/grade_v2_norace_test.go`
- `internal/analyzer/grade_v2_price_test.go`
- `internal/analyzer/grade_v2_race_test.go`
- `internal/analyzer/grade_v2_test.go`
- `internal/analyzer/lint_copy_test.go`
- `internal/analyzer/model_lean_test.go`
- `internal/analyzer/nflverse_grade_test.go`
- `internal/analyzer/on_pace.go`
- `internal/analyzer/on_pace_test.go`
- `internal/analyzer/overlays.go`
- `internal/analyzer/overlays_test.go`
- `internal/analyzer/price_efficiency.go`
- `internal/analyzer/price_efficiency_math_test.go`
- `internal/analyzer/price_efficiency_test.go`
- `internal/analyzer/process.go`
- `internal/analyzer/reach.go`
- `internal/analyzer/reach_descriptor_test.go`
- `internal/analyzer/reach_score_test.go`
- `internal/analyzer/reach_test.go`
- `internal/analyzer/rubric.go`
- `internal/analyzer/rubric_test.go`
- `internal/analyzer/rules.go`
- `internal/analyzer/signals.go`
- `internal/analyzer/signals_test.go`
- `internal/analyzer/tone_guard_test.go`
- `internal/board/explorer_test.go`
- `internal/modelv2/artifact.go`
- `internal/modelv2/artifact_test.go`
- `internal/modelv2/artifacts/gates.json`
- `internal/modelv2/artifacts/v2.json.gz`
- `internal/modelv2/calibrator.go`
- `internal/modelv2/calibrator_test.go`
- `internal/modelv2/copula.go`
- `internal/modelv2/copula_internal_test.go`
- `internal/modelv2/copula_test.go`
- `internal/modelv2/dist.go`
- `internal/modelv2/dist_test.go`
- `internal/modelv2/gates.go`
- `internal/modelv2/gates_test.go`
- `internal/modelv2/gbdt.go`
- `internal/modelv2/gbdt_test.go`
- `internal/modelv2/parity_test.go`
- `internal/modelv2/shrink.go`
- `internal/modelv2/shrink_test.go`
- `internal/modelv2/testdata/parity_vectors.json`
- `internal/replay/replay.go`
- `internal/replay/replay_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/docs.go`
- `internal/web/docs_handlers_test.go`
- `internal/web/help_bubble_test.go`
- `internal/web/routes.go`
- `mise.toml`
- `ml/.python-version`
- `ml/__init__.py`
- `ml/copula.py`
- `ml/data.py`
- `ml/distributions.py`
- `ml/export.py`
- `ml/features.py`
- `ml/pyproject.toml`
- `ml/reports/latest.md`
- `ml/tests/conftest.py`
- `ml/tests/test_copula.py`
- `ml/tests/test_distributions.py`
- `ml/tests/test_features.py`
- `ml/tests/test_leakage.py`
- `ml/tests/test_pipeline_stability.py`
- `ml/train.py`
- `ml/uv.lock`
- `web/static/app.css`
- `web/templates/analyzer_guide.html`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-13, task-14, task-15
- Verify: verify passed: test 400ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
