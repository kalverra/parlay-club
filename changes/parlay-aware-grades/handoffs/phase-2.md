# Phase 2: Phase 2: Give leg fit its ticket context

## Done

### Task 4: Move `formatImpliedChance` to `parlay.FormatChance` and point `web` at it; add `PayoutShare`, `WithoutProb`, and `TicketLine` to `LegFit`, filled in `EvaluateSlip` from `CalibratedProb` and `EstTicketDec`, and render `TicketLine` under the fit reasons in the drawer; cover the -1000 leg case, the same-game "about" case, and the no-lift case.

- Moved the compact percent formatter down to `parlay.FormatChance`; `internal/web` and the analyzer's Reach cap call it
  now, and the cap's duplicate `formatCapChance` is gone.
- Added `PayoutShare`, `WithoutProb`, and `TicketLine` to `LegFit`. `EvaluateSlip` fills them after the multi-leg slip
  grade from `CalibratedProb`, `CondProb`, `PayoutLift`, and `EstTicketDec`.
- The ticket line reads like `Adds 1.10× to a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not 4.8%.` It
  says `about` when `CorrTaxPct > 0`, and it is empty when the leg adds no lift.
- The drawer renders the line under the fit reasons as `data-leg-ticket-line`, and `FitView` carries it.
- Tests cover a -1000 leg (1.10× lift, 9% share), the same-game "about" copy, the no-lift empty line, and the drawer
  output. Docs now describe the fit numbers, the ticket line, and `parlay.FormatChance`.

### Task 5: Docs: add the ticket line to the leg-fit section of `docs/reference/analyzer-rules.md` and the drawer description in `docs/concepts/analyzer.md`.

- Rewrote the leg-fit paragraph in `docs/reference/analyzer-rules.md` so the ticket line has its own explanation:
  where it renders, what `PayoutShare` and `WithoutProb` mean, the example copy, the `about` qualifier, the
  `parlay.FormatChance` formatting, and the cases with no line.
- Expanded the Layer 2 drawer bullet in `docs/concepts/analyzer.md` to name the ticket line's content and its place
  between the fit reasons and the **On its own** line, with the shipped example.
- Reflowed the design's fit-context paragraph to satisfy the markdown formatter (`rumdl` MD013); no wording changed.

## Deviations

### Task 4

- The design said to fill the fit context "right after `attachLegFits`." `CalibratedProb` and `EstTicketDec` do not
  exist until `buildMultiLegSlipGrade` runs, so `attachFitTicketContext` runs after that grade is built. The design
  prose was corrected in place.
- The non-same-game line keeps the design's "to a 22.9× ticket" wording. The same-game branch says "to a ticket of
  about 22.9×" so the sentence stays grammatical while naming the estimated price.
- The percent formatter's unit test moved from `internal/web` to `internal/parlay` with the function; the analyzer's
  `formatCapChance` test was deleted because the private duplicate no longer exists.

### Task 5

- Task 4 had already written a first pass of both sentences while documenting the drawer. This task replaced them with
  copy-level detail instead of adding duplicate paragraphs, so the diff reads as a refinement rather than a new section.
- The design check also flagged the fit-context paragraph's line wrap. The fix is formatting only, outside the two named
  docs, because it was the only remaining rumdl error.

## Open issues

### Task 4

- Thin slips still attach leg fits, but they never get `PayoutShare` or `TicketLine` because the slip has no
  `CalibratedProb` or `EstTicketDec`. The reasons still render.
- `TicketLine` uses `CorrTaxPct > 0` as the same-game signal. A future same-game estimate that rounds the tax to zero
  would lose the "about" qualifier.

### Task 5

- `good-vibes check` still reports the GLOSSARY `amends` error because the run worktree's proposal is not in `HEAD`; the
  proposal already lists `glossary`, so it should clear once the binary commits the change folder.
- `docs/concepts/analyzer.md` runs 298 lines against its `max_lines: 290` budget, which predates this change.
  `good-vibes docs lint` reports no budget warning for it.
- Both docs quote the -1000 fixture numbers (1.10× lift, 9% share, 5.3% without it, 4.8% on the ticket). If the line's
  copy changes, update both examples with it.

## Next-phase notes

### Task 4

- `attachFitTicketContext` mutates the `*LegFit` pointers shared with `SlipGrade.LegGrades`; no extra copy is needed.
- The drawer test looks for `data-leg-ticket-line` and "of the payout" on the same-game fixture, so keep both when
  changing the line's wording.
- Phase 4's banned-phrase test should cover `LegFit.TicketLine` alongside role reasons and the cap line.

### Task 5

- Phase 4's banned-phrase test should cover `LegFit.TicketLine`; both docs quote the line, so a copy change touches
  them.
- Keep the example aligned with `TestV2_FitTicketContextPricesAHeavyFavorite` so the docs and test assert the same
  numbers.
- Phase 3's on-pace docs should follow the same shape: the concept doc names the chip and drawer placement, and the
  reference doc names the fields and the empty cases.

## Files touched

- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/grade_v2_fit.go`
- `internal/analyzer/grade_v2_fit_test.go`
- `internal/analyzer/reach_cap.go`
- `internal/analyzer/reach_cap_test.go`
- `internal/parlay/parlay.go`
- `internal/parlay/parlay_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/pick.go`
- `internal/web/research.go`
- `internal/web/slips.go`
- `internal/web/slips_unit_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: test 700ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
