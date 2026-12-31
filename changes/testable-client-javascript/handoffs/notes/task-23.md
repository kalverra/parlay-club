# Task 23

## Done

- Deleted `web/client/legacy.ts` and `internal/web/client_source_test.go`, along with the remaining Go source-reading tests in `static_test.go`, `layout_test.go`, `slip_modes_test.go`, and `pick_boost_test.go`.
- Added replacements for the last deleted assertions: push success-toast tests in `web/client/features/push.test.ts` and behavior tests for slip play-mode tiles and the sandbox control drawer in `scripts/client-behavior.test.mjs`.
- Pointed `TestMinimumTextSizeFloor` directly at `web/client/**/*.ts` alongside templates and Go source.
- Added `--minify` to `build:client` with no sourcemap; the committed `web/static/app.js` is now one minified line (119,086 bytes).
- Verified client typecheck plus unit tests run in about 1.5 seconds, the 39-test behavior suite passes in 13.4 seconds, and `mise run phone-audit` passes all 162 checks across 27 scenarios.

## Deviations

None.

## Open issues

- Task 24 still owns the final documentation pass and recording the full timing set in the handoff. `changes/testable-client-javascript/source-test-map.md` still describes the retired helper and test mappings; decide whether to keep it as historical context or remove it before close.

## Next-phase notes

- `scripts/client-behavior.test.mjs` now has 39 tests, including the slip play-mode and sandbox-drawer replacements from the source-test map.
- Client unit tests total 216 after adding the push success-toast test. The bundle build is byte-for-byte deterministic across reruns.
- `go test -short ./internal/web/ ./web/` and the phone audit pass with the minified bundle.

## Commit

build(client): minify bundle and drop source tests

The client now lives entirely in typed modules, so the last transitional file and the Go tests that read script text can go. Minifying the committed bundle completes the swap while keeping one hashed script and no new request.
