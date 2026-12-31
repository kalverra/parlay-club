# Task 11: Add `scripts/phone-rules.ts` with the squeeze, clip, and contrast rules, the `sr-only` and intentional-truncation exclusions, finding objects, and allowance matching against `scripts/phone-allow.json`.

## Done

- Added `scripts/phone-rules.ts` with pure `judgeSqueezed`, `judgeClipped`, `judgeContrast`, and combined `judgeLayout` functions that turn a `layout` measurement plus scenario context into typed `Finding` objects.
- Implemented the squeezed rule for long text wrapped into at least three very narrow lines and for multi-character text in a near-zero client width, with `sr-only` and intentional-truncation exclusions.
- Implemented the clipped rule for `scrollWidth > clientWidth + 1` under `overflow-x: hidden` or `clip`, skipping `sr-only`, ellipsis-with-title/aria or line-clamped text, and elements inside their own `overflow-x: auto` or `scroll` container; text and box records are cross-referenced so one element yields one finding.
- Implemented WCAG luminance and contrast math, including alpha compositing, 4.5:1 normal and 3:1 large-text thresholds at 24px or 18.66px bold, and `unmeasuredContrast` reporting for null backgrounds, unmeasured backgrounds, and unparseable colors instead of failing.
- Added typed allowance parsing and loading from `scripts/phone-allow.json` (created as an empty array), exact scenario/rule/selector matching, used/stale/invalid separation, and deterministic `formatFinding` / `formatAllowance` output naming scenario, stage, persona, group, viewport, theme, and measured numbers.

## Deviations

- None.

## Open issues

- `scripts/phone-rules.test.ts` does not exist yet; the next task owns the unit tests for rule edges, exclusions, WCAG math, recorded broken-screen numbers, and allowance matching.
- The scenario catalog still does not declare the `layout` block, and neither `phone-review` nor `phone-audit` calls these rules yet; Phase 6 owns wiring, counts, allowances, and docs.

## Next-phase notes

- `judgeLayout(layout, context)` returns `{ findings, unmeasuredContrast, counts }`; `counts` has one key per rule (`squeezed`, `clipped`, `low-contrast`). `context` needs `scenario`, `stage`, `persona`, `group`, `viewport`, and `theme`.
- `applyAllowances(findings, allowances)` returns `{ allowed, remaining, matches, used, stale, invalid }`. Only allowances with non-empty reasons suppress findings; `remaining`, `stale`, and `invalid` are the audit failure lists, and `used` is the list the audit should print. An allowance matches every finding with the same `scenario`, `rule`, and `selector` across viewports and themes.
- `loadAllowances()` reads `scripts/phone-allow.json` and validates every entry; `parseAllowances(value)` is available for in-memory JSON. Missing or blank reasons and unknown rule names fail parsing with the allowance index.
- `formatFinding(finding)` and `formatAllowance(allowance)` produce report lines that already include scenario, stage, persona, group, viewport, theme, selector, sample text, colors, and measured numbers.
- Contrast entries with `background: null`, or whose text sample has `backgroundUnmeasured: true`, are returned in `unmeasuredContrast` with `reason: "unmeasured-background"` and never fail. Invalid color strings are also returned there with `reason: "invalid-color"`.

## Commit

feat(scripts): add phone layout rules

Phone review needs deterministic squeeze, clip, and contrast judgments over the raw layout facts before the audit can fail on broken screens. Pure rules and named allowance matching keep those decisions unit-testable and make stale or reasonless suppressions loud.
