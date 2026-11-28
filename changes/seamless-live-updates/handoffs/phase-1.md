# Phase 1: Phase 1: Server live-state handshake and pre-game odds SSE tick

## Done

### Task 1: Extend `internal/live` (`Stream`) to emit `event: live-state` (`{"live":bool,"deadlineSec":int}`) on connect and add `WithPreGameOddsTick` + `ServeSlipWithOptions` (`PreGameOdds bool`) with fake-clock unit tests covering live vs. idle state, pre-game tick firing, and cleanup on disconnect, `bye`, and `Shutdown`.

- `live.Stream` now opens every stream with `event: live-state` and data `{"live":bool,"deadlineSec":int}` (900 live,
  180 idle), written right after the SSE headers flush.
- Added `WithPreGameOddsTick(interval, PreGameTick)` and `ServeSlipWithOptions(..., ServeSlipOptions)`; `PreGameOdds`
  starts an interval timer that does not fire on connect.
- `ServeSlip` delegates to `ServeSlipWithOptions` with the zero options, so existing callers are unchanged.
- Fake-clock tests cover the live and idle handshake, interval firing, no-connect fire, no fire without the option, and
  timer cleanup on disconnect, `bye`, and `Shutdown`.
- Updated `docs/concepts/live-updates.md` and made existing SSE readers in `internal/web` and `cmd/server` ignore the
  new handshake frame.

### Task 2: Wire `mode=pick` on `OPEN` slip pick-board `LiveURL` in `internal/web`, enable `PreGameOdds` in `slipHandlers.events` only for `OPEN` slips with `mode=pick`, register `WithPreGameOddsTick(60*time.Second, ...)` calling `KickPickLines` in `cmd/server` (omitted in sandbox mode), and add handler/integration tests confirming gating and zero extra upstream calls inside the staleness window.

- `pickLiveURL` adds `?mode=pick` to the `OPEN` pick board's `data-live-url`; `LOCKED` pick boards and slip pages keep the
  plain events URL, and `GRADED` slips still omit it.
- `slipHandlers.events` passes `PreGameOdds: true` only when `slip.Status == db.SlipOpen` and the request has
  `mode=pick`, so no other stream can spend odds credits.
- `cmd/server` registers `WithPreGameOddsTick(preGameOddsTick, KickPickLines)` beside `WithLiveTick`, both inside the
  existing `!cfg.Sandbox` branch.
- Handler tests cover the gating matrix (open pick board, open slip page, locked pick board, graded slip). An integration
  test wires a real `refresh.Service` and proves a second tick inside the 15-minute staleness window makes zero extra
  Parlay API line calls.
- `docs/concepts/live-updates.md`, `docs/concepts/data-refresh.md`, and `docs/reference/routes.md` describe the
  `mode=pick` gate and the 60-second tick.

## Deviations

None.

## Open issues

### Task 1

- The pre-game tick is not wired to anything yet. Task 2 passes `PreGameOdds: true` from `slipHandlers.events` for
  `OPEN` slips with `mode=pick` and registers the tick in `cmd/server`.
- `PreGameTick` takes only `weekID`. The caller wraps `refresher.KickPickLines` with a context and must omit the option
  in sandbox mode.
- Every SSE stream now sends a `live-state` frame before any other event. Any remaining test or client that assumes the
  first frame is `slip-updated` must skip it.

### Task 2

- The tick is wired and tested, but `web/static/app.js` still closes every stream after 3 minutes of inactivity. Phase 2
  must consume the `live-state` frame before live games stay hands-free.
- `webClock` in `internal/web/pregame_events_test.go` duplicates the fake clock from `internal/live` tests because that
  one is unexported test code. Keep them in step if the `live.Clock` interface changes.
- The integration test fixes the refresh clock, so it proves the staleness short-circuit but not the 15-minute expiry
  crossing; `internal/refresh` already covers the expiry cadence.

## Next-phase notes

### Task 1

- Wire `WithPreGameOddsTick(60*time.Second, ...)` alongside `WithLiveTick` in `cmd/server`, gated on `!cfg.Sandbox`.
- Add `?mode=pick` to the pick board's `LiveURL` and gate `PreGameOdds` on `slip.Status == db.SlipOpen`.
- Phase 2 client work should consume `live-state` to drive the live-aware idle policy and status pill.

### Task 2

- Phase 2 adds `[data-live-status]` and `[data-live-resume]` to the slip header and pick board, suppresses the idle
  timer when `live-state` reports live, and schedules the kickoff wake-up from `data-next-kickoff`.
- Keep the pick board's single `data-live-url`; do not append `mode=pick` from JavaScript, or a swapped partial could
  start a second tick stream.
- When `#slip-shell` swaps in place, preserve the existing `EventSource` so the pre-game tick keeps its cadence.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `docs/concepts/data-refresh.md`
- `docs/concepts/live-updates.md`
- `docs/reference/routes.md`
- `internal/live/pregame_test.go`
- `internal/live/stream.go`
- `internal/live/stream_test.go`
- `internal/web/export_test.go`
- `internal/web/pick.go`
- `internal/web/pick_test.go`
- `internal/web/pregame_events_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 600ms, lint 5s, test 9.7s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
