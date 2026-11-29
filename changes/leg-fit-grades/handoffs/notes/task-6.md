# Task 6 notes

## Done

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

- The design names `"<1% implied"` as a sub-1% output, but also asks for one decimal under 1%. I kept the one-decimal
  form for `0.1%` through `0.9%` and reserved `<1% implied` for chances below `0.05%` that would round to `0.0%`.
- `docs/reference/analyzer-rules.md` also quoted the old `"hits ~1 in X times"` copy, so I updated it even though the
  task named only the other three docs.

## Open issues

- `HitChance` keeps its `~` estimate prefix while `FormatImpliedReality` does not. Phase 4 can settle on one style when
  it adds the reach chip.
- The analyzer exposes raw probabilities only, so the web still owns the percent formatting for reach and hit chance.

## Next-phase notes

- No Go code or template contains `1 in` copy now. `TestTemplatesContainNoOneInCopy` will catch a reintroduced template
  string, and the updated render assertions cover Go-generated copy.
- `formatImpliedChance` remains the shared compact percent formatter (one decimal under 10%); `FormatImpliedReality` is
  the drawer sentence form.
- Phase 4 can format `SlipGrade.Reach.Pct` directly, e.g. `"Lottery ticket · 0.4% to hit"`.

## Commit

Show odds probabilities as percentages only

Frequency copy like "~1 in 8" hid how small a long ticket's chances are and cluttered every implied-chance row. Percent
copy with one decimal under 1% keeps the drawer and payout rows readable without changing any grading math.
