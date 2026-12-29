# Phase 1: Phase 1: Bankroll storage, wager reconciliation, and pure sizing math

## Done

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

## Deviations

None.

## Open issues

### Task 1

- `UserWagersForBankroll` excludes `DRAFT` slips so uncommitted drafts never affect bankroll balance or limits.
- `UpsertWager` keeps its existing signature and stamps timestamps from wall-clock `time.Now()`; tests needing fixed timestamps can update rows directly or compare bounds.

### Task 2

- The NFL season window is implemented as March 1 ET of the latest known `weeks.season` through March 1 ET of the next year, falling back to the ET calendar year when no weeks are known. This follows the league-year boundary rather than a specific date spelled out in the design.
- `docs/reference/schema.md` has a pre-existing `good-vibes docs lint` summary-length error (247 characters, max 240) from the prior task; it is untouched here.

## Next-phase notes

### Task 1

- `internal/bankroll` can read settings with `BankrollSettingsForUser` (returns `found=false` for unconfigured users) and save with `UpsertBankrollSettings`, which applies defaults for zero-value modes/periods and preserves the original `TrackedSince`.
- `CreateBankrollEntry` also creates `bankroll_settings` with `TrackedSince` at the first entry time when missing; `BankrollEntriesForUser` returns newest-first entries for ledger history.
- `BankrollWager` embeds `Wager` and exposes `Mode`, `Status`, `Result`, `Season`, and `OwnLegs` (`nil` for Co-Op, own legs in leg-ID order for Versus). Pre-0046 wagers have zero `CreatedAt`/`UpdatedAt` and empty DB strings, so reconcile only when `CreatedAt` is non-zero and not before `TrackedSince`.
- Store errors for handlers to map: `ErrBankrollEntryNotFound`, `ErrBankrollEntryInvalid`, `ErrBankrollEntryNoteTooLong`, `ErrBankrollSettingsInvalid`.

### Task 2

- `bankroll.New(store)` returns a Service with `Summary(ctx, userID, now)`, `SetBalance(ctx, userID, target, note, now)`, `Suggest(summary, decimalOdds, fairProb, boostPct)`, and `LimitState(summary, candidateOutlay, excludeSlipID)`.
- `Summary.Configured` is false for users with no `bankroll_settings`; balance and entries are zero/empty then, so render onboarding without querying suggestions. `Summary` includes `Settings`, `Balance`, `Entries` (newest first), `Wagers`, and `Weeks` (loaded for season horizon/limit).
- `Suggest` uses the saved `SizingMode`; `Kelly` takes `fairProb` in `(0, 1)` and otherwise falls back to `parlay.DecimalImpliedProb(decimalOdds)`. `Suggestion.Label` is ready for `"Suggested: ..."` copy (for example `"$6 · 0.6u"` or `"$10/bet · $20/wk to last 10 wks"`).
- `LimitState` takes the candidate total outlay (`parlay.TotalOutlay(stake, fee)`) and an optional current slip ID to exclude while editing; it returns `Active`, `Status` (`ok`/`near`/`over`), `Projected`, `Remaining`, `Percent`, `Headline`, and `Summary` without rejecting anything.
- `SetBalance` returns `(entry, changed, error)`; it writes an `adjustment` with default note `"Balance edit"` only when the absolute delta is at least `$0.005` and returns `changed=false` otherwise. Store entry CRUD stays directly usable by `/bankroll` handlers for deposits, withdrawals, edits, and deletes.

## Files touched

- `docs/llms.txt`
- `docs/reference/odds-math.md`
- `docs/reference/schema.md`
- `internal/bankroll/bankroll_test.go`
- `internal/bankroll/limits.go`
- `internal/bankroll/math.go`
- `internal/bankroll/service.go`
- `internal/bankroll/sizing.go`
- `internal/db/bankroll.go`
- `internal/db/bankroll_test.go`
- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0046_bankroll.sql`
- `internal/db/slips.go`
- `internal/db/wagers.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix changed: docs/reference/odds-math.md, generate 600ms, mod 0s, lint 18.6s, test 4.9s, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
