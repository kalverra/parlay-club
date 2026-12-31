# Phase 1: Phase 1: Extend the toolchain to the client source

## Done

### Task 1: Add esbuild as a dev dependency, `tsconfig.client.json` to the solution…

- Pinned `esbuild@0.28.2` as an exact dev dependency and refreshed `package-lock.json`.
- Added `tsconfig.client.json` for `web/client/**/*.ts` under `strict`, `erasableSyntaxOnly`,
  `allowImportingTsExtensions`, and DOM/ES2020 libs, and referenced it from the solution `tsconfig.json`.
- Opened ESLint to `web/client/**/*.ts` with an override pointing at `tsconfig.client.json`, while ignoring the other
  `web/` trees (`static`, `templates`, `tailwind`, and `sw.js`).
- Added the `client-install`, `client-typecheck`, `client-lint`, `client-format`, `client-test`, `client-build`, and
  `client-behavior` tasks to `mise.toml`, backed by root npm scripts (`typecheck:client`, `lint:client`,
  `format:client`, `format:check:client`, `test:client`, `build:client`).
- Extended the root format/format-check lists to cover `tsconfig.client.json`; verified `tooling-deps`,
  `tooling-typecheck`, and `tooling-test` pass.

### Task 2: Wire the client gates: the `client-deps`, `client-typecheck`, and `client-test` checks…

- Added `client-deps`, `client-typecheck`, and `client-test` checks to `good-vibes.toml` before `generate`, with paths
  covering `web/client/**/*.ts` and the toolchain configs.
- Added pre-commit `prettier-client`, `eslint-client`, and `client-build` fixers to the sequential group in
  `lefthook.yml`, plus pre-push `client-typecheck`, `client-lint`, and `client-test` jobs.
- Added a CI `client` job with Node, npm cache, install, typecheck, lint, format check, unit tests, build, and a
  `git diff --exit-code web/static/app.js` drift check; wired it into the `ci` aggregate job and change detection.
- Updated the CI `lint` job to install Node and run `mise run client-install` before `go generate ./...`.
- Extended the `generate` check paths with `web/client/**` and `web/static/app.js` so the future client build is
  triggered by its sources; verified `actionlint` and `lefthook validate` pass.

### Task 3: Add one placeholder module with a unit test to prove the client project type-checks and…

- Added `web/client/placeholder.ts` and `web/client/placeholder.test.ts` so the client TypeScript project has an input and
  `node --test` runs a `.ts` test directly through Node's type stripping.
- Verified `client-typecheck`, `client-lint`, `client-format`, and `client-test` pass; combined typecheck plus unit tests
  took about 0.73s wall. A `good-vibes verify` run executed `client-deps` (passed, 1.1s), `client-typecheck` (passed,
  700ms), and `client-test` (passed, 500ms).
- Documented the client commands in `CONTRIBUTING.md` and `docs/guides/local-dev.md`, and trimmed the local-dev guide to
  stay within its 390-line budget.

### Phase review fix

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

### Task 2

- The pre-commit `client-build` fixer runs `test ! -f web/client/main.ts || mise run client-build`. The build entry
  point does not exist until Phase 2, and without the guard staging the Phase 1 placeholder would fail the hook on a
  missing `main.ts`. Once `main.ts` lands in Phase 2 the guard always passes and the build runs normally.

### Phase review fix

- Left `design.md` unchanged because tasks must not be reworded; the temporary CI and hook guard removal is tracked
  only in this note's "Next-phase notes", which names both guard sites.

## Open issues

### Task 1

- `mise run client-typecheck` currently exits with TS18003 because no `web/client/**/*.ts` input exists yet; the
  placeholder module arrives in the last Phase 1 task.
- `client-build` targets `web/client/main.ts` and `client-behavior` targets `scripts/client-behavior.test.mjs`; both
  targets land in Phase 2.
- Client gates are not wired into `good-vibes.toml`, `lefthook.yml`, or CI yet; that is the next Phase 1 task.

### Task 2

- `mise run client-typecheck` still exits with TS18003 until the placeholder module lands in the next Phase 1 task, so
  the new CI `client` job will fail until then.
- The new `client-build` CI step and hook target `web/client/main.ts`, which arrives in Phase 2.

### Task 3

- `client-build` still targets `web/client/main.ts`, which arrives in Phase 2; `client-behavior` targets
  `scripts/client-behavior.test.mjs`, which also arrives in Phase 2.

### Phase review fix

- `client-build` and the CI build and drift steps still target `web/client/main.ts`, which arrives in Phase 2; the
  guards keep them green until then.
- `client-behavior` still targets `scripts/client-behavior.test.mjs`, which also arrives in Phase 2.

## Next-phase notes

### Task 1

- npm scripts to call from gates: `typecheck:client`, `lint:client`, `format:check:client`, `test:client`,
  `build:client`.
- The `client-deps` check should include `tsconfig.client.json` and `web/client/**/*.ts` in its paths, and the client
  lint/typecheck checks need those paths too.
- `lint:client` and `format:check:client` pass cleanly with no inputs via `--no-error-on-unmatched-pattern`;
  `test:client` runs `node --test "web/client/**/*.test.ts"`.
- `build:client` emits an unminified IIFE targeting es2020 to `web/static/app.js`; minification stays deferred to the
  final phase.

### Task 2

- Put the placeholder module and its test under `web/client/` so `client-typecheck`, `client-test`, and the CI `client`
  job have an input.
- When `build:client` is wired into `web/embed.go`, `good-vibes.toml` already includes `web/client/**` and
  `web/static/app.js` in the `generate` paths, and the CI `lint` job already has Node and `npm ci` installed.
- `mise run client-test` exits 0 with zero tests when no `*.test.ts` files exist yet; `mise run client-format` also
  passes with no inputs.

### Task 3

- Replace the placeholder with the real client modules and add `main.ts` so `build:client` has an entry point.
- Keep client unit tests importing `.ts` files; Node 24 type stripping runs them without a build step.
- The local-dev guide is at its 390-line budget, so later documentation additions should replace lines or move detail to a
  reference doc.

### Phase review fix

- Remove the temporary `test ! -f web/client/main.ts` guards from `lefthook.yml` and `.github/workflows/ci.yml` when
  `main.ts` lands.
- Client unit tests may keep using `node:*` imports; browser modules under `web/client/**/*.ts` (excluding
  `*.test.ts`) now fail lint on `process`, `Buffer`, `require`, and `node:*`.

## Files touched

- `.github/workflows/ci.yml`
- `CONTRIBUTING.md`
- `docs/guides/local-dev.md`
- `eslint.config.js`
- `good-vibes.toml`
- `lefthook.yml`
- `mise.toml`
- `package-lock.json`
- `package.json`
- `tsconfig.client.json`
- `tsconfig.json`
- `web/client/placeholder.test.ts`
- `web/client/placeholder.ts`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3, phase-1-review-2, phase-1-review-3
- Verify: verify passed: gv-fix reused, tooling-deps reused, tooling-typecheck reused, tooling-test reused, test reused, betterleaks reused, actionlint reused; skipped: generate (no matching files), mod (no matching files), lint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 3 of 3; verify failures: 0
