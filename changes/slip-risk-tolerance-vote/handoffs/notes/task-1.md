# Task 1

## Done

- Added `internal/db/migrations/0031_slip_risk_votes.sql` creating `slip_risk_votes` with `PRIMARY KEY (slip_id, user_id)`, `CHECK (risk_mode IN ('safe', 'balanced', 'longshot'))`, and `ON DELETE CASCADE` on `slip_id`.
- Added `SlipRiskVote`, `SetSlipRiskVote`, `ClearSlipRiskVote`, `DeleteUserRiskVotesForSlip`, and `RiskVotesForSlip` in `internal/db/risk_votes.go`.
- Updated `latestSchemaVersion` to `31` and `tableNames` in `internal/db/migrate_test.go`, and updated `TestMigration0002PreservesData` in `internal/db/migrate_internal_test.go` to expect schema version `31`.
- Added DB tests in `internal/db/risk_votes_test.go` covering upserts, ordering, clearing, `DeleteUserRiskVotesForSlip`, `CHECK` and foreign-key constraints, and `ON DELETE CASCADE`.

## Deviations

- `internal/db/migrate_internal_test.go` also hardcoded schema version `30` in `TestMigration0002PreservesData`, so it was updated to `31` alongside `internal/db/migrate_test.go`.

## Open issues

None.

## Next-phase notes

- `SetSlipRiskVote(ctx, slipID, userID int64, mode string)` writes `updated_at` using `time.Now().UTC().Format(time.RFC3339)` and takes no `at time.Time` parameter, matching the design.

## Commit

feat(db): add slip_risk_votes table and store methods

Members need a persistent per-slip place to record their risk-tolerance votes so the group's chosen posture survives page reloads and syncs across browsers. Adding the schema migration and store helpers now prepares the service layer to enforce voting rules and resolve the active posture.
