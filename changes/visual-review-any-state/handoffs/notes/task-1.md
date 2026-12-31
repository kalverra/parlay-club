# Task 1: Stand up the toolchain

## Done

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

## Deviations

- Added a temporary `scripts/tooling.d.ts` placeholder so `tsc` has an input file before Task 2 converts the scripts
  from `.mjs` to `.ts`.

## Open issues

- The `phone-audit` and `phone-review` mise tasks still point at `.mjs`; Task 2 should switch them to `.ts` after
  conversion.
- `scripts/tooling.d.ts` is only a placeholder and should be removed or replaced when the real TypeScript modules land.
- TypeScript is pinned to `5.9.3` because `typescript-eslint@8.79.0` declares `typescript <6.1.0`; do not bump to
  TypeScript 7 without upgrading typescript-eslint.

## Next-phase notes

- Task 2 should convert the three phone scripts to `.ts`, add `.ts` tests, and update `docs/guides/local-dev.md` and
  `CONTRIBUTING.md` for the Node 24 pin and new commands.
- `tooling-test` runs `node --test scripts/*.test.ts` and currently passes with zero tests; it will pick up new `.ts`
  tests directly under Node 24.
- `tooling-lint` is type-aware against `tsconfig.scripts.json`, and `tooling-format` checks `scripts/**/*.ts` plus the
  toolchain config files.

## Commit

build: add TypeScript tooling for phone scripts

The phone review scripts need strict types, linting, and unit tests before they grow new layout rules and a scenario catalog. This adds the root dev toolchain, pins Node 24, and wires it into mise, hooks, CI, and the fast gate.
