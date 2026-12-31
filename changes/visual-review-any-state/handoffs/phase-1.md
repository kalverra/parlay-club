# Phase 1: Phase 1: Move the tooling to TypeScript

## Done

### Task 1: Stand up the toolchain: root `package.json`, lockfile, `tsconfig.json` with…

- Added root `package.json` with exact dev dependencies (`typescript`, `eslint`, `typescript-eslint`, `@eslint/js`,
  `prettier`, `@types/node`), npm scripts, and `package-lock.json`; pinned Node `24.22.2` in `mise.toml`.
- Added `tsconfig.json` solution references, strict `tsconfig.scripts.json` with `erasableSyntaxOnly` and
  `allowImportingTsExtensions`, ESLint flat config with type-aware `recommendedTypeChecked`, and Prettier config at 120
  columns.
- Added `tooling-install`, `tooling-typecheck`, `tooling-lint`, `tooling-format`, and `tooling-test` mise tasks,
  `npm ci` after `lefthook install` in `mise run setup`, and pre-commit Prettier/ESLint plus pre-push typecheck/test
  jobs.
- Added the CI `tooling` job with pinned Node, npm cache keyed on `package-lock.json`, `mise run tooling-install`,
  typecheck, lint, format check, and tests; added `tooling-deps`, `tooling-typecheck`, and `tooling-test` fast checks
  in `good-vibes.toml`.
- Ignored `node_modules/` in `.gitignore` and `.dockerignore`.

### Task 2: Convert `phone-harness`, `phone-audit`, and `phone-review` to `.ts` with explicit `.ts`…

- Converted `scripts/phone-harness.ts`, `scripts/phone-audit.ts`, and `scripts/phone-review.ts` from `.mjs` with explicit
  `.ts` imports, keeping zero runtime dependencies and running directly under Node's type stripping.
- Added a typed DevTools method and event map covering every harness call, plus typed sandbox handles, cookie client,
  viewport, route, action, and clip shapes.
- Added loud runtime guards `parseSandboxInfo` for `GET /dev/sandbox/info` and `parsePageMeasurement` for every
  `measure` result, including all block shapes.
- Pointed the `phone-audit` and `phone-review` mise tasks at the `.ts` files, removed the temporary
  `scripts/tooling.d.ts` placeholder, and exported review helpers with a direct-invocation guard for the next task's
  tests.
- Verified parity against the pre-conversion scripts: both audits print the same 96-check pass line, and both review
  commands produce identical JSON for `/build` at compact width.

### Task 3: Add `scripts/phone-harness.test.ts` and `scripts/phone-review.test.ts` for option…

- Added `scripts/phone-harness.test.ts` covering DevTools message dispatch, the cookie jar (including a live request),
  clip rounding and errors, and the sandbox-info and page-measurement guards.
- Added `scripts/phone-review.test.ts` covering review and audit flag parsing, base URL normalization, route-screen
  naming, freshness resolution, and the sandbox info response guard.
- Added optional socket injection to `CDP` so dispatch tests use a fake socket without opening a browser connection.
- Proved the converted audit matches the pre-conversion `.mjs` script on the same commit: both exit `0` and print the
  identical `phone-audit: 96 checks passed across 16 routes, 3 viewports, and themes paper-turf, almanac` line with no
  stderr diff.
- Updated `docs/guides/local-dev.md`, `CONTRIBUTING.md`, and the stale `.mjs` path references in
  `docs/concepts/phone-ui.md` for the Node 24 pin, `npm ci` in setup, and the tooling commands.

### Phase review fix

- Raised the harness's runtime Node guard to match the Node 24 pin and the converted `.ts` entry points, and updated its
  error message.
- Changed the lefthook Prettier and ESLint jobs to run the installed `node_modules/.bin` binaries through `mise exec`,
  so a missing install fails loudly instead of letting `npx` fetch another version.
- Made `Action` a discriminated union of `wait`, `click`, and `scroll`, added `parseAction` with unit tests, and
  switched `act` on `action.kind` with an exhaustive `never` default.
- Added a `MeasurementBlock` union for `Route.blocks`, `MeasureOptions.blocks`, `blocksFor`, and `measureExpression`,
  and dropped the untyped cast in `validate`.
- Removed the stray shebangs from both test files.

