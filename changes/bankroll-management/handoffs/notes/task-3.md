## Done

- Extracted `Dependencies.buildPage` in `internal/web/page.go` and routed slip, Pick-Em, and research page builders through it; signed-in pages now populate `Page.Bankroll` (`*BankrollChrome`) from `bankroll.Service.Summary`, while public and signed-out pages leave it nil.
- Added the `header-bankroll-link` partial and header slot (`#header-bankroll-link`, `href="/bankroll"`, `hx-get="/bankroll/badge"` on `wager-saved` and `bankroll-updated`) directly before the avatar, showing the available balance or `"Bankroll"` before setup.
- Removed `#bug-report-trigger` and `bug-report-dialog` from the layout and partials, removed dead bug-modal JS from `web/static/app.js`, and dropped the unused `report-bug` and `bug-submit` tap names.
- Moved `data-html2canvas-src` onto signed-in `<body>` tags and updated `loadHtml2Canvas()` to read it from `document.body`.
- Updated `layout_test.go`, `static_test.go`, and the engagement tap test list, and added a store-backed header label test.

## Deviations

None.

## Open issues

- `GET /bankroll` and `GET /bankroll/badge` are not registered yet; the header link markup targets them and will 404 until Task 4 adds `internal/web/bankroll.go`. Task 4 should render the new `header-bankroll-link` partial for the badge response and add the `/bankroll` screen and `/bankroll/badge` non-screen entries.
- `bug-report-success` still remains behind `POST /bug-reports` with the `bug-close` tap; its dead `data-bug-dialog-close` attribute was removed with the modal JS.

## Next-phase notes

- `Dependencies.Bankroll` (`*bankroll.Service`) is optional; `NewWithDeps` initializes it from `Store` when nil, and handlers can reuse it plus `d.now()`.
- `BankrollChrome` carries `Configured` and `BalanceLabel`; `buildPage` falls back to `"Bankroll"` on store errors and rounds whole dollars once the available balance reaches `$100`.
- `render.go` already registers `header-bankroll-link` as a partial (`partials.html`) for the badge response.

## Commit

feat(web): add bankroll header pill

Move shell assembly into one seam so every signed-in screen shows the same
private bankroll balance and refreshes it after wager changes. Remove the
retired in-app bug report modal while keeping share-card capture wired to
the page body.
