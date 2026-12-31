# Phase 6 fix: Share test globals and prove pane scroll restore

## Done

- Extracted `restoreDescriptor` and `withGlobals` into `web/client/core/test-globals.ts` and imported them from every
  client test file, deleting the local copies; `terms.test.ts` now uses the shared `withGlobals`.
- Reworked "scroll and open-state survive pick swaps" to run on a `lg`-wide viewport and assert that a freshly swapped
  `[data-keep-scroll]` pane (`#pick-slate`) keeps its `scrollTop` alongside the open disclosure restore.
- Verified the client unit suite, typecheck, lint, formatting, the full browser behavior suite, and `go test -short
  ./internal/web/ ./web/`; the client bundle checksum stays unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- New client test files should import `withGlobals` and `restoreDescriptor` from `web/client/core/test-globals.ts`
  rather than defining local copies.
- `openScenario` takes an optional viewport third argument and `openDraftPick` accepts `{ viewport }`; use the desktop
  viewport when a behavior test needs a constrained scrolling `[data-keep-scroll]` pane. `#pick-slate` scrolls at `lg`
  in the draft pick scenario, while `#pick-detail` fits without overflow there.

## Commit

test(client): share globals, assert scroll restore

The behavior test only proved window scroll happened to stay put, which HTMX and the browser preserve without the
restore code. Sharing the global swap helper removes duplicated test plumbing, and swapping a scrollable pane at a
desktop viewport now fails if the client does not restore its `scrollTop`.
