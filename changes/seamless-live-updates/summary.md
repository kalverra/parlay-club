---
slug: seamless-live-updates
run: 20261128-172101-seamless-live-updates
outcome: done
generated: 2026-11-28T17:51:04Z
---

# Run summary: seamless-live-updates

## Outcome

- Status: done
- Branch: seamless-live-updates
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 27m1s
- Cost: $1.29
- Fresh input tokens: 726526
- Cache read tokens: 30464577
- Cache write tokens: 140979
- Output tokens: 180814

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 2212727 | $0.71 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 29300169 | $0.59 |

## Phases

### Phase 1: Server live-state handshake and pre-game odds SSE tick

Tasks:

- [x] Extend `internal/live` (`Stream`) to emit `event: live-state` (`{"live":bool,"deadlineSec":int}`) on connect and add `WithPreGameOddsTick` + `ServeSlipWithOptions` (`PreGameOdds bool`) with fake-clock unit tests covering live vs. idle state, pre-game tick firing, and cleanup on disconnect, `bye`, and `Shutdown`.
- [x] Wire `mode=pick` on `OPEN` slip pick-board `LiveURL` in `internal/web`, enable `PreGameOdds` in `slipHandlers.events` only for `OPEN` slips with `mode=pick`, register `WithPreGameOddsTick(60*time.Second, ...)` calling `KickPickLines` in `cmd/server` (omitted in sandbox mode), and add handler/integration tests confirming gating and zero extra upstream calls inside the staleness window.

Phase totals: 2 checkpoints, 7m3s, $0.17, 7924019 input / 48150 output / 7719980 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Live-aware client idle policy, status pill, and kickoff wake-up

Tasks:

- [x] Update `web/static/app.js` to handle `event: live-state`, suppress the 3-minute inactivity timer when `live: true` on a visible tab (still closing on hidden/`pagehide` and server `bye`), render and sync `[data-live-status]` / `[data-live-resume]` states (`LIVE` / `Auto-updating`, `Paused · Resume`, `Reconnecting…`) in `partials.html` and `pick.html`, and add template/static tests.
- [x] Emit `data-next-kickoff` on pre-kickoff `LOCKED` slips in `internal/web/slips.go` and `web/templates/slip.html`, wrap slip content in `#slip-shell`, schedule kickoff wake-up and `#slip-shell` in-place mode swaps in `app.js` (replacing `window.location.reload()`), and update/add tests in `internal/web`.

Phase totals: 2 checkpoints, 8m2s, $0.21, 11419532 input / 57912 output / 11184816 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Update `web/static/app.js` to handle `event: live-state`, suppress the 3-minute inactivity timer when `live: true` on a visible tab (still closing on hidden/`pagehide` and server `bye`), render and sync `[data-live-status]` / `[data-live-resume]` states (`LIVE` / `Auto-updating`, `Paused · Resume`, `Reconnecting…`) in `partials.html` and `pick.html`, and add template/static tests.

- `web/static/app.js` consumes the first `live-state` frame and keeps its 3-minute inactivity timer off while the server
  reports `live: true`, so a visible live game stays hands-free until the tab hides, unloads, or the server's 15-minute
  `bye` arrives. `bye`, tab hide, and `pagehide` still close the stream and pause the client.
- A transient EventSource drop flips the status to `Reconnecting…`, and the next handshake after a reconnect refetches
  both partials to cover anything missed. Resume, focus, and interaction behavior is otherwise unchanged.
- The live slip header (`partials.html`) and pick board header (`pick.html`) render `[data-live-status]` (`LIVE` /
  `Auto-updating`) plus a hidden `[data-live-resume]` button (`Paused · Resume`). Every `htmx:afterSwap` and
  `htmx:oobAfterSwap` moves the current state onto a fresh partial, and tapping resume reopens the stream at once.
- Tests: static assertions in `internal/web/static_test.go` cover the `live-state` handler, the idle-timer suppression
  guard, the status/resume selectors, and the post-swap re-apply; template assertions in `slips_test.go` and
  `pick_test.go` cover the rendered controls and their absence on a graded pick board.
- `docs/concepts/live-updates.md` and `docs/reference/routes.md` describe the client policy, the status control, and the
  `live-state` frame.

### Task 4: Emit `data-next-kickoff` on pre-kickoff `LOCKED` slips in `internal/web/slips.go` and `web/templates/slip.html`, wrap slip content in `#slip-shell`, schedule kickoff wake-up and `#slip-shell` in-place mode swaps in `app.js` (replacing `window.location.reload()`), and update/add tests in `internal/web`.

