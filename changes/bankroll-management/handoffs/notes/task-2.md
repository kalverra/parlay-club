## Done

- Added `internal/bankroll/math.go` with tracked-wager cutoff, Co-Op/Versus personal-result evaluation from the user's own legs, ledger reconciliation (`ManualTotal`, `SettledWagerPL`, `InPlay`, `TotalBalance`, `Available`), friendly stake rounding, and signed dollar formatting.
- Added `internal/bankroll/sizing.go` with Kelly-inspired variance scaling (hit-chance scaling, boost nudge/cap, `$0.50`/`$1`/`$5` friendly rounding) and week/month/season horizon pacing with per-bet stake and weekly budget labels.
- Added `internal/bankroll/limits.go` with Tuesday-to-Tuesday ET week, ET month, and NFL-season windows, spend/loss usage (including edit-preview slip exclusion), and soft `ok`/`near`/`over` heads-up copy that never blocks a wager.
- Added `internal/bankroll/service.go` with `Summary`, transactional `SetBalance` adjustment recording, `Suggest`, and `LimitState`, loading weeks only when season horizon or season limit needs them.
- Added table-driven `internal/bankroll/bankroll_test.go` covering reconciliation, Versus attribution, pre-tracking exclusion, Kelly and horizon cases, ET limit windows, usage, soft-limit thresholds, and service/store integration including cross-group totals and cross-user isolation; updated `docs/reference/odds-math.md` (and `docs/llms.txt` via docs index).

## Deviations

None.

## Open issues

- The NFL season window is implemented as March 1 ET of the latest known `weeks.season` through March 1 ET of the next year, falling back to the ET calendar year when no weeks are known. This follows the league-year boundary rather than a specific date spelled out in the design.
- `docs/reference/schema.md` has a pre-existing `good-vibes docs lint` summary-length error (247 characters, max 240) from the prior task; it is untouched here.

## Next-phase notes

- `bankroll.New(store)` returns a Service with `Summary(ctx, userID, now)`, `SetBalance(ctx, userID, target, note, now)`, `Suggest(summary, decimalOdds, fairProb, boostPct)`, and `LimitState(summary, candidateOutlay, excludeSlipID)`.
- `Summary.Configured` is false for users with no `bankroll_settings`; balance and entries are zero/empty then, so render onboarding without querying suggestions. `Summary` includes `Settings`, `Balance`, `Entries` (newest first), `Wagers`, and `Weeks` (loaded for season horizon/limit).
- `Suggest` uses the saved `SizingMode`; `Kelly` takes `fairProb` in `(0, 1)` and otherwise falls back to `parlay.DecimalImpliedProb(decimalOdds)`. `Suggestion.Label` is ready for `"Suggested: ..."` copy (for example `"$6 · 0.6u"` or `"$10/bet · $20/wk to last 10 wks"`).
- `LimitState` takes the candidate total outlay (`parlay.TotalOutlay(stake, fee)`) and an optional current slip ID to exclude while editing; it returns `Active`, `Status` (`ok`/`near`/`over`), `Projected`, `Remaining`, `Percent`, `Headline`, and `Summary` without rejecting anything.
- `SetBalance` returns `(entry, changed, error)`; it writes an `adjustment` with default note `"Balance edit"` only when the absolute delta is at least `$0.005` and returns `changed=false` otherwise. Store entry CRUD stays directly usable by `/bankroll` handlers for deposits, withdrawals, edits, and deletes.

## Commit

feat(bankroll): add reconciliation, sizing, limits

Keep balance, sizing, and soft-limit rules deterministic and testable apart from HTTP so later bankroll screens and wager flows share one calculation path.
