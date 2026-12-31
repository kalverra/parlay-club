# Task 6

## Done

- Added `selectState(client, { stage, persona, group })` to `scripts/phone-harness.ts`: it reads `GET /dev/sandbox/info`, posts `/dev/sandbox/stage`, `/dev/sandbox/persona`, and `/groups/switch` only when the state differs, sends `Hx-Request: true` with form bodies, and re-reads info after each change so reissued cookies land in the `CookieClient` jar.
- Resolved the declared group scope to the active stage's group id from `info.scenarios`, validated `info.active.persona` and `info.active.groupId` against the target, and returned a `SelectedState` with the client, a cookie snapshot, info, stage, persona, group scope, group id, and group name.
- Signed-out targets return an empty cookie map for `openPage` while keeping the signed-in jar for the catalog read and any stage switch.
- Added `scripts/phone-harness.test.ts` coverage with a fake sandbox server for all three posts, header and form fields, cookie reissue, unchanged-state skips, drifted active-group correction, persona/group validation failures, signed-out behavior, and invalid targets; also verified the path against a live sandbox.

## Deviations

None.

## Open issues

- `selectState` resolves a group scope to an id through `info.scenarios`, so every persona/group pair must be declared by at least one catalog scenario. Shared `sunday-sandbox` resolves across shared personas, but a solo `me` group for a persona with no catalog entry (such as Ben) fails loudly.
- `phone-review` and `phone-audit` still do not call `selectState`; Task 7 and Phase 6 own that wiring.
- The harness now has its own info fetch for `selectState`, separate from `fetchInfo` in `phone-review.ts`; Task 7 can consolidate if it wants one reuse-aware reader.

## Next-phase notes

- Call `selectState(client, { stage, persona, group })`; pass `selected.cookies` to `openPage`, and use `selected.info` for the post-switch catalog. For a signed-out scenario `selected.cookies` is an empty map even though `client` keeps its session.
- For `--scenario`, find the declaration to learn its `stage`, `persona`, and `group`, call `selectState`, then look the scenario up again in `selected.info.scenarios` for the path resolved against the active stage.
- `selectState` returns `groupId` and `groupName` so the review JSON and audit failure lines can name the resolved group directly.

## Commit

feat(scripts): add selectState to phone harness

Reviews need to move a signed-in sandbox between stages, personas, and groups without trusting fallback group scope. `selectState` now posts the sandbox controls with reissued cookies and validates the active persona and resolved group id before a page opens.
