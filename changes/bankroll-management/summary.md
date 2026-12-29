---
slug: bankroll-management
run: 20261229-150741-bankroll-management
outcome: done
generated: 2026-12-29T15:49:13Z
---

# Run summary: bankroll-management

## Outcome

- Status: done
- Branch: bankroll-management
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-6 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-6 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 38m49s
- Cost: $4.72
- Fresh input tokens: 1686938
- Cache read tokens: 78686095
- Cache write tokens: 565826
- Output tokens: 496831

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-6 | 11173951 | $4.00 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1214 | 70261739 | $0.71 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 23m37s | 61% |
| Worker commands | 4m42s | 12% |
| Worker other | 23s | 1% |
| Gate checks | 1m47s | 5% |
| Review | 4m37s | 12% |
| Other | 3m42s | 10% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `good-vibes verify --exec -- go test -race ./...` | other | 2 | 1m45s |
| `good-vibes verify test` | other | 3 | 26s |
| `gofmt -w internal/web/bankroll.go internal/web/bankroll_test.go && good-vibes verify lint` | lint | 1 | 13s |
| `go test ./internal/web -short -count=1` | test | 3 | 12s |
| `gofmt -w internal/web/bankroll.go internal/web/bankroll_test.go cmd/server/navigation_test.go && good-vibes verify lint` | lint | 1 | 11s |

## Phases

### Phase 1: Bankroll storage, wager reconciliation, and pure sizing math

Tasks:

