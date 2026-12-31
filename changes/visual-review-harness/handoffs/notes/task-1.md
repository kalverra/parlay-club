## Done

- Added `scripts/phone-harness.mjs` with the shared viewport/theme constants, `rowLimit`, sandbox lifecycle, cookie client, `signIn`, CDP client, Chrome launch, page opening, navigation, theme setting, page-expression measurement, validation, actions, clipping, screenshots, and idempotent `stopAll`.
- Rewrote `scripts/phone-audit.mjs` to import the harness with the same 14 routes, thresholds, checks, and report lines.
- Proved audit parity: `node scripts/phone-audit.mjs` prints `phone-audit: 84 checks passed across 14 routes, 3 viewports, and themes paper-turf, almanac`, and `--all-themes` prints 210 checks across all five themes.
- Hardened the shared plumbing: Chrome uses `--remote-debugging-port=0` with `DevToolsActivePort`, CDP calls have per-call timeouts and reject on socket close, and signal handlers clean up sandbox and Chrome resources.
- Smoke-tested `act("scroll:bottom")`, `measure`, `clipRect`, `screenshot`, and repeated `stopAll` against a live sandbox.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `THEMES` exports all five theme IDs; `DEFAULT_THEMES` holds the audit's `paper-turf, almanac` pair.
- `VIEWPORTS` entries carry `id` (`compact`, `reference`, `large`) alongside the existing labels, width, and height.
- `signIn(base)` returns a `CookieClient`; pass `client.cookies` to `openPage(cdp, { base, viewport, cookies })`.
- `measure(cdp, { blocks })` accepts declared blocks (`pickBoard`, `signals` today) and throws on an unknown block; a declared block missing from a measurement fails validation.
- `screenshot(cdp, { clip, path })` writes a PNG and returns its buffer metadata; `clipRect(cdp, selector)` returns document-absolute CSS pixels suitable for CDP `Page.captureScreenshot`.
- `act(cdp, "kind:target")` supports `scroll:<selector|y|top|bottom>`, `click:<selector>`, and `wait:<ms>`.
- Node minimum is stated and enforced at import time: Node 22+ with `WebSocket`, `Headers.getSetCookie`, and `AbortSignal.timeout`.

## Commit

refactor(phone): extract shared phone harness

The audit and the upcoming review command need the same sandbox, browser, and measurement plumbing, so one module keeps their layout numbers from drifting. This also adds screenshot, action, and cleanup support without adding a dependency.