## Deviations

### Task 1

- Added a temporary `scripts/tooling.d.ts` placeholder so `tsc` has an input file before Task 2 converts the scripts
  from `.mjs` to `.ts`.

### Task 2

- None.

### Task 3

- The task named only `local-dev.md` and `CONTRIBUTING.md`, but `docs/concepts/phone-ui.md` still named the removed
  `.mjs` scripts, so its two path references were corrected to `.ts` to keep `good-vibes docs lint` from reporting
  missing paths. The catalog and rule descriptions in that section remain for Phase 6.

## Open issues

### Task 1

- The `phone-audit` and `phone-review` mise tasks still point at `.mjs`; Task 2 should switch them to `.ts` after
  conversion.
- `scripts/tooling.d.ts` is only a placeholder and should be removed or replaced when the real TypeScript modules land.
- TypeScript is pinned to `5.9.3` because `typescript-eslint@8.79.0` declares `typescript <6.1.0`; do not bump to
  TypeScript 7 without upgrading typescript-eslint.

### Task 2

- The docs still name the `.mjs` scripts and say "Node 22 or newer"; the next task's docs update should point at the
  `.ts` files and the Node 24 pin.
- No `.ts` unit tests exist yet; `tooling-test` still passes with zero tests until the next task adds them.

### Task 3

- `docs/concepts/phone-ui.md` still describes the pre-catalog audit and pre-rule checks; Phase 6 owns that update.
- `parseSandboxInfo` and its tests currently mirror the info route only through `fixtures`; Phase 2 must extend the
  interface and guard in the same task that adds `scenarios` and `active` on the Go side.

## Next-phase notes

### Task 1

- Task 2 should convert the three phone scripts to `.ts`, add `.ts` tests, and update `docs/guides/local-dev.md` and
  `CONTRIBUTING.md` for the Node 24 pin and new commands.
- `tooling-test` runs `node --test scripts/*.test.ts` and currently passes with zero tests; it will pick up new `.ts`
  tests directly under Node 24.
- `tooling-lint` is type-aware against `tsconfig.scripts.json`, and `tooling-format` checks `scripts/**/*.ts` plus the
  toolchain config files.

### Task 2

- `parseSandboxInfo` currently mirrors `mode`, `stage`, `clock`, `personas`, `build`, and `fixtures`; Phase 2 must extend
  it in the same task that adds `scenarios` and `active` to the Go route.
- `scripts/phone-review.ts` exports `parseArgs`, `normalizeBase`, `routeScreen`, `fetchInfo`, `headRevision`,
  `resolveFreshness`, and `review`; `main()` runs only when the file is invoked directly (`isMainModule`).
- `CDPMethodMap` and `CDPEventMap` are exported from the harness for tests and future harness additions; no-parameter
  methods require an explicit `{}`.

### Task 3

- Add `scenarios` and `active` to `SandboxInfo` and `parseSandboxInfo` in `scripts/phone-harness.ts`, and extend the
  guard tests in `scripts/phone-harness.test.ts`.
- The harness test suite is the place for new pure harness helpers; keep tests under `node:test` with `void test(...)`
  so the type-aware lint rule for floating promises stays clean.
- `CDP` accepts an optional second constructor argument for tests; production calls still construct a real `WebSocket`.

### Phase review fix

- Keep new action kinds in the `Action` union and `parseAction`, and new measurement blocks in `MeasurementBlock`.
- The harness test now covers `parseAction`; extend it alongside any new action or block support.

## Files touched

- `.dockerignore`
- `.github/workflows/ci.yml`
- `.gitignore`
- `.prettierrc.json`
- `CONTRIBUTING.md`
- `docs/concepts/phone-ui.md`
- `docs/guides/local-dev.md`
- `eslint.config.js`
- `good-vibes.toml`
- `lefthook.yml`
- `mise.toml`
- `package-lock.json`
- `package.json`
- `scripts/phone-audit.ts`
- `scripts/phone-harness.test.ts`
- `scripts/phone-harness.ts`
- `scripts/phone-review.test.ts`
- `scripts/phone-review.ts`
- `tsconfig.json`
- `tsconfig.scripts.json`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3, phase-1-review-2
- Verify: verify passed: gv-fix 100ms, betterleaks 0s, actionlint reused; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
