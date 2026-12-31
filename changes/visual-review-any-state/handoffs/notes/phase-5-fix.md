## Done

- Layout text entries now resolve CSSOM width 0 (inline boxes) to the rendered rect width through a shared `resolveLayoutWidth` helper injected into the page expression, with a unit fixture pinning the fallback.
- Each layout text and box records `inScrollContainer` by walking ancestors for `overflow-x: auto|scroll`, and `judgeClipped` reads that flag instead of matching selector prefixes, so fitting scroll containers and id-selectored children are not reported as clipped.
- `isSqueezed` now has a one-word-per-line branch (three or more lines, at least as many words as lines, fewer than three words per line), so the recorded solo-week schedule column fails with its measurements.
- `hasTitle` and `hasAriaLabel` now read only the element's own attributes; ancestor labels are recorded separately as `ancestorHasTitle` and `ancestorHasAriaLabel` and no longer suppress truncation findings.
- Updated guards, fixtures, and unit tests across `phone-harness.ts`, `phone-harness.test.ts`, `phone-rules.ts`, and `phone-rules.test.ts`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The layout measurement shape now includes `inScrollContainer` on texts and boxes plus `ancestorHasTitle` and `ancestorHasAriaLabel` on texts; any new fixtures or guards must include those fields.
- The recorded solo-week schedule column is now a real `squeezed` finding, so the first audit run should report it and either fix it or list it as an allowance with a reason.
- Inline links and spans now carry their rendered rect width instead of `clientWidth: 0`, so they should no longer flood the audit with narrow-width squeeze findings.

## Commit

fix(scripts): tighten layout measurement rules

Inline text boxes reported zero client width, scroll containment was inferred from selectors, ancestor labels masked clipped text, and one-word columns passed the squeeze rule. Recording explicit geometry facts and matching them in the pure rules makes layout findings trustworthy.
