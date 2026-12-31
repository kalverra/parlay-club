# Task 3: Add phone harness and review tests, prove audit parity, and update docs

## Done

- Added `scripts/phone-harness.test.ts` covering DevTools message dispatch, the cookie jar (including a live request),
  clip rounding and errors, and the sandbox-info and page-measurement guards.
- Added `scripts/phone-review.test.ts` covering review and audit flag parsing, base URL normalization, route-screen
  naming, freshness resolution, and the sandbox info response guard.
- Added optional socket injection to `CDP` so dispatch tests use a fake socket without opening a browser connection.
- Proved the converted audit matches the pre-conversion `.mjs` script on the same commit: both exit `0` and print the
  identical `phone-audit: 96 checks passed across 16 routes, 3 viewports, and themes paper-turf, almanac` line with no
  stderr diff.
- Updated `docs/guides/local-dev.md`, `CONTRIBUTING.md`, and the stale `.mjs` path references in
  `docs/concepts/phone-ui.md` for the Node 24 pin, `npm ci` in setup, and the tooling commands.

## Deviations

- The task named only `local-dev.md` and `CONTRIBUTING.md`, but `docs/concepts/phone-ui.md` still named the removed
  `.mjs` scripts, so its two path references were corrected to `.ts` to keep `good-vibes docs lint` from reporting
  missing paths. The catalog and rule descriptions in that section remain for Phase 6.

## Open issues

- `docs/concepts/phone-ui.md` still describes the pre-catalog audit and pre-rule checks; Phase 6 owns that update.
- `parseSandboxInfo` and its tests currently mirror the info route only through `fixtures`; Phase 2 must extend the
  interface and guard in the same task that adds `scenarios` and `active` on the Go side.

## Next-phase notes

- Add `scenarios` and `active` to `SandboxInfo` and `parseSandboxInfo` in `scripts/phone-harness.ts`, and extend the
  guard tests in `scripts/phone-harness.test.ts`.
- The harness test suite is the place for new pure harness helpers; keep tests under `node:test` with `void test(...)`
  so the type-aware lint rule for floating promises stays clean.
- `CDP` accepts an optional second constructor argument for tests; production calls still construct a real `WebSocket`.

## Commit

test(scripts): cover phone harness and review CLIs

The phone scripts now type-check under strict, but their parsing, guards, freshness, cookie jar, clip math, and DevTools dispatch still ran only through a full browser pass. Adding Node-native unit tests protects those seams while the coming scenario and layout work builds on them, and the docs now describe the Node 24 pin and tooling commands.
