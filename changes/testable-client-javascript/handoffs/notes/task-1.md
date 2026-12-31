# Task 1: Extend the toolchain to the client source

## Done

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

## Deviations

None.

## Open issues

- `mise run client-typecheck` currently exits with TS18003 because no `web/client/**/*.ts` input exists yet; the
  placeholder module arrives in the last Phase 1 task.
- `client-build` targets `web/client/main.ts` and `client-behavior` targets `scripts/client-behavior.test.mjs`; both
  targets land in Phase 2.
- Client gates are not wired into `good-vibes.toml`, `lefthook.yml`, or CI yet; that is the next Phase 1 task.

## Next-phase notes

- npm scripts to call from gates: `typecheck:client`, `lint:client`, `format:check:client`, `test:client`,
  `build:client`.
- The `client-deps` check should include `tsconfig.client.json` and `web/client/**/*.ts` in its paths, and the client
  lint/typecheck checks need those paths too.
- `lint:client` and `format:check:client` pass cleanly with no inputs via `--no-error-on-unmatched-pattern`;
  `test:client` runs `node --test "web/client/**/*.test.ts"`.
- `build:client` emits an unminified IIFE targeting es2020 to `web/static/app.js`; minification stays deferred to the
  final phase.

## Commit

build(client): add esbuild and client tasks

The client source needs its own TypeScript project, lint scope, and mise tasks before the bundle can move into modules. Pinning esbuild now gives the build a single committed toolchain shared by local runs and CI.
