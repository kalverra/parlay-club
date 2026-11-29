# Phase 3: Phase 3: Reach and percentages only

## Done

### Task 5: Add `SlipGrade.Reach` from the fair joint with the four bands, replace `computeRealism` with it, and add the **Reach** term to `GLOSSARY.md`. Document it in `docs/concepts/analyzer.md`.

- Added `analyzer.Reach` (`Key`, `Label`, `Pct`) and `ReachFor`, banding a fair joint hit chance into Realistic (>= 25%),
  Fun shot (10-25%), Long shot (2-10%), and Lottery ticket (< 2%).
- Filled `SlipGrade.Reach` for one-leg and multi-leg slips, so an eight-leg -110 ticket reads Lottery ticket at about
  0.4%.
- Deleted the web's `computeRealism`; `GradeView` now reads `SlipGrade.Reach`, and the drawer row is titled **Reach**
  with Realistic and Lottery ticket as its scale ends.
- Added **Reach** to `GLOSSARY.md`, documented the bands in `docs/concepts/analyzer.md`, and recorded them in
  `docs/reference/analyzer-rules.md`.
- Covered the band edges and both slip sizes with tests, and updated the web assertions that named the old labels.

### Task 6: Delete `parlay.FormatOneIn`, make `FormatImpliedReality` and the `GradeView` and payout copy percent-only with one decimal under 1%, and add the template-wide `1 in` assertion. Update `docs/reference/odds-math.md`, `docs/concepts/slips.md`, and `docs/concepts/analyzer.md` where they quote `1 in X`.

- Deleted `parlay.FormatOneIn` and rewrote `FormatImpliedReality` as percent-only copy: `"13% implied"`, `"0.4%
  implied"` under 1%, and `<1%` / `>99%` bounds.
- `formatProbWithVerb` now returns `"52% implied"`, `"54% fair"`, or `"56% est."`, so `GradeView`'s Vegas, fair, and
  model fields and every slip row, tray, dock, research card, and highlight lost the `· ~1 in N` suffix.
- `formatHitChance` keeps one decimal under 1% (`~0.4%`) instead of collapsing to `<1%`.
- Added `TestTemplatesContainNoOneInCopy`, which walks every HTML template with `\b1 in\b`, and updated the web tests to
  assert percentages.
- Updated `docs/reference/odds-math.md`, `docs/concepts/slips.md`, `docs/concepts/analyzer.md`, and
  `docs/reference/analyzer-rules.md`.

## Deviations

### Task 5

- Reach lives only on `SlipGrade`, but `LegGradeView` still shows the bar by calling `analyzer.ReachFor` on the leg's
  calibrated chance. The labels stay analyzer-owned and the leg drawer keeps its existing row until Phase 4 decides how
  legs present reach.
- A `SlipGrade` built without `Reach` (v1, tests, or a missing joint) falls back to `ReachFor` on its calibrated or
  Vegas-implied chance, preserving the old drawer behavior with the new bands.

### Task 6

- The design names `"<1% implied"` as a sub-1% output, but also asks for one decimal under 1%. I kept the one-decimal
  form for `0.1%` through `0.9%` and reserved `<1% implied` for chances below `0.05%` that would round to `0.0%`.
- `docs/reference/analyzer-rules.md` also quoted the old `"hits ~1 in X times"` copy, so I updated it even though the
  task named only the other three docs.

## Open issues

### Task 5

- Thin slips have no fair joint, so `Reach` is empty and the drawer row hides. Phase 4 should skip the chip in that case.
- `GradeView` still names the fields `RealismLabel` and `RealismPct`. Phase 4 can rename them when it adds the glance
  chip.
- `realismBarPct` still maps the chance inversely (a lower chance fills more of the bar toward Lottery ticket). It is
  unchanged from the old bar.

### Task 6

- `HitChance` keeps its `~` estimate prefix while `FormatImpliedReality` does not. Phase 4 can settle on one style when
  it adds the reach chip.
- The analyzer exposes raw probabilities only, so the web still owns the percent formatting for reach and hit chance.

## Next-phase notes

### Task 5

- `Reach.Pct` is the raw fair joint hit chance, ready for the percent-only formatting task (`0.004` -> `0.4%`).
- The chip copy in the design is `Lottery ticket · 0.4% to hit`, so Phase 4 can read `SlipGrade.Reach.Label` and
  `Pct` directly.

### Task 6

- No Go code or template contains `1 in` copy now. `TestTemplatesContainNoOneInCopy` will catch a reintroduced template
  string, and the updated render assertions cover Go-generated copy.
- `formatImpliedChance` remains the shared compact percent formatter (one decimal under 10%); `FormatImpliedReality` is
  the drawer sentence form.
- Phase 4 can format `SlipGrade.Reach.Pct` directly, e.g. `"Lottery ticket · 0.4% to hit"`.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/analyzer.md`
- `docs/concepts/slips.md`
- `docs/reference/analyzer-rules.md`
- `docs/reference/odds-math.md`
- `internal/analyzer/grade.go`
- `internal/analyzer/grade_v2.go`
- `internal/analyzer/reach.go`
- `internal/analyzer/reach_test.go`
- `internal/parlay/parlay.go`
- `internal/parlay/parlay_test.go`
- `internal/web/analyzer.go`
- `internal/web/analyzer_test.go`
- `internal/web/pick_test.go`
- `internal/web/research_test.go`
- `internal/web/slips_test.go`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: generate 400ms, lint 9.9s, test 10.6s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
