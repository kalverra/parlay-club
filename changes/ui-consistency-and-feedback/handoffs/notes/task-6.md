## Done

- Added reduced-motion-safe disclosure chevrons via the shared `.ui-disclosure-chevron`/`.ui-disclosure-body` classes, including an `[aria-expanded="true"]` rotation rule and migrated all ad-hoc `group-open:rotate-180` chevrons onto the shared transition.
- Clamped `[data-term-tip-body]` popovers inside the viewport on open, close, and resize so right-edge explainers stay readable at 360px.
- Added `overscroll-behavior: contain` to `dialog.leg-sheet` (and its descendants) plus a staged backdrop fade and sheet slide-up using `@starting-style`, with a trailing `prefers-reduced-motion` override that disables both transitions.
- Adopted `.ui-strip` snap and edge-fade cues on horizontal strips (featured shelf, Markets tabs, signal/window filters, chart leg compare strip, sibling switchers, and Pick-Em week nav) while keeping the existing `overflow-x-auto` hooks.
- Added shared `openModalSheet(dialog, trigger)` / `closeModalSheet(dialog)` focus lifecycle helpers and routed all modal dialogs through them: opens focus `[autofocus]`, the first visible form field, or a `tabindex="-1"` heading, and closes restore the opener or a stable fallback selector; extended `internal/web/static_test.go` and `web/embed_test.go` with coverage.

## Deviations

None.

## Open issues

- Focus restoration after an HTMX swap depends on the derived fallback selector (`data-modal-return`, element id, hx verb, or `data-track`). A swapped trigger with none of those attributes will not have focus restored.

## Next-phase notes

- `openModalSheet` is now the single `showModal()` call site in `app.js`; route any new dialog through it and pass the initiating trigger when available.
- Disclosure chevrons use `.ui-disclosure-chevron`, which rotates on both `details[open]` and `[aria-expanded="true"]` ancestors. Put `.ui-disclosure-body` on disclosure bodies rather than reintroducing `rotate-180` utilities.
- `.ui-strip` strips keep `overflow-x-auto` and their existing data hooks so current layout/featured-shelf tests stay valid; `syncStripOverflow` still marks only actually scrollable strips.
- Term-tip clamping assumes the base CSS left anchor of `0`; keep `[data-term-tip-body] { left: 0; }` intact so the JS offset math stays correct.

## Commit

feat(ui): stage modal sheets and in-place motion

Sheets now share one focus lifecycle and scroll-contained, reduced-motion-safe enter transitions, while disclosures, term tips, and horizontal strips keep content readable without clipping or abrupt snaps on phones.
