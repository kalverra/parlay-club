# Phase 1: Phase 1: Cross-group active slip query and continuous multi-topic SSE stream

## Done

### Task 1: Add `UserSlipRow` and `ActiveSlipsForUser` to `internal/db/slips.go` (joining…

- Added `UserSlipRow` (`Slip`, `GroupName`, `GroupMemberCount`) and `Store.ActiveSlipsForUser(ctx, userID)` in `internal/db/slips.go`.
- Joined `group_members` on `user_id` for strict cross-group scoping, selected `OPEN`/`LOCKED` slips plus `GRADED` slips that still have a leg tied to a `LIVE` or `SCHEDULED` game, and batch-hydrated custom-scope `GameIDs`.
- Added `TestActiveSlipsForUserIsolationAndEligibility` in `internal/db/slips_test.go` covering multi-group member counts, unjoined-group isolation, early-bust `GRADED` eligibility, settled `GRADED` exclusion, custom `GameIDs` hydration, and empty results.
- Verified `go test -short -race ./internal/db -run TestActiveSlipsForUserIsolationAndEligibility` passes.

### Task 2: Add `ServeManyOptions` and `ServeMany(w, r, slipIDs, weekIDs, opts)` to…

- Added `ServeManyOptions` (`ContinuousLive bool`) and `Stream.ServeMany(w, r, slipIDs, weekIDs, opts)` in `internal/live/stream.go`.
- Deduplicated `slipIDs` and `weekIDs`, emitting `live-state` (`{"live":false,"deadlineSec":0}`) and `bye` immediately when both slices are empty.
- Added `subscribeTopics` fan-in helper (zero extra goroutines for 0 or 1 topic; `stop` channel + `sync.WaitGroup` + `unsub` cleanup for multiple topics) and `liveWeeks` deduplicated live-week filter.
- Implemented `ContinuousLive: true` streaming without the 15-minute live cutoff, running `liveTick(0, weekID)` once per live week on connect and on each tick, and winding down to `live-state` (`{"live":false,"deadlineSec":180}`) with 3-minute idle and 15-minute hard-cap deadlines when all weeks leave their live window (checked on `liveTick`, or on `ping` if no `liveTick` is configured).
- Added `-race` tests in `internal/live/stream_test.go` covering multi-topic fan-in, continuous live ticks, live-to-idle wind-down (idle deadline and hard cap), non-continuous live deadline, empty inputs, client disconnect, and `Shutdown`, and verified `go test -short -race -v ./internal/live/...` passes.

## Deviations

### Task 1

The `weeks` table column is `week_num` (not `week_number` as written in the design prose), so the query orders by `w.season DESC, w.season_type DESC, w.week_num DESC, s.created_at DESC, s.id DESC`.

## Open issues

None.

## Next-phase notes

### Task 1

Task 2 can implement `ServeManyOptions` and `ServeMany` on `internal/live/stream.go` using the multi-topic fan-in and continuous live-to-idle wind-down flow in the design.

### Task 2

Phase 2 can wire `GET /live/events` directly to `Stream.ServeMany(w, r, slipIDs, weekIDs, live.ServeManyOptions{ContinuousLive: true})`.

## Files touched

- `internal/db/slips.go`
- `internal/db/slips_test.go`
- `internal/live/stream.go`
- `internal/live/stream_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint reused, test 2.8s, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
