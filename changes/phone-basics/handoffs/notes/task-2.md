## Done

- Replaced `hx-trigger="click once"` with `hx-trigger="click"` and `data-load-once` on all six non-Record-Book disclosures in `web/templates/partials.html` (leaving `web/templates/record_parts.html` unchanged since it has its own retry UI and `data-own-error`).
- Added `loadOnceTarget`, `htmx:beforeRequest`, `htmx:afterRequest`, and `resetFailedDisclosure` listeners in `web/static/app.js` so `data-load-once` disclosures retry on the next tap until a request succeeds, close back up on failure (clearing stuck loading states), and stop sending requests after success.
- Updated the two `hx-trigger="click once"` assertions in `internal/web/research_test.go` to check `hx-trigger="click"` and `data-load-once`, and asserted `hx-trigger="click once"` is absent.
- Added `TestAppJSRetriesFailedLoadOnceDisclosures` in `internal/web/static_test.go` covering the JS handler, all six disclosures in `partials.html`, and the untouched Record Book disclosure.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 serves the six Latin font files with licenses from the top static folder and removes the Google font links from `web/templates/layout.html`. Phase 1's shared failed-tap handler and `data-load-once` retry behavior are complete; `docs/reference/routes.md` still mentions `hx-trigger="click once"` under the Research explorer section if Phase 3 updates that section.
