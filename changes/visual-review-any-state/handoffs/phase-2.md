# Phase 2: Phase 2: Publish the scenario catalog

## Done

### Task 4: Add `internal/sandbox/review.go` with the `ReviewScenario` type, the first catalog, and…

- Added `internal/sandbox/review.go` with `ReviewScenario`, `ErrReviewTarget`, `ReviewScenarios`, and
  `ResolveScenarios(ctx, store, seed, stage)`.
- Declared the first 25-scenario catalog across `morning`, `early-loss`, `all-clear`, and `sunday-complete`,
  covering the shared, solo, outsider, history, research, signed-out, live, and settled states in the design table.
- Resolved scenario groups and paths from the live store and seed for `week`, current/history/draft slips, pick
  views, fixed routes, research fixtures, share tokens, and signed-out pages without hand-written row IDs.
- Added `internal/sandbox/review_test.go` for the catalog shape, named resolution failures, and full resolution of
  every target against the seeded morning sandbox including history and share tokens.

### Task 5: Publish `scenarios` and `active` from `GET /dev/sandbox/info` with paths and groups…

- `GET /dev/sandbox/info` now publishes `scenarios` resolved through `sandbox.ResolveScenarios` for the active stage, plus `active` with the signed-in sandbox persona and the request's active group id and name; an unresolvable scenario answers 500 with the named error, and `fixtures` is unchanged.
- Extended `SandboxInfo` and `parseSandboxInfo` in `scripts/phone-harness.ts` with `scenarios` and `active`, including measurement-block validation, and updated the info fixtures and guard tests in `scripts/phone-harness.test.ts` and `scripts/phone-review.test.ts`.
- Extended `cmd/server/sandbox_test.go` to cover the new fields, active persona and group changes, resolution of every scenario declared in each of the four stages, and the 500 answer when the catalog cannot resolve.

## Deviations

### Task 4

- Added `node_modules/` to the `.golangci.yaml` linter and formatter exclusions because the npm toolchain ships
  third-party Go source (`flatted`) that otherwise fails `golangci-lint run ./...`.

## Open issues

### Task 4

- `GET /dev/sandbox/info` does not publish `scenarios` or `active` yet; the next task owns that route change and the
  Go route tests.
- Resolving the `share` target calls `EnsureSlipShareToken`, so the info route will lazily create the shared slip's
  share token on its first catalog read.

### Task 5

- `parseSandboxInfo` now requires `scenarios` and `active`, so an older sandbox server or any test stub without those fields fails the guard loudly.
- The docs still do not describe the scenario catalog, resolved info fields, or new flags; Phase 3 and Phase 6 own those doc updates.

## Next-phase notes

### Task 4

- `ResolveScenarios` returns all 25 declarations for every active stage, with `GroupID`, `GroupName`, and `Path`
  filled from data for that stage. The declared `Stage` remains on each scenario so the harness can decide when to
  post a stage switch.
- After a restart with an empty `r.seed`, resolvers fall back to the store for personas, groups, and the current
  week; they do not require the in-memory seed except as a fallback for IDs.
- `research:wide` is the catalog target for the `research-wide-markets` scenario and fixture; `research:wide-markets`
  is accepted as an alias.
- Extend `SandboxInfo` and `parseSandboxInfo` in `scripts/phone-harness.ts` with `scenarios` and `active` in the same
  task that adds them to the Go response.

### Task 5

- `info.active` is `{ persona, groupId, groupName }`; `selectState` can validate the scenario with `info.active.persona` and `info.active.groupId`.
- The info route returns all 25 scenario declarations in every stage, each keeping its declared `stage` while `groupId`, `groupName`, and `path` resolve against the current stage's data. The harness should switch stages using each scenario's declared `stage`.
- Parsed scenario `blocks` are typed as `MeasurementBlock[]` and `actions` as `string[]`; invalid block names fail the guard.
- Reading the catalog creates the current shared slip's share token on first resolution because the `share` scenario ensures one.

## Files touched

- `.golangci.yaml`
- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `internal/sandbox/review.go`
- `internal/sandbox/review_test.go`
- `scripts/phone-harness.test.ts`
- `scripts/phone-harness.ts`
- `scripts/phone-review.test.ts`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: mod 0s, lint reused, test reused, betterleaks 100ms; skipped: gv-fix (no matching files), generate (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 2
