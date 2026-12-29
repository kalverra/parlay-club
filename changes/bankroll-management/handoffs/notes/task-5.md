## Done

- Extended `wagerView` (`internal/web/slips.go`) to load the player's private bankroll summary and compute a deterministic suggested stake from the analyzer fair combined hit chance (falling back to implied odds), saved sizing mode, balance, odds, and boost.
- Added the bet-time bankroll banner to `slip-wager` (`web/templates/partials.html`) with the suggestion label, one-tap `Use $X` button (`data-stake-preset`, `data-track="bankroll-use-suggested"`), soft limit/balance heads-up lines, and a subtle `/bankroll` setup link when unconfigured; added `bankroll-use-suggested` to the engagement allowlist.
- Wired live previews in `web/static/app.js`: `syncWagerBankroll` recomputes the suggestion and limit/balance heads-ups as stake, odds, boost, or protection change, and the `data-stake-preset` click handler fills the stake input.
- Balance heads-ups compare the candidate outlay against available balance with this slip's existing in-play hold added back, so editing an open wager does not double-count its hold; saves always proceed and keep emitting `wager-saved` for the header badge.
- Added `TestSlipWagerBankrollSuggestionAndSetupLink` and `TestSlipWagerSoftLimitAndBalanceHeadsUpNeverBlocks` in `internal/web/wagers_test.go` covering setup link, Kelly and horizon suggestions, near/over limit copy, over-balance copy, never-blocking saves, and `/bankroll/badge` refresh.

## Deviations

- None.

## Open issues

- Pick tray suggestions and limit heads-ups remain for Task 6 (`internal/web/pick.go`, `pick-tray`, `internal/web/pick_test.go`).
- `docs/concepts/bankroll.md` and `docs/concepts/slips.md` still need the Task 6 update to describe the finished bet-time surfaces.
- `docs/reference/schema.md` still has the pre-existing summary-length lint error (247 characters, max 240).

## Next-phase notes

- `attachWagerBankroll` computes fair probability with `analyzer.ReviewSlipFromStore(ctx, store, now, weekID, games, legs, names).ChanceBreakdown().FairCombinedProb`; it passes only viewer-visible/own legs, so Versus privacy stays intact.
- `wagerBalanceHeadroom(summary, slip)` and `wagerBalanceHeadsUp(available, candidateOutlay)` live in `internal/web/slips.go` and can be reused by the pick tray.
- `[data-wager-bankroll]` carries `data-available`, `data-balance-headroom`, `data-sizing-mode`, `data-base-unit-pct`, `data-horizon-period`, `data-bets-per-week`, `data-bets-placed-this-week`, `data-weeks-left`, `data-fair-prob`, and `data-limit-{active,period,kind,amount,used}` for the JS preview.
- `bankrollWagerSuggestion` in `app.js` mirrors `bankroll.Service.Suggest` for Kelly boosts/fair prob and horizon pacing; the pick tray should use the same attrs/copy so the preview chip and heads-up stay in sync with the server.
- Horizon `WeeksLeft` and `PlacedThisWeek` come from `bankroll.HorizonWeeksLeft` and `countPlacedThisWeek`; both are reusable from `internal/web/bankroll.go` / `slips.go`.

## Commit

feat(web): add bankroll suggestions to wager form

Show each signed-in player their suggested stake and friendly limit or balance heads-up while logging a wager, with a one-tap fill and live previews, without ever blocking a save.
