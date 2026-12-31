# Phase 3: Phase 3: Select state in a review

## Done

### Task 6: Add `selectState` to `scripts/phone-harness.ts` with the stage post, the persona post…

- Added `selectState(client, { stage, persona, group })` to `scripts/phone-harness.ts`: it reads `GET /dev/sandbox/info`, posts `/dev/sandbox/stage`, `/dev/sandbox/persona`, and `/groups/switch` only when the state differs, sends `Hx-Request: true` with form bodies, and re-reads info after each change so reissued cookies land in the `CookieClient` jar.
- Resolved the declared group scope to the active stage's group id from `info.scenarios`, validated `info.active.persona` and `info.active.groupId` against the target, and returned a `SelectedState` with the client, a cookie snapshot, info, stage, persona, group scope, group id, and group name.
- Signed-out targets return an empty cookie map for `openPage` while keeping the signed-in jar for the catalog read and any stage switch.
- Added `scripts/phone-harness.test.ts` coverage with a fake sandbox server for all three posts, header and form fields, cookie reissue, unchanged-state skips, drifted active-group correction, persona/group validation failures, signed-out behavior, and invalid targets; also verified the path against a live sandbox.

### Task 7: Add `--scenario`, `--stage`, `--persona`, and `--group` to `scripts/phone-review.ts`…

- Added `--scenario`, `--stage`, `--persona`, and `--group` to `scripts/phone-review.ts`, with `--scenario` selecting the catalog declaration's stage, persona, and group, and route/fixture reviews overriding the sandbox's current state through `selectState`.
- Printed the resolved scenario, stage, persona, group, and group id in both the JSON payload and stderr summary, and passed the selected cookie snapshot to `openPage` so signed-out scenarios open with no cookies.
- Refused `--stage`, `--persona`, and `--group` when combined with `--scenario`, validated stage and group names, and let `--reuse` accept any sandbox stage while keeping the sandbox-server and stale-build checks.
- Applied a scenario's declared measurement blocks, actions, provenance, and note, and used the post-switch catalog's resolved path for the page open.
- Updated `docs/guides/local-dev.md` and `docs/reference/sandbox-replay.md` for the scenario catalog, state overrides, JSON fields, and `--reuse` behavior; added unit tests for flag parsing, refusal rules, scenario lookup, and route-state resolution, and verified `week-solo`, `week-shared`, `share-signed-out`, and a route override against a live sandbox.

### Task 8: Document the scenario catalog and the new flags in `docs/guides/local-dev.md` and…

- Documented the `GET /dev/sandbox/info` review scenario catalog in `docs/reference/sandbox-replay.md`: response fields, `scenarios` and `active` shapes, target resolvers, all 25 declared scenarios, signed-out behavior, and resolution failures.
- Documented `phone-review` state selection in both docs: `--scenario`, `--stage`, `--persona`, and `--group`, how scenario blocks and actions apply, how stage/persona/group switches and `active` validation work, and `--reuse` accepting any stage while refusing non-sandbox or stale servers.
- Linked `docs/guides/local-dev.md` to the catalog reference, recorded that signed-out scenarios open with no cookies, and added the scenario catalog and info-route test coverage to the sandbox reference.
- `good-vibes docs lint` reports 0 errors and `rumdl check` passes on both docs.

### Phase review fix

- `routeStateTarget` now derives the group scope for an explicit `--persona` from that persona's catalog scenarios, accepting a single declared group and failing with `pass --group sunday-sandbox or --group me` when the persona declares none or more than one.
- The active group id is used only as the default when `--persona` is absent, so a route review can no longer pair one persona with another persona's group scope.
- Documented the persona-to-group default rule in `docs/guides/local-dev.md`.
- Added `routeStateTarget` tests for `--persona` with a single declared group, an ambiguous persona, and a persona with no declared scenario.

## Deviations

None.

## Open issues

### Task 6

- `selectState` resolves a group scope to an id through `info.scenarios`, so every persona/group pair must be declared by at least one catalog scenario. Shared `sunday-sandbox` resolves across shared personas, but a solo `me` group for a persona with no catalog entry (such as Ben) fails loudly.
- `phone-review` and `phone-audit` still do not call `selectState`; Task 7 and Phase 6 own that wiring.
- The harness now has its own info fetch for `selectState`, separate from `fetchInfo` in `phone-review.ts`; Task 7 can consolidate if it wants one reuse-aware reader.

### Task 7

- Route and fixture reviews without `--group` derive the group scope from the active group's matching catalog scenario rather than hard-coding `sunday-sandbox`; after a fresh sign-in as Ada that is currently `me`.

### Task 8

- `docs/reference/sandbox-replay.md` and `docs/guides/local-dev.md` do not yet document `--full-page` / `pageHeight` / `fullPage` (Phase 4), the layout rules and allowances (Phase 5), or the catalog-driven audit flags (Phase 6).

## Next-phase notes

### Task 6

- Call `selectState(client, { stage, persona, group })`; pass `selected.cookies` to `openPage`, and use `selected.info` for the post-switch catalog. For a signed-out scenario `selected.cookies` is an empty map even though `client` keeps its session.
- For `--scenario`, find the declaration to learn its `stage`, `persona`, and `group`, call `selectState`, then look the scenario up again in `selected.info.scenarios` for the path resolved against the active stage.
- `selectState` returns `groupId` and `groupName` so the review JSON and audit failure lines can name the resolved group directly.

### Task 7

- Phase 4 can add `--full-page` and `pageHeight`/`fullPage` to the payload and summary built here.
- Phase 6 can reuse the same `findScenario`, target resolution, and `selectState` flow for the audit, grouping scenarios by stage, persona, and group.

### Task 8

- Phase 4 should add `--full-page` and the `pageHeight`/`fullPage` JSON and summary fields to `docs/guides/local-dev.md`.
- Phase 6 should update the enforcement section of `docs/concepts/phone-ui.md` for the scenario-driven audit, layout rules, and allowances as its task already requires.

### Phase review fix

- `routeStateTarget` now uses catalog declarations for persona defaults; any later phase that changes the catalog's persona/group coverage should keep those unit tests in step.

## Files touched

- `docs/guides/local-dev.md`
- `docs/llms.txt`
- `docs/reference/sandbox-replay.md`
- `scripts/phone-harness.test.ts`
- `scripts/phone-harness.ts`
- `scripts/phone-review.test.ts`
- `scripts/phone-review.ts`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, task-8, phase-3-review-2
- Verify: verify passed: gv-fix changed: docs/guides/local-dev.md, betterleaks 0s; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
