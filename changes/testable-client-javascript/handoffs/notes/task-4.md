# Task 4: Add the typed client core modules and boundary guards

## Done

- Added `web/client/core/dom.ts` with query helpers, `byId`, the shared `swappedRoot`, the one
  `escapeAttrValue` escaper, and typed dataset accessors (`datasetString`, `datasetIs`, `datasetFlag`,
  `datasetFloat`, `datasetInt`, `datasetKey`, writers, and deletes).
- Added `web/client/core/htmx.ts` with typed HTMX event details, `htmxEventDetail` and `formForEvent` guard
  helpers, the registration-order-preserving lifecycle bus `createLifecycleBus`, the typed `ClientEventMap`
  for the nine client custom events, and `emitClientEvent`.
- Added `web/client/core/storage.ts` with guarded session-storage string, flag, number, and JSON helpers,
  safe local-storage string helpers, JSON guards (`isRecord`, `parseJSON`, `parseJSONWithGuard`), and cookie
  formatting, write, clear, and read helpers.
- Added `web/client/core/request-kind.ts` with `userRequestTriggers`, `isUserGetRequest`, and
  `isUserTapOrWrite`, matching the existing tap-classification behavior.
- Added `web/client/core/globals.d.ts` with ambient `window.htmx`, global `htmx`, `window.html2canvas`, and
  Safari `navigator.standalone` types, plus unit tests for every runtime core module.

## Deviations

None.

## Open issues

- `core/globals.d.ts` is type-only; its runtime guard branches are covered by the `emitClientEvent` tests and
  the rest is enforced by `client-typecheck`.
- The feature-specific storage blob guards, SSE frame guard, and term-registry guard remain in their later
  phase tasks as planned.

## Next-phase notes

- `legacy.ts` should import `swappedRoot`, `escapeAttrValue`, query helpers, and dataset helpers from
  `core/dom.ts`; dataset accessors take `HTMLElement`.
- `createLifecycleBus` handlers receive `(event: Event, detail: HtmxEventDetail)`, with details normalized so
  missing malformed details become `{}`. Keep registering handlers in today's order to preserve swap timing.
- `emitClientEvent` returns false and does nothing when `window.htmx` is absent, matching current guards.
- Storage helpers accept an optional `StorageLike` argument for tests; cookie options accept `secure` and
  `document` overrides. Do not export a second escaper for the modal fallback selector.

## Commit

feat(client): add typed core module boundaries

The client needs one typed home for DOM, HTMX, storage, and request classification rules before the legacy script can be converted under strict TypeScript. These core modules replace the ad hoc string guards and establish the module boundaries later phases build on.
