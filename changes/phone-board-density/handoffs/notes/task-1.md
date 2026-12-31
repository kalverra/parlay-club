## Done

- Added phone-first density tokens (`--page-gutter-x`, `--page-gutter-t`, `--card-pad-x`, `--card-pad-y`, `--stack-gap`) on a separate `:root` rule before `@layer components`, widening at `640px`, so the existing navigation geometry `:root` rule stays byte-for-byte intact.
- Added shared `@layer components` primitives `.ui-card-pad`, `.ui-row-list` / `.ui-row-item`, `.ui-identity-wrap`, compact `.ui-chip--compact`, and compact `.ui-segmented` items with expanded `::after` hit areas.
- Added `.ui-strip:has(.ui-chip--compact)` padding/margin compensation so scrolling strips do not clip expanded hit boxes.
- Regenerated `web/static/app.css` and added `TestStaticCSSDefinesPhoneDensityTokensAndCompactPrimitives` guarding tokens, primitives, primitive/semantic ordering, and layer order.

## Deviations

- Expanded hit-area pseudo-elements use `inset: -0.5rem 0` rather than the design's example `-0.375rem 0`. On a `32px` visual control, `-0.375rem` yields only `40–42px` once the `1–2px` theme borders are excluded from the padding box, below the `44px` floor in Almanac; `-0.5rem` yields `44px` in Almanac and `46–48px` elsewhere.

## Open issues

- `.ui-chip--compact` and `.ui-segmented` now have smaller default visual heights globally; templates that rely on compact sizing should adopt the chip modifier/strip compensation deliberately in later phases.
- The expanded `::after` hit areas extend about `5px` outside a segmented control's border; verify spacing when placing controls directly beside other rows.

## Next-phase notes

- `layout.html` and `sandbox_phone.html` still use the old shell geometry and `393 × 852` default; that belongs to Task 2.
- Later screen sweeps can apply `.ui-card-pad`, `.ui-row-list` / `.ui-row-item`, `.ui-chip--compact`, and `.ui-identity-wrap` directly; compact `.ui-segmented` is already the base style.
- When adding `.ui-chip--compact` to a `.ui-strip`, the strip compensation rule activates automatically via `:has`.

## Commit

feat(ui): add phone density primitives

Set up shared phone-first spacing tokens and compact control primitives first so the pick board and every later screen can adopt one density system without duplicating per-page CSS.
