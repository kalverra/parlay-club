# Task 2: Wire the client gates

## Done

- Added `client-deps`, `client-typecheck`, and `client-test` checks to `good-vibes.toml` before `generate`, with paths
  covering `web/client/**/*.ts` and the toolchain configs.
- Added pre-commit `prettier-client`, `eslint-client`, and `client-build` fixers to the sequential group in
  `lefthook.yml`, plus pre-push `client-typecheck`, `client-lint`, and `client-test` jobs.
- Added a CI `client` job with Node, npm cache, install, typecheck, lint, format check, unit tests, build, and a
  `git diff --exit-code web/static/app.js` drift check; wired it into the `ci` aggregate job and change detection.
- Updated the CI `lint` job to install Node and run `mise run client-install` before `go generate ./...`.
- Extended the `generate` check paths with `web/client/**` and `web/static/app.js` so the future client build is
  triggered by its sources; verified `actionlint` and `lefthook validate` pass.

## Deviations

- The pre-commit `client-build` fixer runs `test ! -f web/client/main.ts || mise run client-build`. The build entry
  point does not exist until Phase 2, and without the guard staging the Phase 1 placeholder would fail the hook on a
  missing `main.ts`. Once `main.ts` lands in Phase 2 the guard always passes and the build runs normally.

## Open issues

- `mise run client-typecheck` still exits with TS18003 until the placeholder module lands in the next Phase 1 task, so
  the new CI `client` job will fail until then.
- The new `client-build` CI step and hook target `web/client/main.ts`, which arrives in Phase 2.

## Next-phase notes

- Put the placeholder module and its test under `web/client/` so `client-typecheck`, `client-test`, and the CI `client`
  job have an input.
- When `build:client` is wired into `web/embed.go`, `good-vibes.toml` already includes `web/client/**` and
  `web/static/app.js` in the `generate` paths, and the CI `lint` job already has Node and `npm ci` installed.
- `mise run client-test` exits 0 with zero tests when no `*.test.ts` files exist yet; `mise run client-format` also
  passes with no inputs.

## Commit

ci(client): wire client quality gates

The client project needs its typecheck, lint, format, test, build, and drift checks enforced in the same places as the Go and tooling gates. Wiring them now keeps every later module move guarded in local hooks, the per-change gate, and CI.
