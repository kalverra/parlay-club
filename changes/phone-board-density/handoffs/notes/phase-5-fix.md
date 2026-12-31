# Phase 5 fix

## Done

- Corrected `docs/concepts/phone-ui.md` to name the split-line attribute `data-split-line-book` to match the templates and tests.
- Made `CDP.once` return a cancellable `{ promise, cancel }` handle and taught `navigate` to cancel the load listener and swallow its rejection when `Page.navigate` throws or returns `errorText`.
- Moved the `.ui-strip:has(.ui-chip--compact)` compensation assertion into `TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives` and rewrote `TestTemplatesUseCompactHitAreaPrimitives` to assert template usage of `ui-strip`, `ui-chip--compact`, and `ui-segmented`, removing the duplicated CSS pin.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None beyond the handoff notes already recorded for this phase.

## Commit

fix(phone-ui): tighten contract doc, audit navigate cleanup, and guards

The phone-first contract doc named a stale split-line attribute, the audit script leaked a load timer and rejection on failed navigation, and one Go guard duplicated CSS pins while claiming to test templates. This aligns each with the code it protects.
