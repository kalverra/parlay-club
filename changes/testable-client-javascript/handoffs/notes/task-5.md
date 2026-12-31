# Task 5: Convert the script into `legacy.ts` under strict with no `any`, add `main.ts`, wire `build:client` into `web/embed.go`, and prove the bundle is behaviorally identical

## Done

- Converted `web/static/app.js` into `web/client/legacy.ts` under `strict` with no `any`, exported as
  `initLegacy()` from `web/client/main.ts`; the script now imports the core DOM, HTMX, request-kind, and storage
  guards and the duplicate swapped-root, escaper, form lookup, and tap-classification copies were removed.
- Wired `npm --prefix .. run build:client` into `web/embed.go` through `go generate ./...`, rebuilt the committed
  `web/static/app.js` with esbuild, and removed the temporary `web/client/main.ts` guards from `lefthook.yml` and CI.
- Added the behavior harness helpers to `scripts/phone-harness.ts` (`evaluate`, `fill`, `press`, `waitFor`,
  `waitForGone`, `waitForSwap`, `captureNetwork`, `grantClipboard`) and the first `scripts/client-behavior.test.mjs`
  suite covering time formatting on load and after a shell swap, search open/fill/close, and beacon capture.
- Retargeted every Go source-string test to a `clientSource(t)` helper that reads the sorted non-test TypeScript sources
  under `web/client`, updating assertions for the typed signatures and generic query calls.
- Verified `mise run client-behavior` passes its four tests, `mise run phone-audit` passes 162 checks across 27
  scenarios, `go test -short ./...` passes, `go generate ./...` leaves `web/static/app.js` unchanged, and typecheck,
  lint, format, client unit tests, and golangci-lint pass; updated the generated-bundle notes in
  `docs/guides/local-dev.md` and `CONTRIBUTING.md`.

## Deviations

- The Go source-reading tests were retargeted in this task rather than left until Task 6 because `go generate ./...`
  replaces `web/static/app.js` with the esbuild bundle and the per-turn `go test` check reads the retargeted sources.
  Task 6 still owns recording which tests each later phase will delete and what replaces them; the helper and updated
  assertions already landed here.

## Open issues

- Task 6 remains to record the per-test deletion/replacement map; `clientSource(t)` currently lives in both
  `internal/web/client_source_test.go` (package `web_test`) and `internal/web/client_source_internal_test.go`
  (package `web`).
- `.air.toml` still watches only Go, template, and JS/CSS extensions and its pre-command only rebuilds Tailwind, so a
  client edit needs `mise run client-build` or `go generate ./...` while `mise run dev` is running; Phase 10 docs or a
  follow-up should decide whether to watch `web/client/**/*.ts` and exclude the generated `web/static/app.js`.
- `web/client/legacy.ts` is still the transitional home for every concern and the bundle is still unminified; phases
  3 through 10 move the remaining concerns out and minify the output.
- The first behavior suite only covers the initial harness smoke flows; the remaining behavior tests named in the
  design land with their feature phases.

## Next-phase notes

- Harness API for later behavior tests: `evaluate(cdp, expression, awaitPromise?)` is exported; `waitFor` and
  `waitForGone` take JavaScript predicate strings and poll until truthy/falsy; `waitForSwap(cdp, action, predicate?,
  options?)` records `htmx:afterSwap`/`afterSettle`/`oobAfterSwap` counts on the page and waits for `.htmx-request` to
  clear before running an optional predicate; `fill(cdp, selector, value)` dispatches input/change; `press(cdp, key,
  modifiers?)` dispatches keydown/press/keyup on the active element; `captureNetwork(cdp)` records
  `Network.requestWillBeSent` with `waitForRequest` and fetches missing bodies through `Network.getRequestPostData`;
  `grantClipboard(cdp, origin)` grants clipboard read/write.
- Modal work in Phase 3 should replace the local `HtmlFocusable` type and the `HTMLElement` to `HTMLDialogElement`
  casts in `legacy.ts` when moving the lifecycle to `core/modal.ts`; the Go test still pins a single `.showModal()`
  call and the current typed modal signatures.
- Go tests keep slicing the comment markers `// Header search.`, `// Inline term explainers`, `// Edge-fade cues`,
  `// Engagement tracking.`, and `// Client timing telemetry.` in `legacy.ts`; preserve or replace the corresponding
  tests as concerns move.
- `legacy.ts` imports `swappedRoot`, `escapeAttrValue`, `formForEvent`, `isUserGetRequest`, `isUserTapOrWrite`,
  `isRecord`, and `parseJSON` from `web/client/core/**`; keep new shared helpers in `core` rather than adding a second
  copy to a feature module.

## Commit

feat(client): bundle the typed legacy script

The browser client now builds from typed modules under `web/client/` into the committed `web/static/app.js`, so `go generate ./...` catches bundle drift without changing the page contract. A first headless-Chrome behavior suite and harness helpers prove the bundle still runs the critical flows.
