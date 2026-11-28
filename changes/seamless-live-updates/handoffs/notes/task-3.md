# Task 3 notes

## Done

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

## Deviations

- The live header's `LIVE` pill dropped its `uppercase` class so `Reconnecting…` keeps the casing the design asks for.

## Open issues

- The kickoff wake-up (`data-next-kickoff`) and the in-place `#slip-shell` swap are the next task. `app.js` still calls
  `window.location.reload()` when `data-live-mode` flips, and `TestAppJSReloadsWhenLiveModeFlips` still asserts it.
- A resume gesture fires `pointerdown` (activity handler) and `click` (resume button) in that order, so `resumeLive` can
  run twice; the second call only re-triggers partial refreshes and `hx-sync="this:drop"` drops the duplicate request.
- `liveServerLive` is not reset when the stream closes, so it stays true until the next handshake. That only suppresses a
  timer for the few milliseconds before the handshake lands, and it keeps a live reconnect from arming a stale 3-minute
  window.

## Next-phase notes

- Wrap slip content in `#slip-shell` without moving `data-live-url` off the outer `<section>`; the EventSource and its
  pre-game/live tick cadence must survive the swap.
- The shell swap replaces the live header, so keep the existing `renderLiveStatus()` calls on `htmx:afterSwap` (they
  already cover it) instead of adding a second path.
- Replace `window.location.reload()` with the `htmx.ajax` shell swap and update `TestAppJSReloadsWhenLiveModeFlips` to
  the new behavior at the same time.
- Add `data-next-kickoff` to the page section only for `LockedIn && !LiveMode` slips, and reopen the stream when it
  fires so the server enters its live window.

## Commit

Keep live streams open through live games

A live game froze after three minutes of watching because the client's idle timer ignored what the server already knew.
The client now reads the live-state handshake, drops its own timer during live windows, and shows whether updates are
running or paused so a quiet slip never leaves the reader guessing.
