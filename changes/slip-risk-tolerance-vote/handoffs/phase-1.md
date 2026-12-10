# Phase 1: Phase 1: Add `slip_risk_votes` table and `slips.Service` voting rules

## Done

### Task 1: Add `internal/db/migrations/0031_slip_risk_votes.sql`, CRUD queries in…

- Added `internal/db/migrations/0031_slip_risk_votes.sql` creating `slip_risk_votes` with `PRIMARY KEY (slip_id, user_id)`, `CHECK (risk_mode IN ('safe', 'balanced', 'longshot'))`, and `ON DELETE CASCADE` on `slip_id`.
- Added `SlipRiskVote`, `SetSlipRiskVote`, `ClearSlipRiskVote`, `DeleteUserRiskVotesForSlip`, and `RiskVotesForSlip` in `internal/db/risk_votes.go`.
- Updated `latestSchemaVersion` to `31` and `tableNames` in `internal/db/migrate_test.go`, and updated `TestMigration0002PreservesData` in `internal/db/migrate_internal_test.go` to expect schema version `31`.
- Added DB tests in `internal/db/risk_votes_test.go` covering upserts, ordering, clearing, `DeleteUserRiskVotesForSlip`, `CHECK` and foreign-key constraints, and `ON DELETE CASCADE`.

### Task 2: Add `ErrInvalidRiskMode`, `SetRiskVote`, `ResolveRiskPosture`, and `RemoveMember` vote…

- Added `ErrInvalidRiskMode` and `(*Service).SetRiskVote` in [rules.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/rules.go) to validate modes (`""`, `"safe"`, `"balanced"`, `"longshot"`), enforce slip membership and `OPEN` status, skip no-op updates, and publish `slip:{id}` on change.
- Added `RiskPosture` and `ResolveRiskPosture` in [rules.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/rules.go) to tally votes and resolve the group's mode with deterministic tie-breaking (`Balanced` if tied for the lead, else `Safe` over `Longshot`, defaulting to `Balanced` with `Voted: false` when empty).
- Updated `(*Service).RemoveMember` in [rules.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/rules.go) to delete the departed member's risk vote via `DeleteUserRiskVotesForSlip`.
- Added unit tests in [risk_votes_test.go](file:///Users/adamhamrick/Projects/parlay-club/.good-vibes/worktrees/slip-risk-tolerance-vote/internal/slips/risk_votes_test.go) covering set/replace/clear, no-op notification suppression, non-member/invalid-mode/finalized rejections, reopen, `RemoveMember` cleanup, and `ResolveRiskPosture` tie-breaking.

## Deviations

### Task 1

- `internal/db/migrate_internal_test.go` also hardcoded schema version `30` in `TestMigration0002PreservesData`, so it was updated to `31` alongside `internal/db/migrate_test.go`.

## Open issues

None.

## Next-phase notes

### Task 1

- `SetSlipRiskVote(ctx, slipID, userID int64, mode string)` writes `updated_at` using `time.Now().UTC().Format(time.RFC3339)` and takes no `at time.Time` parameter, matching the design.

### Task 2

- `slips.ErrInvalidRiskMode` should be added to `ruleErrors` in `internal/web/slips.go` so `h.respondError` maps invalid risk modes to HTTP 422.
- `slips.ResolveRiskPosture(votes)` returns `RiskPosture{Mode, Voted, Safe, Balanced, Longshot}`, which provides both the resolved `board.RiskMode` and the per-option counts for `RiskVoteView`.

## Files touched

- `internal/db/migrate_internal_test.go`
- `internal/db/migrate_test.go`
- `internal/db/migrations/0031_slip_risk_votes.sql`
- `internal/db/risk_votes.go`
- `internal/db/risk_votes_test.go`
- `internal/slips/risk_votes_test.go`
- `internal/slips/rules.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 800ms, lint reused, test reused; skipped: gv-fix (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