- `internal/web` renders `data-next-kickoff` on the slip page section for a `LOCKED` slip that is not live, using the
  earliest upcoming `SCHEDULED` kickoff from its filtered games. Live, graded, and game-less slips omit it.
- `web/templates/slip.html` wraps the slip body in `#slip-shell` for a smooth in-place swap, and `app.js` replaces
  `window.location.reload()` with an `htmx.ajax` fetch of `#slip-shell` when a panel swap flips `data-live-mode`. The
  outer section is updated first, and a flip to live clears the kickoff marker and timer.
- `app.js` arms one kickoff wake-up when `data-next-kickoff` is within six hours. On fire on a visible tab it closes the
  idle stream, reopens it so the server picks the live window and 25-second tick, and refreshes the partials. Each
  non-live handshake rechecks the window so a page opened early still arms it.
- The leg sheet moved outside `#slip-shell` so the shell swap leaves its dialog and JS bindings intact. The tag dialog
  now looks up its elements on each call and closes from a delegated click, since the swap replaces it.
- Tests: `slips_test.go` asserts `#slip-shell`, the locked pre-kickoff `data-next-kickoff`, and its absence on live and
  graded pages. `static_test.go` asserts the shell swap (no `window.location.reload()`) and the kickoff wake-up wiring.
- `docs/concepts/live-updates.md`, `docs/concepts/slips.md`, and `docs/reference/routes.md` describe the kickoff wake-up
  and the in-place shell swap.

### Phase 3: Brief fade-out highlight on changed odds, scores, and stats

Tasks:

- [x] Add `data-live-key` attributes to pick-board odds/line cells and live slip score, stat, and probability elements in `web/templates/partials.html`, add the 850ms `.live-flash` keyframe animation (with `prefers-reduced-motion` guard) in `web/tailwind/input.css`, regenerate `web/static/app.css`, implement the swap diff in `web/static/app.js`, and add template and static assertions.
- [x] Docs: update `docs/concepts/live-updates.md`, `docs/concepts/data-refresh.md`, and `docs/reference/routes.md` to document `event: live-state`, `?mode=pick` pre-game odds ticks, live-aware idle/pause pill, kickoff wake-up, and change highlights.

Phase totals: 3 checkpoints, 11m5s, $0.90, 11652571 input / 68894 output / 11251805 cache read / 140979 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `data-live-key` attributes to pick-board odds/line cells and live slip score, stat, and probability elements in `web/templates/partials.html`, add the 850ms `.live-flash` keyframe animation (with `prefers-reduced-motion` guard) in `web/tailwind/input.css`, regenerate `web/static/app.css`, implement the swap diff in `web/static/app.js`, and add template and static assertions.

- Pick-board odds and line cells, live game scores and clocks, leg stats and live hit chances, and the parlay's live
  chance now carry stable `data-live-key` attributes in `web/templates/partials.html`.
- `web/static/app.js` snapshots those keys inside the swap target on `htmx:beforeSwap`, then adds `.live-flash` on
  `htmx:afterSwap` only where a key that already existed changed. New keys from another game or filter never flash, and
  a shell swap discards the snapshot instead of flashing the whole page.
- `web/tailwind/input.css` adds an 850ms `live-flash` keyframe that fades `--accent-soft` and an `--accent` outline to
  transparent, with `prefers-reduced-motion: reduce` turning it off. `web/static/app.css` is regenerated.
- `internal/web/slips_test.go` and `pick_test.go` assert the rendered keys, while `static_test.go` asserts the diff
  wiring and the generated CSS animation.
- `docs/concepts/live-updates.md` describes the change flash and its reduced-motion guard.

### Task 6: Docs: update `docs/concepts/live-updates.md`, `docs/concepts/data-refresh.md`, and `docs/reference/routes.md` to document `event: live-state`, `?mode=pick` pre-game odds ticks, live-aware idle/pause pill, kickoff wake-up, and change highlights.

- `docs/concepts/live-updates.md` now documents the `live-state` handshake and its `deadlineSec` values, the live-aware
  idle suppression and status/resume pill, the kickoff wake-up and in-place `#slip-shell` swap, and the `data-live-key`
  change flash with its reduced-motion guard.
- `docs/reference/routes.md` adds `?mode=pick` to the events route and explains the OPEN-only pre-game tick, the
  `data-next-kickoff` wake-up, the `[data-live-status]` and resume control, and the swap-scoped change flash.
- `docs/concepts/data-refresh.md` ties the locked slip's kickoff reconnect to the live window and the 25-second
  `KickLive` tick, alongside the existing 60-second pre-game `KickPickLines` tick.
- `good-vibes docs lint` reports no errors for the three edited docs, and `data-refresh.md` stays inside its 360-line
  budget.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
