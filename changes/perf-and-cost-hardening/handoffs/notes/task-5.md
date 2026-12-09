# Task 5

## Done

- Added `maxIdleLifetime` (15 minutes) to `internal/live/stream.go` and armed a non-resetting `maxDeadline` timer for non-live streams in `ServeSlipWithOptions` that emits `event: bye` and closes the stream when it fires.
- Added `TestStreamSaysByeAtMaxIdleLifetime` in `internal/live/stream_test.go` using `fakeClock`, verifying that repeated `slip-updated` and `board-updated` events do not prevent the 15-minute hard cap from closing a non-live stream with `bye`.
- Updated `docs/concepts/live-updates.md` to document the 15-minute `maxIdleLifetime` hard cap on non-live streams.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

feat(live): cap non-live SSE streams at 15 minutes

Non-live SSE connections previously reset their 3-minute idle deadline on every slip or board update, allowing active tabs to stay open indefinitely and keep the Cloud Run instance billed. Adding a non-resetting 15-minute hard cap bounds every non-live stream to at most 15 minutes.
