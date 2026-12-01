## Done

- Rewrote `docs/reference/analyzer-rules.md` from 609 lines to 258 around the live review: hit chance, the Value grade and its hold baselines, the Parlay grade, sweat pacing, all 14 construction-lint codes, fair-reference resolution, and Process vs. Outcome.
- Trimmed `docs/reference/odds-math.md` to the math the app still calls: dropped the estimated same-game payout, price edge and fair EV, Shin de-vigging, and `FormatImpliedReality`, and repointed the implied-chance and "where it shows up" copy at the current surfaces.
- Removed Build grade, Grade breakdown, Price efficiency, Reach, On pace, Leg fit, Leg role, Model lean, and Real-line gate from `GLOSSARY.md`, and redefined Fair reference to say the one-way estimate is not capped and that no reference falls back to the price's implied chance.
- Added a "Grading and review" cross-cutting section to `ARCHITECTURE.md` showing odds math feeding Hit chance, Value grade, and Parlay grade, with the linter, pacing, the Record Book replay, and an explicit no-model note.
- Fixed the stale `analyzer.ScoreLeg` and "signal pill" lines in `docs/reference/routes.md` and the analyzer-rules link text in `docs/concepts/analyzer.md`, then ran `good-vibes docs lint` and `good-vibes docs index`.

## Deviations

- `docs/reference/routes.md` and `docs/concepts/analyzer.md` were outside the named file list, but both still named deleted code (`ScoreLeg`) or described the old warning families. Leaving them would have shipped docs that contradict the new reference.
- The task said trim to "the math still used," so the odds doc dropped `PriceEdge`, `FairEV`, `DevigTwoWayShin`, and `FormatImpliedReality`. Those helpers still exist in `internal/parlay` with tests, but no app code calls them; a later cleanup can delete the functions or the docs can gain them back.
- `GLOSSARY.md` keeps the Correlation tax term even though the grade no longer computes `CorrTaxPct`. It describes a real book behavior and the task did not name it for removal.

## Open issues

- `docs/reference/odds-math.md` no longer documents `PriceEdge`, `FairEV`, `DevigTwoWayShin`, or `FormatImpliedReality`; those exported helpers are now undocumented while still compiled.
- `ARCHITECTURE.md` still has its older placeholder Overview, Code map, and Invariants diagrams from before this change. This task only added the grading concern.
- The 375 px sandbox pass was not part of this docs-only task and has not run.

## Next-phase notes

- Phase 6 still owns the nfelo chip, the in-app `#term-nfelo` glossary entry, and the nfelo references in `docs/reference/data-sources.md`, `docs/concepts/data-refresh.md`, `docs/reference/schema.md`, and `docs/reference/sandbox-replay.md`. The root `GLOSSARY.md` has no nfelo term, so it needs no Phase 6 edit.
- `good-vibes docs index` regenerated `docs/llms.txt` and the area files; the analyzer and odds-math summaries now match the rewritten docs.
- If a later task deletes the unused parlay helpers, add a line back to the odds-math API table only for the functions that remain.

## Commit

Rewrite the analyzer rules for the new review

The old reference described a deleted engine, model artifact, copula, and rubric, and it broke docs lint. The rewrite keeps the codes and points the current review emits, and the glossary and architecture now describe only the live grades, pacing, and linter.
