# Phase 2: Phase 2: Header balance button, Report a bug removal, and `/bankroll` screen

## Done

### Task 3: Extract `Dependencies.buildPage` in `internal/web/page.go` so `slipHandlers`…

- Extracted `Dependencies.buildPage` in `internal/web/page.go` and routed slip, Pick-Em, and research page builders through it; signed-in pages now populate `Page.Bankroll` (`*BankrollChrome`) from `bankroll.Service.Summary`, while public and signed-out pages leave it nil.
- Added the `header-bankroll-link` partial and header slot (`#header-bankroll-link`, `href="/bankroll"`, `hx-get="/bankroll/badge"` on `wager-saved` and `bankroll-updated`) directly before the avatar, showing the available balance or `"Bankroll"` before setup.
- Removed `#bug-report-trigger` and `bug-report-dialog` from the layout and partials, removed dead bug-modal JS from `web/static/app.js`, and dropped the unused `report-bug` and `bug-submit` tap names.
- Moved `data-html2canvas-src` onto signed-in `<body>` tags and updated `loadHtml2Canvas()` to read it from `document.body`.
- Updated `layout_test.go`, `static_test.go`, and the engagement tap test list, and added a store-backed header label test.

### Task 4: Add `internal/web/bankroll.go` (`GET /bankroll`, `GET /bankroll/badge`…

- Added `internal/web/bankroll.go` with `GET /bankroll`, `GET /bankroll/badge`, entry CRUD (`POST /bankroll/entries`, `PUT`/`DELETE /bankroll/entries/{id}`), `POST /bankroll/balance`, and `PUT /bankroll/settings`; every mutation emits `Hx-Trigger: {"bankroll-updated":true}` and returns the refreshed `#bankroll-content` partial.
- Added `web/templates/bankroll.html` with the balance overview/onboarding, Deposit/Withdraw and Set Balance quick actions, Kelly-inspired and horizon sizing controls with a live sample ladder and budget preview, soft limit controls with a live progress bar, and editable/deletable ledger history.
- Added the Bankroll summary card on `/me`, registered the page and partial in `render.go`, added the `/bankroll` screen and `/bankroll/badge` non-screen route entries, and added bankroll tap names to the engagement allowlist.
- Added client-side live previews in `web/static/app.js` matching the Go rounding, Kelly scaling, horizon pacing, and limit thresholds, and updated the render/navigation test route tables for the new screen and partial.
- Added `internal/web/bankroll_test.go` covering onboarding, deposit/withdraw/balance flows, ledger edit/delete, settings saves, validation, cross-user 404 isolation, header badge refresh, profile card, and public share/group/Record/Recap non-leakage; added `docs/concepts/bankroll.md`, updated `docs/reference/routes.md`, `docs/llms.txt`, and `GLOSSARY.md`.

## Deviations

### Task 4

- Quick actions use a segmented Deposit/Withdraw form plus a separate Set Balance form in the same card rather than one three-way segmented form, because the two actions post to different endpoints (`/bankroll/entries` and `/bankroll/balance`).
- Raised the `docs/reference/routes.md` line budget from 870 to 900 to fit the new bankroll route table.

## Open issues

### Task 3

- `GET /bankroll` and `GET /bankroll/badge` are not registered yet; the header link markup targets them and will 404 until Task 4 adds `internal/web/bankroll.go`. Task 4 should render the new `header-bankroll-link` partial for the badge response and add the `/bankroll` screen and `/bankroll/badge` non-screen entries.
- `bug-report-success` still remains behind `POST /bug-reports` with the `bug-close` tap; its dead `data-bug-dialog-close` attribute was removed with the modal JS.

### Task 4

- `GET /bankroll` loads all weeks for the live season preview when `bankroll.Service.Summary` did not already load them.
- `docs/concepts/bankroll.md` describes bet-time Log wager and pick tray suggestions that Phase 3 still needs to wire; Task 6 should update that doc and `docs/concepts/slips.md`.
- `docs/reference/schema.md` still has the pre-existing summary-length lint error (247 characters, max 240).

## Next-phase notes

### Task 3

- `Dependencies.Bankroll` (`*bankroll.Service`) is optional; `NewWithDeps` initializes it from `Store` when nil, and handlers can reuse it plus `d.now()`.
- `BankrollChrome` carries `Configured` and `BalanceLabel`; `buildPage` falls back to `"Bankroll"` on store errors and rounds whole dollars once the available balance reaches `$100`.
- `render.go` already registers `header-bankroll-link` as a partial (`partials.html`) for the badge response.

### Task 4

- `bankroll.Service.Suggest(summary, decimalOdds, fairProb, boostPct)` and `LimitState(summary, candidateOutlay, excludeSlipID)` are ready for Log wager and pick tray wiring; limit checks stay soft and every save stays allowed.
- `[data-bankroll-settings-form]` carries `data-available`, `data-placed-this-week`, `data-weeks-left-{week,month,season}`, and `data-limit-used-{week,month,season}-{spend,loss}` for the JS preview; `syncBankrollSettings` in `app.js` shows the same copy and rounding as the Go formulas.
- `/bankroll/badge` already renders `header-bankroll-link`; any future `wager-saved` response refreshes the header pill through the existing `hx-trigger`.
- Entry edit forms prefill withdrawals as a positive magnitude and the handler normalizes withdrawal magnitudes to negative stored amounts; deposits require a positive magnitude, adjustments keep their sign.
- `ProfilePage` uses `BankrollCard` rather than `Bankroll` so it does not shadow the embedded `Page.Bankroll` header chrome.

## Files touched

- `GLOSSARY.md`
- `cmd/server/navigation_test.go`
- `docs/concepts/bankroll.md`
- `docs/llms.txt`
- `docs/reference/routes.md`
- `internal/web/bankroll.go`
- `internal/web/bankroll_test.go`
- `internal/web/engagement.go`
- `internal/web/engagement_endpoint_test.go`
- `internal/web/engagement_test.go`
- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/pickem.go`
- `internal/web/render.go`
- `internal/web/render_test.go`
- `internal/web/research.go`
- `internal/web/routes.go`
- `internal/web/slips.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/templates/bankroll.html`
- `web/templates/layout.html`
- `web/templates/partials.html`
- `web/templates/profile.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix changed: docs/concepts/bankroll.md, generate 400ms, mod 0s, lint reused, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
