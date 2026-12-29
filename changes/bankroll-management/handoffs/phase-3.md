# Phase 3: Phase 3: Bet-time suggestions and soft limit heads-ups in Log wager and the pick tray

## Done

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

## Deviations

### Task 5

- None.

### Task 6

- Raised the `docs/concepts/slips.md` line budget from 815 to 825 to fit the pick tray and wager bankroll notes.

## Open issues

### Task 5

- Pick tray suggestions and limit heads-ups remain for Task 6 (`internal/web/pick.go`, `pick-tray`, `internal/web/pick_test.go`).
- `docs/concepts/bankroll.md` and `docs/concepts/slips.md` still need the Task 6 update to describe the finished bet-time surfaces.
- `docs/reference/schema.md` still has the pre-existing summary-length lint error (247 characters, max 240).

### Task 6

- `docs/reference/schema.md` still has the pre-existing summary-length lint error (247 characters, max 240).

## Next-phase notes

### Task 5

- `attachWagerBankroll` computes fair probability with `analyzer.ReviewSlipFromStore(ctx, store, now, weekID, games, legs, names).ChanceBreakdown().FairCombinedProb`; it passes only viewer-visible/own legs, so Versus privacy stays intact.
- `wagerBalanceHeadroom(summary, slip)` and `wagerBalanceHeadsUp(available, candidateOutlay)` live in `internal/web/slips.go` and can be reused by the pick tray.
- `[data-wager-bankroll]` carries `data-available`, `data-balance-headroom`, `data-sizing-mode`, `data-base-unit-pct`, `data-horizon-period`, `data-bets-per-week`, `data-bets-placed-this-week`, `data-weeks-left`, `data-fair-prob`, and `data-limit-{active,period,kind,amount,used}` for the JS preview.
- `bankrollWagerSuggestion` in `app.js` mirrors `bankroll.Service.Suggest` for Kelly boosts/fair prob and horizon pacing; the pick tray should use the same attrs/copy so the preview chip and heads-up stay in sync with the server.
- Horizon `WeeksLeft` and `PlacedThisWeek` come from `bankroll.HorizonWeeksLeft` and `countPlacedThisWeek`; both are reusable from `internal/web/bankroll.go` / `slips.go`.

### Task 6

- `[data-tray-bankroll]` carries `data-limit-{active,period,kind,amount,used}`; `LimitUsed` is window usage excluding the current slip, and `syncTrayBankroll` recomputes copy from the selected preview stake.
- `attachTrayBankroll` skips unconfigured players, empty slips, and unpriced legs (`combined <= 1`); `pick-tray` renders its bankroll block only inside the priced payout summary.
- `bankrollLimitCopy(container, candidate, includeHeadroom)` in `app.js` is shared by the wager form (heads-up only) and pick tray (adds headroom when comfortable).

## Files touched

- `docs/concepts/bankroll.md`
- `docs/concepts/slips.md`
- `internal/web/engagement.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/slips.go`
- `internal/web/wagers_test.go`
- `web/static/app.js`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: gv-fix changed: docs/concepts/bankroll.md, docs/concepts/slips.md, generate 500ms, mod 0s, lint 8.4s, test 6.1s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
