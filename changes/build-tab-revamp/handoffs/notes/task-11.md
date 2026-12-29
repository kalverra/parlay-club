## Done

- Updated `docs/concepts/slips.md` to rename the bottom-bar tab to **Build** and rewrite the section into **Build and Research**, covering the Draft-first `#build-workbench`, **Best Fits** (strict `+EV`, **Auto-Finish Slip**, visual proofs, shared `term-tip` legend strip), **Game Scripts** (single-leg focus and collapsed SGP-tax stack), **Explore**, and Tier 2 sheets.
- Updated `docs/concepts/docs-hub.md` Overview diagram and added **Inline term explainers** documenting `term-tip` pop-ups backed by `glossaryEntries` in `internal/web/docs.go` and naming the covered glossary terms (`+EV`, `Vig (hold)`, `Fair odds`, implied probability, key numbers, SGP tax, xYds, EPA, WOPR, CPOE).
- Updated `docs/reference/routes.md` to document `GET /build`, `GET /build/workbench`, `GET /research` alias, `from=build` OOB `#build-workbench` swaps on leg add/batch/delete, and the `view`, `slip_id`, `draft`, `fit`, `risk`, and `legs` query parameters.
- Updated the `slips.md#research` link in `docs/concepts/analyzer.md` to `slips.md#build-and-research` so `good-vibes docs lint` passes with 0 errors.

## Deviations

- Also updated one anchor link in `docs/concepts/analyzer.md` (`slips.md#research` -> `slips.md#build-and-research`) to resolve the broken-anchor error from renaming the section heading in `docs/concepts/slips.md`.

## Open issues

None.

## Next-phase notes

All Phase 4 tasks are complete; `good-vibes docs lint` passes with 0 errors and clears the previously reported `entries-unused` warnings for `Positive expected value (+EV)` and `Vig (hold)`.
