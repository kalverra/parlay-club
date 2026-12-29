# Phase 1: Phase 1: Say when a tap fails

## Done

### Task 1: Handle every failed tap in the shared handler, with the timeout, the toast inside…

- Moved the user-trigger allowlist out of client timing into shared `userRequestTriggers`, `isUserGetRequest`, and `isUserTapOrWrite` helpers in `web/static/app.js`.
- Added a shared `handleFailedTap` handler for `htmx:responseError`, `htmx:sendError`, and `htmx:timeout` that skips `pagehide`-closing requests, background refreshes, and `[data-own-error]` subtrees, shows 409/422 messages in `[data-form-error]` or a toast, and maps other failures, connection errors, and timeouts to the planned copy.
- Set `<meta name="htmx-config" content='{"timeout":30000}'>` in `web/templates/layout.html` and added `data-own-error` to `#bug-report-form` (`web/templates/partials.html`) and Record Book lazy sections (`web/templates/record_parts.html`).
- Updated `showToast` to replace any existing `#app-toast`, append inside the topmost open `dialog[open]` (falling back to `document.body`), use `role="alert"`, and use `border-danger bg-danger-soft text-danger-ink`.
- Updated `internal/web/static_test.go` for the shared helper and new failed-tap/toast contract, and documented the messages under `### Failed taps` in `docs/reference/routes.md`.

### Task 2: Let a failed disclosure load again on the next tap.

- Replaced `hx-trigger="click once"` with `hx-trigger="click"` and `data-load-once` on all six non-Record-Book disclosures in `web/templates/partials.html` (leaving `web/templates/record_parts.html` unchanged since it has its own retry UI and `data-own-error`).
- Added `loadOnceTarget`, `htmx:beforeRequest`, `htmx:afterRequest`, and `resetFailedDisclosure` listeners in `web/static/app.js` so `data-load-once` disclosures retry on the next tap until a request succeeds, close back up on failure (clearing stuck loading states), and stop sending requests after success.
- Updated the two `hx-trigger="click once"` assertions in `internal/web/research_test.go` to check `hx-trigger="click"` and `data-load-once`, and asserted `hx-trigger="click once"` is absent.
- Added `TestAppJSRetriesFailedLoadOnceDisclosures` in `internal/web/static_test.go` covering the JS handler, all six disclosures in `partials.html`, and the untouched Record Book disclosure.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

The six non-Record-Book `click once` disclosures are the next task in Phase 1. Keep `data-own-error` only on parts that render their own inline error/retry UI.

### Task 2

Phase 2 serves the six Latin font files with licenses from the top static folder and removes the Google font links from `web/templates/layout.html`. Phase 1's shared failed-tap handler and `data-load-once` retry behavior are complete; `docs/reference/routes.md` still mentions `hx-trigger="click once"` under the Research explorer section if Phase 3 updates that section.

## Files touched

- `docs/reference/routes.md`
- `internal/web/research_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/layout.html`
- `web/templates/partials.html`
- `web/templates/record_parts.html`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 500ms, mod 0s, lint 4.3s, test 6.2s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
