## Done

- Added `internal/web/bankroll.go` with `GET /bankroll`, `GET /bankroll/badge`, entry CRUD (`POST /bankroll/entries`, `PUT`/`DELETE /bankroll/entries/{id}`), `POST /bankroll/balance`, and `PUT /bankroll/settings`; every mutation emits `Hx-Trigger: {"bankroll-updated":true}` and returns the refreshed `#bankroll-content` partial.
- Added `web/templates/bankroll.html` with the balance overview/onboarding, Deposit/Withdraw and Set Balance quick actions, Kelly-inspired and horizon sizing controls with a live sample ladder and budget preview, soft limit controls with a live progress bar, and editable/deletable ledger history.
- Added the Bankroll summary card on `/me`, registered the page and partial in `render.go`, added the `/bankroll` screen and `/bankroll/badge` non-screen route entries, and added bankroll tap names to the engagement allowlist.
- Added client-side live previews in `web/static/app.js` matching the Go rounding, Kelly scaling, horizon pacing, and limit thresholds, and updated the render/navigation test route tables for the new screen and partial.
- Added `internal/web/bankroll_test.go` covering onboarding, deposit/withdraw/balance flows, ledger edit/delete, settings saves, validation, cross-user 404 isolation, header badge refresh, profile card, and public share/group/Record/Recap non-leakage; added `docs/concepts/bankroll.md`, updated `docs/reference/routes.md`, `docs/llms.txt`, and `GLOSSARY.md`.

## Deviations

- Quick actions use a segmented Deposit/Withdraw form plus a separate Set Balance form in the same card rather than one three-way segmented form, because the two actions post to different endpoints (`/bankroll/entries` and `/bankroll/balance`).
- Raised the `docs/reference/routes.md` line budget from 870 to 900 to fit the new bankroll route table.

## Open issues

- `GET /bankroll` loads all weeks for the live season preview when `bankroll.Service.Summary` did not already load them.
- `docs/concepts/bankroll.md` describes bet-time Log wager and pick tray suggestions that Phase 3 still needs to wire; Task 6 should update that doc and `docs/concepts/slips.md`.
- `docs/reference/schema.md` still has the pre-existing summary-length lint error (247 characters, max 240).

## Next-phase notes

- `bankroll.Service.Suggest(summary, decimalOdds, fairProb, boostPct)` and `LimitState(summary, candidateOutlay, excludeSlipID)` are ready for Log wager and pick tray wiring; limit checks stay soft and every save stays allowed.
- `[data-bankroll-settings-form]` carries `data-available`, `data-placed-this-week`, `data-weeks-left-{week,month,season}`, and `data-limit-used-{week,month,season}-{spend,loss}` for the JS preview; `syncBankrollSettings` in `app.js` shows the same copy and rounding as the Go formulas.
- `/bankroll/badge` already renders `header-bankroll-link`; any future `wager-saved` response refreshes the header pill through the existing `hx-trigger`.
- Entry edit forms prefill withdrawals as a positive magnitude and the handler normalizes withdrawal magnitudes to negative stored amounts; deposits require a positive magnitude, adjustments keep their sign.
- `ProfilePage` uses `BankrollCard` rather than `Bankroll` so it does not shadow the embedded `Page.Bankroll` header chrome.

## Commit

feat(web): add bankroll screen and ledger

Give each signed-in person a private bankroll page to record deposits, withdrawals, and balance edits, tune sizing and soft limits with live previews, and see the balance in the header across screens without exposing it on shared or group surfaces.
