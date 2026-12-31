# Phase 5: Phase 5: Measure layout and judge it with tested rules

## Done

### Task 10: Add the `layout` measurement block to `scripts/phone-harness.ts` that returns text…

- Added the `layout` measurement block to `scripts/phone-harness.ts` alongside `pickBoard`, `signals`, and `research`, with typed `LayoutMeasurement`, `LayoutText`, `LayoutBox`, and `LayoutContrast` interfaces and a strict parser in `parsePageMeasurement`.
- The page collector records document height, visible direct-text elements with stable CSS paths, text and computed font values, line count and max line width from text ranges, clipping fields (`clientWidth`, `scrollWidth`, `overflowX`, `textOverflow`, `whiteSpace`, `lineClamp`), title/aria-label and `sr-only` flags, and deduped color pairs.
- Backgrounds are composited through transparent ancestor layers over the white canvas, and elements behind an image or gradient are marked `backgroundUnmeasured: true` with `background: null`. Computed colors in `oklch` and other browser-serialized spaces are normalized to `rgb()`/`rgba()` via a 1×1 canvas fallback.
- Visible elements whose `scrollWidth` exceeds `clientWidth + 1` are reported in `boxes` with `childCount` and `overflowX`.
- Updated `parseSandboxInfo` block validation to accept `layout`, extended `phone-harness.test.ts` with layout parse and guard coverage, and verified a real sandbox page in headless Chrome: 118 text entries, 11 overflow boxes, 43 deduped contrast pairs, a gradient block flagged unmeasured, and a narrow column producing 18 lines with `maxLineWidth` under 10px.

### Task 11: Add `scripts/phone-rules.ts` with the squeeze, clip, and contrast rules, the `sr-only`…

- Added `scripts/phone-rules.ts` with pure `judgeSqueezed`, `judgeClipped`, `judgeContrast`, and combined `judgeLayout` functions that turn a `layout` measurement plus scenario context into typed `Finding` objects.
- Implemented the squeezed rule for long text wrapped into at least three very narrow lines and for multi-character text in a near-zero client width, with `sr-only` and intentional-truncation exclusions.
- Implemented the clipped rule for `scrollWidth > clientWidth + 1` under `overflow-x: hidden` or `clip`, skipping `sr-only`, ellipsis-with-title/aria or line-clamped text, and elements inside their own `overflow-x: auto` or `scroll` container; text and box records are cross-referenced so one element yields one finding.
- Implemented WCAG luminance and contrast math, including alpha compositing, 4.5:1 normal and 3:1 large-text thresholds at 24px or 18.66px bold, and `unmeasuredContrast` reporting for null backgrounds, unmeasured backgrounds, and unparseable colors instead of failing.
- Added typed allowance parsing and loading from `scripts/phone-allow.json` (created as an empty array), exact scenario/rule/selector matching, used/stale/invalid separation, and deterministic `formatFinding` / `formatAllowance` output naming scenario, stage, persona, group, viewport, theme, and measured numbers.

### Task 12: Add `scripts/phone-rules.test.ts` under `node:test` covering each rule's edges, the…

- Added `scripts/phone-rules.test.ts` with 29 `node:test` cases covering every exported rule helper, the squeeze and clip edges, `sr-only` and intentional-truncation exclusions, scroll-container handling, text/box deduplication, WCAG luminance and contrast math including alpha compositing and large-text thresholds, unmeasured contrast reporting, finding and allowance formatting, allowance parsing/loading/matching/staleness, and `judgeLayout` counts.
- Recorded the broken-screen numbers by temporarily checking out the pre-fix templates and stylesheet, measuring the settled-slip header, solo-week schedule column, and dark-page link in the real sandbox, then restoring the working tree; the tests assert the header squeeze, clipped outcome stamp, dark-page link contrast (2.08:1), and the measured schedule-column boundary.
- `npm run typecheck`, `npm run lint`, `npm run format:check`, and `npm test` all pass; all 55 TypeScript tests pass.

### Phase review fix

- Layout text entries now record `wordCount` from the full normalized `rawText` before the 120-character sample cap, and `parseLayout` guards the new field.
- `isSqueezed` uses the measured `wordCount` for the one-word-per-line branch instead of recounting the truncated text sample, so long ordinary paragraphs no longer fire.
- Added a `phone-rules.test.ts` fixture for a paragraph longer than 120 characters rendering several lines at five words per line and asserting it is not squeezed.
- Retained the earlier layout fixes: rendered-rect width fallback for inline boxes, per-entry `inScrollContainer`, separate own and ancestor label facts, and the recorded one-word schedule column failure.

