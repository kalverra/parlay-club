# Task 1 notes

## Done

- `live.Stream` now opens every stream with `event: live-state` and data `{"live":bool,"deadlineSec":int}` (900 live,
  180 idle), written right after the SSE headers flush.
- Added `WithPreGameOddsTick(interval, PreGameTick)` and `ServeSlipWithOptions(..., ServeSlipOptions)`; `PreGameOdds`
  starts an interval timer that does not fire on connect.
- `ServeSlip` delegates to `ServeSlipWithOptions` with the zero options, so existing callers are unchanged.
- Fake-clock tests cover the live and idle handshake, interval firing, no-connect fire, no fire without the option, and
  timer cleanup on disconnect, `bye`, and `Shutdown`.
- Updated `docs/concepts/live-updates.md` and made existing SSE readers in `internal/web` and `cmd/server` ignore the
  new handshake frame.

## Deviations

None.

## Open issues

- The pre-game tick is not wired to anything yet. Task 2 passes `PreGameOdds: true` from `slipHandlers.events` for
  `OPEN` slips with `mode=pick` and registers the tick in `cmd/server`.
- `PreGameTick` takes only `weekID`. The caller wraps `refresher.KickPickLines` with a context and must omit the option
  in sandbox mode.
- Every SSE stream now sends a `live-state` frame before any other event. Any remaining test or client that assumes the
  first frame is `slip-updated` must skip it.

## Next-phase notes

- Wire `WithPreGameOddsTick(60*time.Second, ...)` alongside `WithLiveTick` in `cmd/server`, gated on `!cfg.Sandbox`.
- Add `?mode=pick` to the pick board's `LiveURL` and gate `PreGameOdds` on `slip.Status == db.SlipOpen`.
- Phase 2 client work should consume `live-state` to drive the live-aware idle policy and status pill.

## Commit

Emit live-state handshake and pre-game SSE tick

The browser needs the server's chosen stream deadline up front, and open pick boards need periodic line refreshes
without reconnecting. Adding both to the stream keeps the wiring out of the handlers and lets tests cover the timers
with the fake clock.
