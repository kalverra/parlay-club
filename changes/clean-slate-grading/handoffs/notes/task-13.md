## Done

- Deleted `EngineV2`, `EngineV1`, `GradingEngine`, `rubric`, fit, roles, reach, on pace, diagnostics, overlays, `ContextSignal`, model lean, price efficiency, breakdown, the old warning rules (including `hook` and `chalk`), and their tests.
- Kept the shared market seams: `ResolveFairRef` and its tiers now live in `fair_ref.go` without the model or game-line-shift paths, and `ProcessOutcome`/`ClassifyProcessResult` moved to `process.go`.
- Removed `internal/modelv2` and `ml/`, the `train-v2` mise task, the model `.gitattributes` lines, and the `ml` ignore entries.
- Stripped `Game.MarketScript`, `Game.HomeRoleDefense`/`AwayRoleDefense`, `Game.ContextSignals`, and `PlayerStats.Role`/`EWMA`/`ContextSignals`; replay and the signal loaders now fill only `Kickoff`, `Quotes`, `Sharp`, `SharpByLine`, injuries, position, games, and usage.
- Rebuilt `/docs/grading` from `analyzer.Catalog()` with the new anchors, deleted the dead `build-grade-l1`/`grade-breakdown` templates, and retargeted the docs-hub grading links.

## Deviations

- The task deletes the rubric and warning docs, so the `/docs/grading` handler could not stay on `GradeRubric()`/`RuleDocs()`. I rebuilt it from `Catalog()` in this task rather than leaving a broken route for the next task. Task 14 can still finish the guide copy and the help-bubble sweep.
- The docs hub grading section and its high-uncertainty FAQ described the four pillars and Reach. They now describe Hit chance, Value grade, Parlay grade, pacing, and the linter so its links resolve.
- Deleted the `Train the v2 grading model` section and the matching front-matter bits from `docs/guides/local-dev.md`, since `ml/` and `train-v2` no longer exist. No other doc prose was rewritten; `analyzer-rules.md` is still over budget for the docs phase.

## Open issues

- `internal/replay` still loads nflverse team/player data and nfelo for its coverage counts and player positions. None of it feeds `ReviewSlip`; Phase 6 can trim nfelo and a later cleanup can trim usage.
- `docs/reference/analyzer-rules.md` still names the deleted `diagnostics.go`, `internal/modelv2`, and gates file, and remains at 601 lines. The docs task owns that rewrite.
- `legModel` and the nfelo chip remain on the slip until Phase 6, as the design intends.

## Next-phase notes

- The guide template (`web/templates/analyzer_guide.html`) and `AnalyzerGuidePage` are catalog-driven now: section anchors are `#hit-chance`, `#value-grade`, `#parlay-grade`, `#sweat-pacing`, lint rows are `#lint-<code>`, and the pick-badge anchor stays `#suggestions`.
- `internal/web/analyzer.go` now holds only the guide, Process vs. Outcome, `gradeClass`, the nfelo chip, `safeReturnPath`, and `formatImpliedHuman`. The old `GradeView`, pillars, factors, reach, on-pace, signal-pill, and model-lean views are gone.
- `analyzer.Catalog()` is the single source for guide rows; adding a lint or explanation code without a catalog entry will leave it out of the guide.
- `PlayerEWMAUsage` and `PlayerRoleProfile` stay because research's opponent-depth comparison uses them; only the grading readers were removed.

## Commit

Delete the old grading engine and model

The new Hit chance, Value grade, Parlay grade, pacing, and construction linter no longer share types or copy with the retired engines. Removing the engines, the prop model, and their training workspace leaves one grading path and no dead readers.
