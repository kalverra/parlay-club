## Done

- Rewrote the Price tag sections in `docs/reference/analyzer-rules.md` and `docs/concepts/analyzer.md`: `hold_drag` is measured-only, `hold_drag_est` is a zero-impact note, tags follow the evidence rule with `Rip Off` first, and `Facts()` ordering, verdicts, and the `baselineHold` distinction for `LegHold` and the vig stack are documented.
- Rewrote the glossary `Price tag` entry and the `Signal` entry's `Good Price` definition in `GLOSSARY.md`.
- Updated the web docs copy in `internal/web/docs.go` (grading hub bullet, FAQ answer, `Good Price` and `Hold drag` glossary entries) and `web/templates/analyzer_guide.html` so user-facing copy no longer states the old cutpoints or a score-only definition.
- `good-vibes docs lint` reports zero errors and `go test -short ./...` passes.

## Deviations

None from the design. `docs/concepts/analyzer.md` exceeded its 340-line concept budget once changed, so the new Price tag prose was tightened to fit.

## Open issues

- `docs/reference/analyzer-rules.md` still says highlights keep only `Good Price` legs in "Where the codes show up"; Phase 2 should correct that if the board readers add the `Fair Price` fallback.
- The catalog-driven `/docs/grading` section rule still states the measured score bar (88) from Task 2, matching the engine; the static guide intro and web handbook copy avoid cutpoints and scores.

## Next-phase notes

- Phase 2 still owns board reader Fair fallbacks and tests, the `eval.SnapshotVersion` bump and pin, and eval/replay/web test updates.
- Phase 3 still owns the before/after archive measurement and the phase handoff numbers.

## Commit

docs(analyzer): document earned price tags

The Price tag rule now rests on measured evidence, and the old cutpoints and score-only web copy described a tag the engine no longer produces.
