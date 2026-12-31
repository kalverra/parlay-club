# Phase 9 fix: Restore click order and seam fidelity

## Done

- Restored one ordered document click dispatcher in `web/client/main.ts` that chains clipboard, sheets, share, then the group-switcher and help-popover tail with early returns, removing the independent click listeners from `clipboard.ts`, `sheets.ts`, and `share.ts`.
- Replaced the boost placeholder test with a real `initBoost` test driving a fake document with the open boost checklist and asserting the dock trigger click, and extended the shared fake DOM to match descendant selector chains.
- Fixed the theme behavior test to compare only permanent options without `data-holiday-option`, threaded the injected document into `resolveShareFeedback` inside `shareSlipCardImage`, reused `toastToneClasses` in `showToast`, and made `initServiceWorker` read `win.navigator` for its guard and registration.
- Updated `TestAppJSRegistersTheServiceWorker` to pin the new `win.navigator` service-worker source strings while that Phase 10 retirement target remains in place.
- Rebuilt `web/static/app.js` and verified client typecheck, lint, formatting, 215 unit tests, targeted theme/share behavior tests, and `good-vibes verify test`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The ordered document click chain lives in `main.ts`; feature modules export `handle*Click(target, event): boolean`-style handlers instead of registering their own document click listeners when their order matters.
- `FakeElement.matches` handles descendant selector chains, so new unit tests can query nested fixtures like `#pick-tray-sheet #pick-boost-bar details[open]`.
- Phase 10 still owns retiring the remaining Phase 9 source-reading tests, including `TestAppJSRegistersTheServiceWorker`, and removing the `clientSource` helpers.

## Commit

fix(client): restore ordered click dispatch

Splitting the shared click listener let copy, nudge, and share taps fall through to the popover tail and reordered sheet clicks. The dispatcher now keeps the original early-return chain, and the injected document, window, toast, and boost test seams are honest.
