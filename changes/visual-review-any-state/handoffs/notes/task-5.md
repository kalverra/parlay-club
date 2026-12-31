# Task 5

## Done

- `GET /dev/sandbox/info` now publishes `scenarios` resolved through `sandbox.ResolveScenarios` for the active stage, plus `active` with the signed-in sandbox persona and the request's active group id and name; an unresolvable scenario answers 500 with the named error, and `fixtures` is unchanged.
- Extended `SandboxInfo` and `parseSandboxInfo` in `scripts/phone-harness.ts` with `scenarios` and `active`, including measurement-block validation, and updated the info fixtures and guard tests in `scripts/phone-harness.test.ts` and `scripts/phone-review.test.ts`.
- Extended `cmd/server/sandbox_test.go` to cover the new fields, active persona and group changes, resolution of every scenario declared in each of the four stages, and the 500 answer when the catalog cannot resolve.

## Deviations

None.

## Open issues

- `parseSandboxInfo` now requires `scenarios` and `active`, so an older sandbox server or any test stub without those fields fails the guard loudly.
- The docs still do not describe the scenario catalog, resolved info fields, or new flags; Phase 3 and Phase 6 own those doc updates.

## Next-phase notes

- `info.active` is `{ persona, groupId, groupName }`; `selectState` can validate the scenario with `info.active.persona` and `info.active.groupId`.
- The info route returns all 25 scenario declarations in every stage, each keeping its declared `stage` while `groupId`, `groupName`, and `path` resolve against the current stage's data. The harness should switch stages using each scenario's declared `stage`.
- Parsed scenario `blocks` are typed as `MeasurementBlock[]` and `actions` as `string[]`; invalid block names fail the guard.
- Reading the catalog creates the current shared slip's share token on first resolution because the `share` scenario ensures one.

## Commit

feat(sandbox): publish scenarios and active state

Phone review needs a catalog of named states and the browser's actual persona and group to catch drifted group scope. The info route now resolves every scenario against the live seed and store and fails loudly when a declaration cannot resolve.
