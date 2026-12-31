# Phase 10: Phase 10: Finish the swap

## Done

### Task 23: Delete `legacy.ts`, minify the bundle with no sourcemap, remove the source-reading…

- Deleted `web/client/legacy.ts` and `internal/web/client_source_test.go`, along with the remaining Go source-reading tests in `static_test.go`, `layout_test.go`, `slip_modes_test.go`, and `pick_boost_test.go`.
- Added replacements for the last deleted assertions: push success-toast tests in `web/client/features/push.test.ts` and behavior tests for slip play-mode tiles and the sandbox control drawer in `scripts/client-behavior.test.mjs`.
- Pointed `TestMinimumTextSizeFloor` directly at `web/client/**/*.ts` alongside templates and Go source.
- Added `--minify` to `build:client` with no sourcemap; the committed `web/static/app.js` is now one minified line (119,086 bytes).
- Verified client typecheck plus unit tests run in about 1.5 seconds, the 39-test behavior suite passes in 13.4 seconds, and `mise run phone-audit` passes all 162 checks across 27 scenarios.

### Task 24: Update `docs/guides/local-dev.md` and `CONTRIBUTING.md` to describe the client build…

- Updated `CONTRIBUTING.md` with the client source and build workflow and a `Client and gates` section covering pre-commit, pre-push, CI, and `mise run setup`.
- Updated `docs/guides/local-dev.md` to describe the esbuild bundle and committed generated assets, what hot reload does and does not watch under `web/client/`, the client tasks and gates, and the `Check your work` commands. Raised the guide's line budget from 390 to 410 for the added coverage.
- Recorded final timings on this machine:
  - `mise run client-typecheck`: 1.06s
  - `mise run client-test`: 0.65s, 216 tests passing (typecheck plus tests together about 1.7s)
  - `mise run client-lint`: 2.28s
  - `mise run client-behavior`: 12.98s, 39 tests passing
  - `mise run phone-audit`: 19.98s, 162 checks passing across 27 scenarios
  - `mise run tooling-typecheck`: 0.67s; `mise run tooling-test`: 0.42s, 66 tests passing; `mise run tooling-lint`: 1.41s
- Verified `good-vibes docs lint` has 0 errors and `rumdl check` passes on both edited files.

### Phase review fix

- Corrected the pre-push gate description in `CONTRIBUTING.md` and `docs/guides/local-dev.md` to name the real jobs: `go test -short ./...`, the tooling typecheck and unit tests, and the client typecheck, lint, and unit tests.
- Removed the inaccurate claim that Task 24 added the full client task table from `changes/testable-client-javascript/handoffs/notes/task-24.md`.
- Dropped the brittle `body?.textContent?.includes("Stage")` assertion from the sandbox drawer behavior test in `scripts/client-behavior.test.mjs`; the `[data-sandbox-phone-toggle]` hook already proves the fetched controls rendered.

## Deviations

### Task 24

- Corrected the guide's claim that Air runs `go generate ./...` before every build. `.air.toml` only regenerates Tailwind CSS, and `web/client/` is not watched, so the guide now documents running `mise run client-build` or `go generate ./...` after client edits instead of changing Air's behavior.

## Open issues

### Task 23

- Task 24 still owns the final documentation pass and recording the full timing set in the handoff. `changes/testable-client-javascript/source-test-map.md` still describes the retired helper and test mappings; decide whether to keep it as historical context or remove it before close.

### Task 24

- `changes/testable-client-javascript/source-test-map.md` still describes the retired `clientSource` helper and test mappings; it remains change-history material and will be removed with the change folder at close.
- Other living docs still refer to `web/static/app.js` as the client source (for example concepts and reference pages). This task intentionally scoped documentation edits to the two named files.

## Next-phase notes

### Task 23

- `scripts/client-behavior.test.mjs` now has 39 tests, including the slip play-mode and sandbox-drawer replacements from the source-test map.
- Client unit tests total 216 after adding the push success-toast test. The bundle build is byte-for-byte deterministic across reruns.
- `go test -short ./internal/web/ ./web/` and the phone audit pass with the minified bundle.

### Task 24

- No client source or bundle changed in this task, so `web/static/app.js` drift and the client checks are unaffected.
- Close-out can fold the client build and gate workflow into the ADR next to the existing toolchain decisions.

### Phase review fix

- Documentation edits pass `rumdl check` and `good-vibes docs lint`; `scripts/client-behavior.test.mjs` passes Prettier and `node --check`.

## Files touched

- `CONTRIBUTING.md`
- `docs/guides/local-dev.md`
- `internal/web/client_source_test.go`
- `internal/web/layout_test.go`
- `internal/web/pick_boost_test.go`
- `internal/web/slip_modes_test.go`
- `internal/web/static_test.go`
- `package.json`
- `scripts/client-behavior.test.mjs`
- `web/client/features/push.test.ts`
- `web/client/legacy.ts`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-23, task-24, phase-10-review-2
- Verify: verify passed: gv-fix 100ms, tooling-deps reused, tooling-typecheck reused, tooling-test reused, generate reused, mod reused, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
