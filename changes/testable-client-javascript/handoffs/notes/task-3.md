# Task 3: Add the client placeholder and document the commands

## Done

- Added `web/client/placeholder.ts` and `web/client/placeholder.test.ts` so the client TypeScript project has an input and
  `node --test` runs a `.ts` test directly through Node's type stripping.
- Verified `client-typecheck`, `client-lint`, `client-format`, and `client-test` pass; combined typecheck plus unit tests
  took about 0.73s wall. A `good-vibes verify` run executed `client-deps` (passed, 1.1s), `client-typecheck` (passed,
  700ms), and `client-test` (passed, 500ms).
- Documented the client commands in `CONTRIBUTING.md` and `docs/guides/local-dev.md`, and trimmed the local-dev guide to
  stay within its 390-line budget.

## Deviations

None.

## Open issues

- `client-build` still targets `web/client/main.ts`, which arrives in Phase 2; `client-behavior` targets
  `scripts/client-behavior.test.mjs`, which also arrives in Phase 2.

## Next-phase notes

- Replace the placeholder with the real client modules and add `main.ts` so `build:client` has an entry point.
- Keep client unit tests importing `.ts` files; Node 24 type stripping runs them without a build step.
- The local-dev guide is at its 390-line budget, so later documentation additions should replace lines or move detail to a
  reference doc.

## Commit

feat(client): add placeholder module and document client commands

Prove the new client TypeScript project type-checks and runs its unit tests under Node before the real client modules land.
