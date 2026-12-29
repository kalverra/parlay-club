## Commit

fix(web): restore tray stake and Versus preview

Reopening the pick tray from the dock button searched inside the connected button instead of the swapped tray body, so saved stake presets were dropped. Open Versus ticket headers also omitted inline implied chance and dollar profit previews that other open slip headers display, and the odds-math reference still described the removed hover tooltip.

## Fixes

- `web/static/app.js`: passed `swapRoot` instead of `flashRoot` to `restoreTrayPayoutStake` so reopening `#pick-tray-body` from the dock `Slip` button restores the saved `sessionStorage` stake preset.
- `web/templates/partials.html`: rendered `data-slip-combined-implied` and `data-slip-profit-preview` beside `{{.Slip.CombinedOdds}}` in the `data-versus-own-ticket` header with `flex-wrap` for phone width.
- `internal/web/slips_test.go`: added `TestOpenVersusSlipHeaderShowsImpliedAndProfitPreview`.
- `docs/reference/odds-math.md`: updated `### Implied chance display` to describe inline combined implied copy instead of a hover tooltip, and added payout preview surfaces to `## Where it shows up`.
