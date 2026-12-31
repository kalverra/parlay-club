## Done

- Updated `CONTRIBUTING.md` with the client source and build workflow, a `Client and gates` section covering pre-commit, pre-push, CI, and `mise run setup`, and the full client task table.
- Updated `docs/guides/local-dev.md` to describe the esbuild bundle and committed generated assets, what hot reload does and does not watch under `web/client/`, the client tasks and gates, and the `Check your work` commands. Raised the guide's line budget from 390 to 410 for the added coverage.
- Recorded final timings on this machine:
  - `mise run client-typecheck`: 1.06s
  - `mise run client-test`: 0.65s, 216 tests passing (typecheck plus tests together about 1.7s)
  - `mise run client-lint`: 2.28s
  - `mise run client-behavior`: 12.98s, 39 tests passing
  - `mise run phone-audit`: 19.98s, 162 checks passing across 27 scenarios
  - `mise run tooling-typecheck`: 0.67s; `mise run tooling-test`: 0.42s, 66 tests passing; `mise run tooling-lint`: 1.41s
- Verified `good-vibes docs lint` has 0 errors and `rumdl check` passes on both edited files.

## Deviations

- Corrected the guide's claim that Air runs `go generate ./...` before every build. `.air.toml` only regenerates Tailwind CSS, and `web/client/` is not watched, so the guide now documents running `mise run client-build` or `go generate ./...` after client edits instead of changing Air's behavior.

## Open issues

- `changes/testable-client-javascript/source-test-map.md` still describes the retired `clientSource` helper and test mappings; it remains change-history material and will be removed with the change folder at close.
- Other living docs still refer to `web/static/app.js` as the client source (for example concepts and reference pages). This task intentionally scoped documentation edits to the two named files.

## Next-phase notes

- No client source or bundle changed in this task, so `web/static/app.js` drift and the client checks are unaffected.
- Close-out can fold the client build and gate workflow into the ADR next to the existing toolchain decisions.

## Commit

docs: document client build, tasks, and gates

The client toolchain and its hooks and CI gates landed across phases without one place telling contributors how to build the bundle or which checks run where. Describe the build and gates in the contributing and local-dev guides, and record the final verification timings.
