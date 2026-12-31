# Task 2: Convert the phone scripts to TypeScript

## Done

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

## Deviations

- None.

## Open issues

- The docs still name the `.mjs` scripts and say "Node 22 or newer"; the next task's docs update should point at the
  `.ts` files and the Node 24 pin.
- No `.ts` unit tests exist yet; `tooling-test` still passes with zero tests until the next task adds them.

## Next-phase notes

- `parseSandboxInfo` currently mirrors `mode`, `stage`, `clock`, `personas`, `build`, and `fixtures`; Phase 2 must extend
  it in the same task that adds `scenarios` and `active` to the Go route.
- `scripts/phone-review.ts` exports `parseArgs`, `normalizeBase`, `routeScreen`, `fetchInfo`, `headRevision`,
  `resolveFreshness`, and `review`; `main()` runs only when the file is invoked directly (`isMainModule`).
- `CDPMethodMap` and `CDPEventMap` are exported from the harness for tests and future harness additions; no-parameter
  methods require an explicit `{}`.

## Commit

refactor(scripts): type the phone review scripts

The phone scripts now run as TypeScript under Node's type stripping, giving the coming scenario and layout work typed DevTools, sandbox-info, and measurement boundaries without adding runtime dependencies.
