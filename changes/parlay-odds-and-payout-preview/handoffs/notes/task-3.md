## Done

- Extended `SlipView` with `CombinedProfitPreview`, updated `slipCombinedOdds` in `internal/web/slips.go` to return the raw decimal multiplier, and added `slipProfitPreview` to compute payout previews via `viewerPreviewStake` (falling back to `$10` when unauthenticated or without a prior wager).
- Omitted `CombinedProfitPreview` on live and settled (`GRADED`) slip views, and cleared `CombinedProfitPreview` for versus-lobby shared slips in `internal/web/share.go`.
- Updated open, pre-kickoff locked, and public share open/locked slip headers in `web/templates/partials.html` to render inline `data-slip-combined-implied` (`X% implied`) and `data-slip-profit-preview` (`$10 profits $X`) instead of hover-only `title` tooltips.
- Updated `internal/web/slips_test.go` and `internal/web/share_test.go` to cover default `$10`, viewer wager stake (`$25`), pre-kickoff locked slips, live/settled omission, and fixed `$10` on public share pages.

## Deviations

- Kept the existing `CombinedOdds combined` wording in authenticated slip headers so existing tests and layout expectations remain intact, with inline implied chance and profit preview rendered alongside it.

## Open issues

None.

## Next-phase notes

- Task 4 can add `ProfitPreview` (`parlay.FormatProfitPreview(parlay.DefaultPreviewStake, ...)`) to `HighlightParlayView` combo cards and update `docs/concepts/slips.md`.