- [x] Add migration `internal/db/migrations/0046_bankroll.sql` (`bankroll_settings`, `bankroll_entries`, and `wagers.created_at`/`updated_at` preserving `created_at` on `UpsertWager`) and `internal/db/bankroll.go` CRUD + cross-group user wager queries (`UserWagersForBankroll` with slip mode/status/result and the user's own legs for Versus slips), with store tests in `internal/db/bankroll_test.go` covering migration, ownership scoping, and timestamp preservation. Update `docs/reference/schema.md`.
- [x] Build `internal/bankroll` (`math.go`, `sizing.go`, `limits.go`, `service.go`) for balance reconciliation (deposits, withdrawals, balance adjustments, Co-Op/Versus settled P/L, in-play outlay, `tracked_since` cutoff), Kelly-inspired variance scaling, week/month/season horizon pacing, and soft ET spend/loss limit evaluation, with table-driven tests in `internal/bankroll/bankroll_test.go`. Update `docs/reference/odds-math.md`.

Phase totals: 2 checkpoints, 7m14s, $0.14, 9525636 input / 111783 output / 9218184 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add migration `internal/db/migrations/0046_bankroll.sql` (`bankroll_settings`…

- Added migration `0046_bankroll.sql` creating private `bankroll_settings` and `bankroll_entries` tables, indexing them, and adding `wagers.created_at`/`updated_at` with empty defaults for pre-existing rows.
- Added `internal/db/bankroll.go` with per-user settings and ledger CRUD, ownership-scoped entry edits/deletes, first-entry `tracked_since` initialization, validation, and `UserWagersForBankroll` across all groups with slip mode/status/result, season, and own legs for Versus slips.
- Updated `UpsertWager` to stamp `created_at`/`updated_at` on insert, preserve `created_at` on conflict edits, and return the stored row; extended wager scans to read timestamps.
- Added `internal/db/bankroll_test.go` covering the 0045-to-0046 migration, settings and entry CRUD, cross-user ownership isolation, wager timestamp preservation, and cross-group Versus/Co-Op wager queries; updated migration tests for schema version 46.
- Updated `docs/reference/schema.md` for version 46, the new tables/DDL, wager timestamp columns, and bankroll privacy/cutoff conventions.

### Task 2: Build `internal/bankroll` (`math.go`, `sizing.go`, `limits.go`, `service.go`) for…

- Added `internal/bankroll/math.go` with tracked-wager cutoff, Co-Op/Versus personal-result evaluation from the user's own legs, ledger reconciliation (`ManualTotal`, `SettledWagerPL`, `InPlay`, `TotalBalance`, `Available`), friendly stake rounding, and signed dollar formatting.
- Added `internal/bankroll/sizing.go` with Kelly-inspired variance scaling (hit-chance scaling, boost nudge/cap, `$0.50`/`$1`/`$5` friendly rounding) and week/month/season horizon pacing with per-bet stake and weekly budget labels.
- Added `internal/bankroll/limits.go` with Tuesday-to-Tuesday ET week, ET month, and NFL-season windows, spend/loss usage (including edit-preview slip exclusion), and soft `ok`/`near`/`over` heads-up copy that never blocks a wager.
- Added `internal/bankroll/service.go` with `Summary`, transactional `SetBalance` adjustment recording, `Suggest`, and `LimitState`, loading weeks only when season horizon or season limit needs them.
- Added table-driven `internal/bankroll/bankroll_test.go` covering reconciliation, Versus attribution, pre-tracking exclusion, Kelly and horizon cases, ET limit windows, usage, soft-limit thresholds, and service/store integration including cross-group totals and cross-user isolation; updated `docs/reference/odds-math.md` (and `docs/llms.txt` via docs index).

### Phase 2: Header balance button, Report a bug removal, and `/bankroll` screen

Tasks:

- [x] Extract `Dependencies.buildPage` in `internal/web/page.go` so `slipHandlers`, `pickEmHandlers`, and `researchHandlers` populate `Page.Bankroll` (`*BankrollChrome`) from one seam; replace `#bug-report-trigger` and `bug-report-dialog` in `web/templates/layout.html` and `web/templates/partials.html` with `#header-bankroll-link` (auto-refreshing via `GET /bankroll/badge` on `wager-saved` and `bankroll-updated`), move `data-html2canvas-src` onto `<body>` and update `loadHtml2Canvas()` in `web/static/app.js`, remove dead bug-modal JS and unused `"report-bug"` / `"bug-submit"` tap names from `internal/web/engagement.go`, and update `layout_test.go` and `static_test.go`.
- [x] Add `internal/web/bankroll.go` (`GET /bankroll`, `GET /bankroll/badge`, `POST /bankroll/entries`, `PUT /bankroll/entries/{id}`, `DELETE /bankroll/entries/{id}`, `POST /bankroll/balance`, `PUT /bankroll/settings`), `web/templates/bankroll.html` (balance overview, quick Deposit/Withdraw/Set Balance, Kelly-inspired vs. horizon sizing controls with live preview, soft limit controls with progress bar, and editable ledger history), a Bankroll card on `/me` (`web/templates/profile.html`), `screenNames`/`nonScreenRoutes` entries, and `internal/web/bankroll_test.go` proving full CRUD flows, cross-user 404 isolation, and public share/group non-leakage. Add `docs/concepts/bankroll.md`, update `docs/reference/routes.md`, and add **Bankroll** and **Horizon pacing** to `GLOSSARY.md`.

Phase totals: 2 checkpoints, 9m47s, $0.26, 28466649 input / 145648 output / 27861466 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Bet-time suggestions and soft limit heads-ups in Log wager and the pick tray

Tasks:

- [x] Wire `bankroll.Service` into `wagerView` (`internal/web/slips.go`, `slip-wager` in `web/templates/partials.html`, and `web/static/app.js`) to show the player's suggested stake with one-tap fill (`data-stake-preset`, `data-track="bankroll-use-suggested"`), live non-blocking limit and balance heads-ups, and a subtle setup link when unconfigured; add tests in `internal/web/wagers_test.go` verifying suggestions, soft limit warnings, never-blocking saves, and `wager-saved` badge updates.
- [x] Wire `bankroll.Service` into `pick.go` and `pick-tray` (`web/templates/partials.html`) to surface the player's suggested stake as a tappable preview chip beside `$5`/`$10`/`$25`/`$50` plus any active limit headroom/heads-up using only visible/own legs; add tests in `internal/web/pick_test.go` and update `docs/concepts/slips.md` and `docs/concepts/bankroll.md`.

Phase totals: 3 checkpoints, 21m28s, $4.31, 42723285 input / 236456 output / 41408409 cache read / 565826 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Wire `bankroll.Service` into `wagerView` (`internal/web/slips.go`, `slip-wager` in…

- Extended `wagerView` (`internal/web/slips.go`) to load the player's private bankroll summary and compute a deterministic suggested stake from the analyzer fair combined hit chance (falling back to implied odds), saved sizing mode, balance, odds, and boost.
- Added the bet-time bankroll banner to `slip-wager` (`web/templates/partials.html`) with the suggestion label, one-tap `Use $X` button (`data-stake-preset`, `data-track="bankroll-use-suggested"`), soft limit/balance heads-up lines, and a subtle `/bankroll` setup link when unconfigured; added `bankroll-use-suggested` to the engagement allowlist.
- Wired live previews in `web/static/app.js`: `syncWagerBankroll` recomputes the suggestion and limit/balance heads-ups as stake, odds, boost, or protection change, and the `data-stake-preset` click handler fills the stake input.
- Balance heads-ups compare the candidate outlay against available balance with this slip's existing in-play hold added back, so editing an open wager does not double-count its hold; saves always proceed and keep emitting `wager-saved` for the header badge.
- Added `TestSlipWagerBankrollSuggestionAndSetupLink` and `TestSlipWagerSoftLimitAndBalanceHeadsUpNeverBlocks` in `internal/web/wagers_test.go` covering setup link, Kelly and horizon suggestions, near/over limit copy, over-balance copy, never-blocking saves, and `/bankroll/badge` refresh.

### Task 6: Wire `bankroll.Service` into `pick.go` and `pick-tray` (`web/templates/partials.html`)…

- Wired `bankroll.Service` into `pickDockData`/`dockFrom` (`internal/web/pick.go`) so `pick-tray` shows a configured player's suggested stake and active soft limit headroom or heads-up using only the viewer's own/visible legs and analyzer fair combined Hit chance (falling back to implied odds).
- Added a tappable `Suggested: $X` preview chip (`data-payout-stake`, `data-track="preview-stake"`) beside `$5`/`$10`/`$25`/`$50` plus a one-line soft limit note in `web/templates/partials.html`, with `[data-tray-bankroll]` attributes for live previews.
- Extended `web/static/app.js` with a shared `bankrollLimitCopy` helper and `syncTrayBankroll`, so tapping stake chips or restoring a saved preview stake updates the tray's limit headroom/heads-up alongside the payout preview.
- Added `TestPickTrayBankrollSuggestionChip`, `TestPickTrayBankrollLimitHeadroomAndHeadsUp`, and `TestPickTrayBankrollSuggestionUsesOnlyViewerLegs` in `internal/web/pick_test.go`.
- Updated `docs/concepts/bankroll.md` and `docs/concepts/slips.md` to describe the finished Log wager and pick tray bet-time surfaces.

## Final gate

- Rounds used: 2; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
