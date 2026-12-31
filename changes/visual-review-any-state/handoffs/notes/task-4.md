# Task 4: Add the sandbox phone review scenario catalog and resolvers

## Done

- Added `internal/sandbox/review.go` with `ReviewScenario`, `ErrReviewTarget`, `ReviewScenarios`, and
  `ResolveScenarios(ctx, store, seed, stage)`.
- Declared the first 25-scenario catalog across `morning`, `early-loss`, `all-clear`, and `sunday-complete`,
  covering the shared, solo, outsider, history, research, signed-out, live, and settled states in the design table.
- Resolved scenario groups and paths from the live store and seed for `week`, current/history/draft slips, pick
  views, fixed routes, research fixtures, share tokens, and signed-out pages without hand-written row IDs.
- Added `internal/sandbox/review_test.go` for the catalog shape, named resolution failures, and full resolution of
  every target against the seeded morning sandbox including history and share tokens.

## Deviations

- Added `node_modules/` to the `.golangci.yaml` linter and formatter exclusions because the npm toolchain ships
  third-party Go source (`flatted`) that otherwise fails `golangci-lint run ./...`.

## Open issues

- `GET /dev/sandbox/info` does not publish `scenarios` or `active` yet; the next task owns that route change and the
  Go route tests.
- Resolving the `share` target calls `EnsureSlipShareToken`, so the info route will lazily create the shared slip's
  share token on its first catalog read.

## Next-phase notes

- `ResolveScenarios` returns all 25 declarations for every active stage, with `GroupID`, `GroupName`, and `Path`
  filled from data for that stage. The declared `Stage` remains on each scenario so the harness can decide when to
  post a stage switch.
- After a restart with an empty `r.seed`, resolvers fall back to the store for personas, groups, and the current
  week; they do not require the in-memory seed except as a fallback for IDs.
- `research:wide` is the catalog target for the `research-wide-markets` scenario and fixture; `research:wide-markets`
  is accepted as an alias.
- Extend `SandboxInfo` and `parseSandboxInfo` in `scripts/phone-harness.ts` with `scenarios` and `active` in the same
  task that adds them to the Go response.

## Commit

feat(sandbox): add phone review scenario catalog

The sandbox now names the phone review states it can publish and resolves each scenario's group and path from its live seed and store, so the review and audit commands can stop depending on hand-written IDs and regex discovery. A missing persona, group, slip, history result, game, or fixture fails loudly with the scenario name.