## Deviations

### Task 10

- None.

### Task 11

- None.

### Task 12

- None.

## Open issues

### Task 10

- None.

### Task 11

- `scripts/phone-rules.test.ts` does not exist yet; the next task owns the unit tests for rule edges, exclusions, WCAG math, recorded broken-screen numbers, and allowance matching.
- The scenario catalog still does not declare the `layout` block, and neither `phone-review` nor `phone-audit` calls these rules yet; Phase 6 owns wiring, counts, allowances, and docs.

### Task 12

- The recorded solo-week schedule description at 360px (`lineCount: 5`, `maxLineWidth: 76.46875`, `clientWidth: 77`, `fontSize: 12`) does **not** trigger the `squeezed` rule because the threshold is `maxLineWidth <= 2.5 × fontSize` (30px). The test records this as a boundary rather than a failure. Phase 6 should not expect this historical one-word-column bug to surface as a finding unless the rule threshold or a separate rule changes.

## Next-phase notes

### Task 10

- Contrast entries are keyed by color, background, font size, and font weight, so repeated card styles dedupe while large-text thresholds stay accurate. `background: null` means the background was unmeasured (over an image or gradient); `sample` is the first matching element's selector.
- `boxes` includes any visible element with horizontal scroll overflow, including text elements, so the `clipped` rule can cross-reference intentional truncation from `texts` by matching `selector` and avoid reporting the same element twice.
- The scenario catalog does not yet declare `layout` in its `blocks`; Phase 6 needs to request `layout` when measuring scenarios (catalog change or explicit block) before the rules can run. `layout` is optional in `parsePageMeasurement` so existing routes without it keep their current output.

### Task 11

- `judgeLayout(layout, context)` returns `{ findings, unmeasuredContrast, counts }`; `counts` has one key per rule (`squeezed`, `clipped`, `low-contrast`). `context` needs `scenario`, `stage`, `persona`, `group`, `viewport`, and `theme`.
- `applyAllowances(findings, allowances)` returns `{ allowed, remaining, matches, used, stale, invalid }`. Only allowances with non-empty reasons suppress findings; `remaining`, `stale`, and `invalid` are the audit failure lists, and `used` is the list the audit should print. An allowance matches every finding with the same `scenario`, `rule`, and `selector` across viewports and themes.
- `loadAllowances()` reads `scripts/phone-allow.json` and validates every entry; `parseAllowances(value)` is available for in-memory JSON. Missing or blank reasons and unknown rule names fail parsing with the allowance index.
- `formatFinding(finding)` and `formatAllowance(allowance)` produce report lines that already include scenario, stage, persona, group, viewport, theme, selector, sample text, colors, and measured numbers.
- Contrast entries with `background: null`, or whose text sample has `backgroundUnmeasured: true`, are returned in `unmeasuredContrast` with `reason: "unmeasured-background"` and never fail. Invalid color strings are also returned there with `reason: "invalid-color"`.

### Task 12

- `phone-rules.test.ts` runs under the existing `node --test scripts/*.test.ts` command and adds no dependencies.
- The allowance tests exercise `applyAllowances` with invalid/blank reasons, stale entries, duplicate entries, and one allowance matching findings across viewports and themes; Phase 6 can rely on `remaining`/`stale`/`invalid` as the audit failure lists and `used` as the printed list.
- The clipped rule reports text snippets and box metadata separately; a box sharing a selector with visible text inherits that text sample, and text with clipping overflow takes precedence over its matching box.

### Phase review fix

- `LayoutText` now includes `wordCount` on every text entry; any new measurement fixtures or guards must include it.
- The recorded solo-week schedule column remains a real `squeezed` finding, so the first audit run should report it and either fix it or list it as an allowance with a reason.

## Files touched

- `scripts/phone-allow.json`
- `scripts/phone-harness.test.ts`
- `scripts/phone-harness.ts`
- `scripts/phone-rules.test.ts`
- `scripts/phone-rules.ts`

## Run log

- Mode: 
- Checkpoints: task-10, task-11, task-12, phase-5-review-2, phase-5-review-3
- Verify: verify passed: gv-fix reused, betterleaks 0s; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
