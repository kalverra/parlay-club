## Done

- Added `ServeManyOptions` (`ContinuousLive bool`) and `Stream.ServeMany(w, r, slipIDs, weekIDs, opts)` in `internal/live/stream.go`.
- Deduplicated `slipIDs` and `weekIDs`, emitting `live-state` (`{"live":false,"deadlineSec":0}`) and `bye` immediately when both slices are empty.
- Added `subscribeTopics` fan-in helper (zero extra goroutines for 0 or 1 topic; `stop` channel + `sync.WaitGroup` + `unsub` cleanup for multiple topics) and `liveWeeks` deduplicated live-week filter.
- Implemented `ContinuousLive: true` streaming without the 15-minute live cutoff, running `liveTick(0, weekID)` once per live week on connect and on each tick, and winding down to `live-state` (`{"live":false,"deadlineSec":180}`) with 3-minute idle and 15-minute hard-cap deadlines when all weeks leave their live window (checked on `liveTick`, or on `ping` if no `liveTick` is configured).
- Added `-race` tests in `internal/live/stream_test.go` covering multi-topic fan-in, continuous live ticks, live-to-idle wind-down (idle deadline and hard cap), non-continuous live deadline, empty inputs, client disconnect, and `Shutdown`, and verified `go test -short -race -v ./internal/live/...` passes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 2 can wire `GET /live/events` directly to `Stream.ServeMany(w, r, slipIDs, weekIDs, live.ServeManyOptions{ContinuousLive: true})`.
