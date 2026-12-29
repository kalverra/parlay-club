# Task 2

## Done

- Extended `PickDockView` in `internal/web/pick.go` with `CombinedDecimal`, `PreviewStake`, `PreviewStakeLabel`, `ProfitPreview`, `ReturnPreview`, and `HasSameGameLegs`, and added `viewerPreviewStake` to resolve the viewer's most recent positive wager stake (falling back to `parlay.DefaultPreviewStake`).
- Updated `pick-dock` in `web/templates/partials.html` to show a compact two-line layout (`Your picks` + `Picked of Limit` on line 1, combined American odds, inline implied %, and `$X profits $Y` on line 2) above the chance gauge bar.
- Added the **Parlay payout** summary block to `pick-tray` in `web/templates/partials.html` with combined odds, implied %, fair Hit chance, live `data-payout-preview` line with `data-decimal-odds`, four `$5`/`$10`/`$25`/`$50` stake chips (`data-track="preview-stake"`), and the straight-math disclaimer when 2+ counting legs share a game.
- Added client-side stake preset switching in `web/static/app.js` matching `parlay.PayoutPreview` and `parlay.FormatDollars`, persisted across HTMX tray swaps via `sessionStorage` (`pc_preview_stake`), and registered `preview-stake` in `internal/web/engagement.go`.
- Added `TestPickDockAndTrayRenderPayoutPreview` and updated two existing `pick-dock` assertions in `internal/web/pick_test.go` to match the new inline dock format.

## Deviations

- Updated `TestPickDockShowsTheCombinedPriceOfYourLegs` and `TestPickBoardTrayAndDockRenderImpliedChances` in `internal/web/pick_test.go`, which asserted on the removed `4.39x (+339)` and hover-only `Implied chance from combined odds` dock copy.

## Open issues

- None.

## Next-phase notes

- Reuse `viewerPreviewStake(ctx, h.deps.Store, userID)` from `internal/web/pick.go` in `internal/web/slips.go` for authenticated slip headers; keep public share pages (`internal/web/share.go`) and combo highlight cards pinned to `parlay.DefaultPreviewStake`.

## Commit

feat(web): add live payout preview to pick dock and tray

Shows combined American odds, inline implied chance, and dollar profit preview while building parlays, using the viewer's last wager stake or $10 by default. Adds instant $5/$10/$25/$50 preset chips in the tray with zero extra network calls and a straight-math note for same-game parlays.
