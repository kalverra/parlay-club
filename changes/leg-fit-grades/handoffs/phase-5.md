# Phase 5: Phase 5: Best fits for this slip

## Done

### Task 8: Add `HighlightOptions.SlipLegs`, prefilter candidates by standalone grade ≥ B with a 24-candidate cap, rank by the candidate's `Fit`, title the strip "Best fits for this slip", and pass the open slip's legs from the hub and pick detail handlers. Cover stack-partner ranking, exclusion of picked legs, the unchanged no-slip path, and the latency budget, and update the Cleanest Builds section of `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

- Added `HighlightOptions.SlipLegs` and a fit-ranked highlight path: unpicked candidates with a standalone grade of B or
  better, capped at 24, are scored as `SlipLegs + candidate` through `EvaluateSlip`; only A fits are kept and ranked by
  fit score, and legs already on the slip never surface.
- The hub and pick-detail handlers now pass every open slip leg into `board.SelectHighlights`, and the strip retitles to
  "Best fits for this slip" with a fit-ranked subtitle while the no-slip path keeps its "Cleanest builds" title.
- Pick detail loads signals for every slip game and slip-leg player, not just the open game, so cross-game fit ranking
  can grade the rest of the ticket.
- Added coverage for cross-game fit selection, picked-leg exclusion, the unchanged no-slip path, stack-partner fit
  ordering, the full-slate latency budget with `SlipLegs`, and the hub and pick-detail titles.
- Updated the Cleanest builds sections of `docs/concepts/analyzer.md` and `docs/concepts/slips.md`.

## Deviations

### Task 8

- The design's verification row said a Shakir rec over would outrank an unrelated cross-game leg of equal standalone
  grade. Phase 1's assumed SGP hold caps any same-game group near `1 - hold`, so a same-game candidate's fit always
  falls below A even with the `+3` stack credit. The strip therefore keeps A fits literally: a same-game add is hidden
  when it would cost more than it adds, and the stack partner's higher fit is covered by an internal board test instead
  of an A-strip ranking. Corrected the design's Highlights, Verification, and Risks prose.
- Parlay combos still generate through the existing `EvaluateSlip` path on the fit-ranked strip. They exclude picked
  legs but are not scored against `SlipLegs`, because the task ranks single-leg candidates by their own `Fit`.
- `pickDetailData` now loads all slip games and slip-leg player IDs for board signals when the slip has legs. Without
  that, a game-scoped detail treated off-game slip legs as thin and every candidate's fit came back nil.

## Open issues

### Task 8

- Fit-ranked parlay combos are not checked against the open slip. A cross-game combo can still contain a leg that fights
  the slip's script; closeout or a later change can decide whether combos need a fit gate.
- Same-game single legs almost never reach an A fit under the assumed hold, so "Best fits for this slip" mostly suggests
  cross-game legs. Revisit only if the product wants stack suggestions surfaced through a different rank.
- A slip whose only graded leg is thin has no fit ticket, so the strip hides rather than guessing.
- The 24-candidate cap keeps the top standalone grades, so a slate dense with B-or-better legs in the slip's own game
  could crowd out cross-game fits that would actually surface. The latency test covers the cost, not that mix.

## Next-phase notes

### Task 8

- `slips.md` has a `good-vibes docs lint` budget override from 620 to 640 lines to hold the new best-fit copy.
- The fit strip's cards render the fit letter and role through the existing `FitView`; the drawer keeps the standalone
  grade as its "On its own" line, so no new template branch was needed.
- `TestSelectHighlightsFitLatencyBudget` mirrors the analyzer's race-guarded wall-clock pattern with
  `boardRaceDetectorEnabled` build-tag files.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `internal/board/highlights.go`
- `internal/board/highlights_fit_internal_test.go`
- `internal/board/highlights_norace_test.go`
- `internal/board/highlights_race_test.go`
- `internal/board/highlights_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-8
- Verify: verify passed: generate reused, lint reused, test reused; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
