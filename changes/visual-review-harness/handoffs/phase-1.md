# Phase 1: Phase 1: Extract the shared harness

## Done

### Task 1: Create `scripts/phone-harness.mjs` with the exports listed in Approach, moving the…

- Added `scripts/phone-harness.mjs` with the shared viewport/theme constants, `rowLimit`, sandbox lifecycle, cookie client, `signIn`, CDP client, Chrome launch, page opening, navigation, theme setting, page-expression measurement, validation, actions, clipping, screenshots, and idempotent `stopAll`.
- Rewrote `scripts/phone-audit.mjs` to import the harness with the same 14 routes, thresholds, checks, and report lines.
- Proved audit parity: `node scripts/phone-audit.mjs` prints `phone-audit: 84 checks passed across 14 routes, 3 viewports, and themes paper-turf, almanac`, and `--all-themes` prints 210 checks across all five themes.
- Hardened the shared plumbing: Chrome uses `--remote-debugging-port=0` with `DevToolsActivePort`, CDP calls have per-call timeouts and reject on socket close, and signal handlers clean up sandbox and Chrome resources.
- Smoke-tested `act("scroll:bottom")`, `measure`, `clipRect`, `screenshot`, and repeated `stopAll` against a live sandbox.

### Phase review fix

- `startSandbox` and `launchChrome` now register their cleanup resource as soon as the temp directory exists and before the build, health wait, or Chrome startup begins, adopting the same entry on success and stopping it on error, so `SIGINT`/`SIGTERM` can kill the child and remove both temp dirs at any point.
- Replaced `declaredBlocks` with one exported `blocksFor(route)` used by both `measure` and `validate`; the unused legacy flag fallback and the premature `research` arm are gone, and the audit calls `measure(cdp, { route })`.
- Documented the `signals`/`pickBoard` missing-block exemption in `validate` so the generic failure is not duplicated and audit output stays identical.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `THEMES` exports all five theme IDs; `DEFAULT_THEMES` holds the audit's `paper-turf, almanac` pair.
- `VIEWPORTS` entries carry `id` (`compact`, `reference`, `large`) alongside the existing labels, width, and height.
- `signIn(base)` returns a `CookieClient`; pass `client.cookies` to `openPage(cdp, { base, viewport, cookies })`.
- `measure(cdp, { blocks })` accepts declared blocks (`pickBoard`, `signals` today) and throws on an unknown block; a declared block missing from a measurement fails validation.
- `screenshot(cdp, { clip, path })` writes a PNG and returns its buffer metadata; `clipRect(cdp, selector)` returns document-absolute CSS pixels suitable for CDP `Page.captureScreenshot`.
- `act(cdp, "kind:target")` supports `scroll:<selector|y|top|bottom>`, `click:<selector>`, and `wait:<ms>`.
- Node minimum is stated and enforced at import time: Node 22+ with `WebSocket`, `Headers.getSetCookie`, and `AbortSignal.timeout`.

### Phase review fix

- Routes declare measurement blocks through `route.blocks`; `measure(cdp, { route })` and `validate` resolve them via exported `blocksFor(route)`.
- `measure` also still accepts an explicit `blocks` override for callers that need it.
- Adding the `research` block in a later phase requires adding it to `MEASUREMENT_BLOCKS` and `measureExpression` as well as route blocks.

## Files touched

- `scripts/phone-audit.mjs`
- `scripts/phone-harness.mjs`

## Run log

- Mode: 
- Checkpoints: task-1, phase-1-review-2
- Verify: verify passed: gv-fix 500ms, betterleaks 400ms; skipped: generate (no matching files), mod (no matching files), lint (no matching files), test (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
