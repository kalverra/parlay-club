## Done

- Wired `bankroll.Service` into `pickDockData`/`dockFrom` (`internal/web/pick.go`) so `pick-tray` shows a configured player's suggested stake and active soft limit headroom or heads-up using only the viewer's own/visible legs and analyzer fair combined Hit chance (falling back to implied odds).
- Added a tappable `Suggested: $X` preview chip (`data-payout-stake`, `data-track="preview-stake"`) beside `$5`/`$10`/`$25`/`$50` plus a one-line soft limit note in `web/templates/partials.html`, with `[data-tray-bankroll]` attributes for live previews.
- Extended `web/static/app.js` with a shared `bankrollLimitCopy` helper and `syncTrayBankroll`, so tapping stake chips or restoring a saved preview stake updates the tray's limit headroom/heads-up alongside the payout preview.
- Added `TestPickTrayBankrollSuggestionChip`, `TestPickTrayBankrollLimitHeadroomAndHeadsUp`, and `TestPickTrayBankrollSuggestionUsesOnlyViewerLegs` in `internal/web/pick_test.go`.
- Updated `docs/concepts/bankroll.md` and `docs/concepts/slips.md` to describe the finished Log wager and pick tray bet-time surfaces.

## Deviations

- Raised the `docs/concepts/slips.md` line budget from 815 to 825 to fit the pick tray and wager bankroll notes.

## Open issues

- `docs/reference/schema.md` still has the pre-existing summary-length lint error (247 characters, max 240).

## Next-phase notes

- `[data-tray-bankroll]` carries `data-limit-{active,period,kind,amount,used}`; `LimitUsed` is window usage excluding the current slip, and `syncTrayBankroll` recomputes copy from the selected preview stake.
- `attachTrayBankroll` skips unconfigured players, empty slips, and unpriced legs (`combined <= 1`); `pick-tray` renders its bankroll block only inside the priced payout summary.
- `bankrollLimitCopy(container, candidate, includeHeadroom)` in `app.js` is shared by the wager form (heads-up only) and pick tray (adds headroom when comfortable).

## Commit

feat(web): add bankroll suggestion to pick tray

Show the player's suggested stake as a tappable preview chip and keep a soft limit headroom or heads-up in view while building a parlay, without blocking any pick.
