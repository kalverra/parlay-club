# Task 12: Add `scripts/phone-rules.test.ts` under `node:test` covering each rule's edges, the exclusions, WCAG math, and the recorded broken-screen numbers.

## Done

- Added `scripts/phone-rules.test.ts` with 29 `node:test` cases covering every exported rule helper, the squeeze and clip edges, `sr-only` and intentional-truncation exclusions, scroll-container handling, text/box deduplication, WCAG luminance and contrast math including alpha compositing and large-text thresholds, unmeasured contrast reporting, finding and allowance formatting, allowance parsing/loading/matching/staleness, and `judgeLayout` counts.
- Recorded the broken-screen numbers by temporarily checking out the pre-fix templates and stylesheet, measuring the settled-slip header, solo-week schedule column, and dark-page link in the real sandbox, then restoring the working tree; the tests assert the header squeeze, clipped outcome stamp, dark-page link contrast (2.08:1), and the measured schedule-column boundary.
- `npm run typecheck`, `npm run lint`, `npm run format:check`, and `npm test` all pass; all 55 TypeScript tests pass.

## Deviations

- None.

## Open issues

- The recorded solo-week schedule description at 360px (`lineCount: 5`, `maxLineWidth: 76.46875`, `clientWidth: 77`, `fontSize: 12`) does **not** trigger the `squeezed` rule because the threshold is `maxLineWidth <= 2.5 × fontSize` (30px). The test records this as a boundary rather than a failure. Phase 6 should not expect this historical one-word-column bug to surface as a finding unless the rule threshold or a separate rule changes.

## Next-phase notes

- `phone-rules.test.ts` runs under the existing `node --test scripts/*.test.ts` command and adds no dependencies.
- The allowance tests exercise `applyAllowances` with invalid/blank reasons, stale entries, duplicate entries, and one allowance matching findings across viewports and themes; Phase 6 can rely on `remaining`/`stale`/`invalid` as the audit failure lists and `used` as the printed list.
- The clipped rule reports text snippets and box metadata separately; a box sharing a selector with visible text inherits that text sample, and text with clipping overflow takes precedence over its matching box.

## Commit

test(phone): cover layout rules and allowances

The layout and contrast rules now gate the phone audit, so they need unit coverage for their thresholds, exclusions, WCAG math, and allowance behavior before the audit depends on them. The tests also pin the recorded broken-screen measurements so later template or rule changes cannot hide those regressions.
