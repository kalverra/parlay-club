# Phase 4 fix: Restore strip registration order

## Done

- Moved `initStrips`, `initTerms`, and `initPlayPopovers` below `initLegacy()` in `web/client/main.ts`, keeping
  `initStrips(ctx)` before `initTerms(ctx)` so strip measurement runs after the legacy bootstrap and swap handlers as
  before and the toggle capture order stays the same.
- Replaced the self-referential `beforePath` assertion in `"a term drill link inside an acting control leaves the tap
  to the control"` with direct assertions on `afterPath === beforePath`, `buttonClicks`, `prevented`, and `floating`.
- Renamed the strip behavior test to `"strip overflow fades after a real research window swap"` and updated its row in
  `changes/testable-client-javascript/source-test-map.md`.
- Rebuilt `web/static/app.js` from the updated entry point.

## Deviations

None.

## Open issues

- Phase 9 still owns the toast unit tests that complete the failed-tap replacement.

## Next-phase notes

- Feature `init` calls that register HTMX swap handlers should stay below `initLegacy()` until `legacy.ts` is removed,
  so legacy's first-load and `afterSwap` work still runs ahead of them.
- Later behavior tests that replace source-string assertions should name the scenario they actually swap.

## Commit

fix(client): run strips after legacy init

The strip, term, and popover inits ran before legacy's first-load bootstrap and swap handler, so strips could be
measured before the DOM work that changes their boxes. Registering them after `initLegacy()` restores the original
measurement order while keeping terms registered after strips.
