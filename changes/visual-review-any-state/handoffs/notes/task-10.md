# Task 10 notes

## Done

- Added the `layout` measurement block to `scripts/phone-harness.ts` alongside `pickBoard`, `signals`, and `research`, with typed `LayoutMeasurement`, `LayoutText`, `LayoutBox`, and `LayoutContrast` interfaces and a strict parser in `parsePageMeasurement`.
- The page collector records document height, visible direct-text elements with stable CSS paths, text and computed font values, line count and max line width from text ranges, clipping fields (`clientWidth`, `scrollWidth`, `overflowX`, `textOverflow`, `whiteSpace`, `lineClamp`), title/aria-label and `sr-only` flags, and deduped color pairs.
- Backgrounds are composited through transparent ancestor layers over the white canvas, and elements behind an image or gradient are marked `backgroundUnmeasured: true` with `background: null`. Computed colors in `oklch` and other browser-serialized spaces are normalized to `rgb()`/`rgba()` via a 1×1 canvas fallback.
- Visible elements whose `scrollWidth` exceeds `clientWidth + 1` are reported in `boxes` with `childCount` and `overflowX`.
- Updated `parseSandboxInfo` block validation to accept `layout`, extended `phone-harness.test.ts` with layout parse and guard coverage, and verified a real sandbox page in headless Chrome: 118 text entries, 11 overflow boxes, 43 deduped contrast pairs, a gradient block flagged unmeasured, and a narrow column producing 18 lines with `maxLineWidth` under 10px.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Contrast entries are keyed by color, background, font size, and font weight, so repeated card styles dedupe while large-text thresholds stay accurate. `background: null` means the background was unmeasured (over an image or gradient); `sample` is the first matching element's selector.
- `boxes` includes any visible element with horizontal scroll overflow, including text elements, so the `clipped` rule can cross-reference intentional truncation from `texts` by matching `selector` and avoid reporting the same element twice.
- The scenario catalog does not yet declare `layout` in its `blocks`; Phase 6 needs to request `layout` when measuring scenarios (catalog change or explicit block) before the rules can run. `layout` is optional in `parsePageMeasurement` so existing routes without it keep their current output.

## Commit

feat(phone-harness): add layout facts

The audit needs raw geometry, clipping, and contrast facts from the page so pure Node rules can judge broken phone layouts with unit-tested thresholds. Collecting text line geometry, overflow boxes, and composited color pairs in one typed block gives the upcoming rules a guarded input without adding runtime dependencies.
