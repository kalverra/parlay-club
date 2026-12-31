# Task 20: Move remaining non-telemetry client features into modules

## Done

- Moved time formatting into `features/time.ts`, service-worker registration into `features/service-worker.ts`, image fallback into `features/images.ts`, theme into `features/theme.ts`, clipboard/nudge helpers into `features/clipboard.ts`, share plus the html2canvas loader into `features/share.ts` and `features/html2canvas.ts`, push into `features/push.ts`, and the shared toast into `core/toast.ts`.
- Moved bankroll previews into `features/bankroll.ts`, boost prefill into `features/boost.ts`, slip creation/management forms into `features/slip-create.ts`, form errors/failed taps/reasoning controls into `features/forms.ts`, and sandbox phone toggles into `features/sandbox-phone.ts`.
- Moved the remaining sheet swap dispatch, tray 422 rewrite, outside-popover close, and request-click dispatch into `features/sheets.ts`, leaving `legacy.ts` with only engagement and client-timing telemetry and a `flushEngagement` hook.
- Added 67 unit tests across the new modules and kept all existing Go source-reading assertions green by preserving the strings and hook shapes they pin; rebuilt `web/static/app.js` with no drift after `go generate ./...`.
- Verified client format, typecheck, lint, 198 unit tests, the 31-test behavior suite, `go test -short ./...`, and `mise run phone-audit` (162 checks).

## Deviations

- Added `web/client/core/time.ts` to share the local-zone formatter between time elements and nudge messages instead of importing one feature from another.
- Moved failed-tap/form-feedback and reasoning controls into `features/forms.ts`, and the remaining outside-click/sheet-dispatch hooks into `features/sheets.ts`, even though Task 20's prose only named the larger feature groups. This was required to leave only telemetry in `legacy.ts`.
- Extended the test-only `core/fake-dom.ts` helper (ids, checked state, class-qualified and comma selectors, append/remove/click, document lookup) so the new unit tests reuse one fake DOM, and made `core/test-globals.ts` keep patched globals through awaited test callbacks.

## Open issues

- Engagement and client timing still live in `legacy.ts`; Task 21 owns moving them to `features/telemetry/*.ts`, replacing their privacy source assertions with scoped ESLint rules, and adding the beacon behavior test.
- The Phase 9 Go source-reading tests for theme, push, share, html2canvas, toast, boost, slip modes, layout, and sandbox drawer IDs are still present and green; the remaining Phase 9 task owns the behavior tests (theme cookie and `data-theme`, share copy feedback, bankroll preview sync) and deleting those assertions per `source-test-map.md`.

## Next-phase notes

- `main.ts` initializes the new modules in the former legacy order before `legacy.ts`, so telemetry click listeners still run after the app click handlers. Preserve that when moving telemetry.
- `initSheets(ctx, options)` now accepts `resolveSheetTrigger` and `closeUniversalSearch`; keep wiring `modalTriggerOutsideSearch` and `closeUniversalSearch` from `main.ts`.
- Push logout calls `flushEngagement` through a hook resolved from the `legacy.ts` init result; Task 21 can point it directly at the new telemetry module.
- All new modules expose pure helpers or state factories alongside `init*`, so behavior tests can drive DOM state without duplicating fake element fixtures.

## Commit

feat(client): move remaining non-telemetry features

The browser client now keeps only telemetry in `legacy.ts`, with time, theme, push, share, clipboard, bankroll, boost, forms, slip creation, sandbox toggles, images, service worker, and toast in typed feature modules. Unit coverage now pins each moved concern's guards, math, and DOM outcomes before the Phase 9 behavior suite and Go source-test retirement land.
