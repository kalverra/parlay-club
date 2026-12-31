# Task 21: Move engagement and client timing into telemetry modules

## Done

- Moved engagement tracking into `web/client/features/telemetry/engagement.ts` and client timing into `web/client/features/telemetry/client-timing.ts`, each exposing typed payload builders, bounded guards, state factories, and `init*`/tracker entry points with no top-level side effects.
- Pointed `main.ts` at the new telemetry modules in the former `legacy.ts` order, wired `initPushFeature`'s sign-out hook directly to the engagement tracker, and left `legacy.ts` as a comment-only placeholder for Phase 10.
- Added 17 telemetry unit tests covering activity/idle/flush behavior, tap and payload caps, select-vs-click counting, route canonicalization, payload caps, tap pairing, user-request gating, settled liveness, paint delay, navigation sampling, and stale-start guards.
- Replaced the telemetry privacy/source-string assertions with scoped ESLint rules on `web/client/features/telemetry/*.ts` (no `fetch`, `setInterval`, user agent, cookies, localStorage, query strings, page text, or identifier literals), and retired the two Go telemetry source-test files/assertions with replacements recorded in `source-test-map.md`.
- Added behavior tests for both real beacons in one run, every browser route label accepted by the handler, and sign-out flushing before form submission; verified 215 client unit tests, 34 behavior tests, `go test -short ./...`, client format/typecheck/lint, `go generate`-equivalent bundle rebuild, and `mise run phone-audit` (162 checks).

## Deviations

- Kept `legacy.ts` as an empty `export {};` placeholder rather than deleting it; Phase 10 explicitly owns removing the file after the source-reading test helper is retired.
- Added `claimClientTimingRequest` as an exported pure boundary helper so the user-initiated GET guard and tap-claim order are unit-tested without booting a fake HTMX bus.
- Replaced `TestClientTimingRouteAllowlistMatchesTheBrowser` with the internal `TestClientTimingRouteAllowlistMatchesTheCanonicalLabels` map pin plus a browser behavior test that imports the TypeScript route labels and drives each through the real handler.

## Open issues

- The Phase 9 Go source-reading tests for theme, push, share, html2canvas, toast, boost, slip modes, layout, and sandbox drawer IDs remain present and green; the next Phase 9 task owns their behavior tests and deletion per `source-test-map.md`.

## Next-phase notes

- Phase 10 still needs to delete `legacy.ts`, the `clientSource` test helpers, and the remaining source-reading tests, and point `TestMinimumTextSizeFloor` directly at `web/client`.
- `scripts/client-behavior.test.mjs` imports `clientTimingRouteLabels` from `web/client/features/telemetry/client-timing.ts`; keep that export when the module is later edited.
- `initEngagement` and `initClientTiming` run where `initLegacy` ran in `main.ts`, after `initBoost` and before `initScrollState`, preserving listener order.

## Commit

feat(client): move telemetry into modules

Engagement and client timing now live in typed telemetry modules with scoped privacy lint rules, unit coverage, and real beacon behavior tests instead of source-string assertions, so the last concern in `legacy.ts` is ready for Phase 10 removal.
