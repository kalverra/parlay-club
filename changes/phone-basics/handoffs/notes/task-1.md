## Done

- Moved the user-trigger allowlist out of client timing into shared `userRequestTriggers`, `isUserGetRequest`, and `isUserTapOrWrite` helpers in `web/static/app.js`.
- Added a shared `handleFailedTap` handler for `htmx:responseError`, `htmx:sendError`, and `htmx:timeout` that skips `pagehide`-closing requests, background refreshes, and `[data-own-error]` subtrees, shows 409/422 messages in `[data-form-error]` or a toast, and maps other failures, connection errors, and timeouts to the planned copy.
- Set `<meta name="htmx-config" content='{"timeout":30000}'>` in `web/templates/layout.html` and added `data-own-error` to `#bug-report-form` (`web/templates/partials.html`) and Record Book lazy sections (`web/templates/record_parts.html`).
- Updated `showToast` to replace any existing `#app-toast`, append inside the topmost open `dialog[open]` (falling back to `document.body`), use `role="alert"`, and use `border-danger bg-danger-soft text-danger-ink`.
- Updated `internal/web/static_test.go` for the shared helper and new failed-tap/toast contract, and documented the messages under `### Failed taps` in `docs/reference/routes.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

The six non-Record-Book `click once` disclosures are the next task in Phase 1. Keep `data-own-error` only on parts that render their own inline error/retry UI.
