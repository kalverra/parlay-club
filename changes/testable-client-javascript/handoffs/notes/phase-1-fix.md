# Phase 1 fix: Extend the toolchain to the client source

## Done

- Guarded the CI `client` job's build and drift steps with `test ! -f web/client/main.ts ||`, matching the pre-commit
  fixer, so the pipeline stays green until Phase 2 adds `main.ts`; the removal is tracked in this note's
  "Next-phase notes".
- Added a non-test `web/client/**/*.ts` ESLint override that bans the Node globals `process`, `Buffer`, and `require`
  plus `node:*` imports, so browser sources cannot rely on Node types that `@types/node` exposes.
- Exercised the new gates through `good-vibes verify`: `client-deps` passed in 1.1s, `client-typecheck` in 700ms, and
  `client-test` in 500ms; the remaining checks all passed as well.
- Verified `client-lint` and `client-format` pass, and that a probe using `process`, `Buffer`, `require`, and `node:fs`
  fails the new ESLint rules.

## Deviations

- Left `design.md` unchanged because tasks must not be reworded; the temporary CI and hook guard removal is tracked
  only in this note's "Next-phase notes", which names both guard sites.

## Open issues

- `client-build` and the CI build and drift steps still target `web/client/main.ts`, which arrives in Phase 2; the
  guards keep them green until then.
- `client-behavior` still targets `scripts/client-behavior.test.mjs`, which also arrives in Phase 2.

## Next-phase notes

- Remove the temporary `test ! -f web/client/main.ts` guards from `lefthook.yml` and `.github/workflows/ci.yml` when
  `main.ts` lands.
- Client unit tests may keep using `node:*` imports; browser modules under `web/client/**/*.ts` (excluding
  `*.test.ts`) now fail lint on `process`, `Buffer`, `require`, and `node:*`.

## Commit

fix(client): guard CI build and ban Node globals

CI must stay green before `main.ts` exists, and browser modules must not pick up Node globals from the shared TypeScript types. Guarding the build steps and restricting Node identifiers keeps the new gates honest without stalling Phase 1.
