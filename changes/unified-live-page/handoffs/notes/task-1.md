## Done

- Added `UserSlipRow` (`Slip`, `GroupName`, `GroupMemberCount`) and `Store.ActiveSlipsForUser(ctx, userID)` in `internal/db/slips.go`.
- Joined `group_members` on `user_id` for strict cross-group scoping, selected `OPEN`/`LOCKED` slips plus `GRADED` slips that still have a leg tied to a `LIVE` or `SCHEDULED` game, and batch-hydrated custom-scope `GameIDs`.
- Added `TestActiveSlipsForUserIsolationAndEligibility` in `internal/db/slips_test.go` covering multi-group member counts, unjoined-group isolation, early-bust `GRADED` eligibility, settled `GRADED` exclusion, custom `GameIDs` hydration, and empty results.
- Verified `go test -short -race ./internal/db -run TestActiveSlipsForUserIsolationAndEligibility` passes.

## Deviations

The `weeks` table column is `week_num` (not `week_number` as written in the design prose), so the query orders by `w.season DESC, w.season_type DESC, w.week_num DESC, s.created_at DESC, s.id DESC`.

## Open issues

None.

## Next-phase notes

Task 2 can implement `ServeManyOptions` and `ServeMany` on `internal/live/stream.go` using the multi-topic fan-in and continuous live-to-idle wind-down flow in the design.
