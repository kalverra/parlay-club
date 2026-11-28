# Task 2 notes

## Done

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

- The tick is wired and tested, but `web/static/app.js` still closes every stream after 3 minutes of inactivity. Phase 2
  must consume the `live-state` frame before live games stay hands-free.
- `webClock` in `internal/web/pregame_events_test.go` duplicates the fake clock from `internal/live` tests because that
  one is unexported test code. Keep them in step if the `live.Clock` interface changes.
- The integration test fixes the refresh clock, so it proves the staleness short-circuit but not the 15-minute expiry
  crossing; `internal/refresh` already covers the expiry cadence.

## Next-phase notes

- Phase 2 adds `[data-live-status]` and `[data-live-resume]` to the slip header and pick board, suppresses the idle
  timer when `live-state` reports live, and schedules the kickoff wake-up from `data-next-kickoff`.
- Keep the pick board's single `data-live-url`; do not append `mode=pick` from JavaScript, or a swapped partial could
  start a second tick stream.
- When `#slip-shell` swaps in place, preserve the existing `EventSource` so the pre-game tick keeps its cadence.

## Commit

Tick pre-game odds on open pick streams

Open pick boards can now refresh game lines while a person keeps the board open, without reconnecting the SSE stream. The
tick is gated to OPEN slips requested with mode=pick and skipped in sandbox, so the new path cannot spend credits on
locked slips or in replay.
