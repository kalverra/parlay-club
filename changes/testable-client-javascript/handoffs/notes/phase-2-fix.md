# Phase 2 fix: Deduplicate cookies and strengthen browser tests

## Done

- `web/client/legacy.ts` now imports `setCookie` and `clearCookie` from `core/storage.ts`; the duplicate local cookie
  helpers are deleted, leaving one authoritative cookie contract in the bundle.
- Each behavior test opens the `slip-open` scenario fresh, so the suite is independent of test order and earlier page
  state.
- The beacon behavior test now clicks the slip header's real back link, waits for the bundle's own navigation-timing
  beacon, and asserts its allowlisted fields, canonical `/groups/{id}/week` route, navigation basis, and measured
  duration; the fake `sendBeacon` call and unused `grantClipboard` import are gone.
- `waitForGone` in `scripts/phone-harness.ts` only treats destroyed or missing execution contexts as gone and rethrows
  every other evaluation error.
- Rebuilt `web/static/app.js` and confirmed typecheck, lint, format, unit tests, behavior tests, and short Go web tests
  pass.

## Deviations

None.

## Open issues

- None for Phase 2. The Phase 3 source-test retirements remain tracked in `changes/testable-client-javascript/source-test-map.md`.

## Next-phase notes

- Keep behavior tests independent by opening their scenario before acting; they no longer rely on state left by an
  earlier test.
- `waitForGone` now fails loudly on malformed predicates and unexpected page errors, so later tests get real failures
  instead of silent passes.
- Cookie writes and clears in moved feature modules should come from `core/storage.ts`; the local helpers are gone from
  `legacy.ts`.
- The Phase 2 behavior suite covers time formatting, search keyboard/fill/swap, shell-swap time formatting, and a real
  navigation-timing beacon; swap-paint client-timing coverage remains on the Phase 9 replacement list.

## Commit

fix(client): dedupe cookies and harden tests

The cookie helpers had two sources of truth in the same bundle, and the first behavior tests masked order dependence and
harness errors. Sharing the core cookie contract and making each test drive real page behavior keeps the Phase 2
coverage trustworthy for later phases.
