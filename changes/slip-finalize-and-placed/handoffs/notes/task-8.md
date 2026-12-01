# Task 8

## Done

- Prefilled `wagerView` in `internal/web/slips.go` when no wager exists on the current slip: `Book` from `User.HomeBook` falling back to `LatestWagerForUser.Book`, `Stake` from `LatestWagerForUser.Stake`, and `Odds` from book-matched combined odds via `db.MatchBookOdds` (falling back to each leg's own price when unquoted).
- Added 1-tap boost preset chips (`0%`, `25%`, `30%`, `50%`) to `slip-wager` in `web/templates/partials.html` with a delegated `[data-boost-preset]` click handler in `web/static/app.js`.
- Updated `setWager` (`PUT /slips/{id}/wagers/me`) in `internal/web/slips.go` to emit `Hx-Trigger: slip-updated` so the export card's placed status refreshes live when saving a wager.
- Expanded `internal/web/wagers_test.go` with `TestMyWagerZeroTypingPrefillAndPlacedRefresh` and assertions for boost preset chips and `Hx-Trigger: slip-updated`.

## Deviations

None.

## Open issues

- Living docs (`docs/concepts/slips.md`, `docs/concepts/export.md`, `docs/reference/routes.md`) remain for Task 9.

## Next-phase notes

- Task 9 can update the living docs for the finalize/reopen/placed lifecycle, export placed bar, and zero-typing wager prefill.

## Commit

Prefill wager form and refresh placed status on save

Saving a wager should take a single tap after placing a finalized slip on a sportsbook. Prefilling the viewer's home book, last stake, and book-matched odds with 1-tap boost chips removes typing, and emitting slip-updated refreshes the export card's placed bar immediately.
