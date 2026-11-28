# Phase 2: Phase 2: Live-aware client idle policy, status pill, and kickoff wake-up

## Done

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

## Deviations

### Task 3

- The live header's `LIVE` pill dropped its `uppercase` class so `Reconnecting…` keeps the casing the design asks for.

### Task 4

- The design wraps slip content but does not say where the leg sheet goes. It stays in the section, outside
  `#slip-shell`, so the shell swap does not orphan the sheet's cached element and close listener.
- `slipPageData` grew past the cyclomatic limit, so the locked/live gate lives in `lockedNextKickoff` rather than inline.
- Docs budgets forced shorter prose in `slips.md` and `live-updates.md`; the mechanics still read the same.

## Open issues

### Task 3

- The kickoff wake-up (`data-next-kickoff`) and the in-place `#slip-shell` swap are the next task. `app.js` still calls
  `window.location.reload()` when `data-live-mode` flips, and `TestAppJSReloadsWhenLiveModeFlips` still asserts it.
- A resume gesture fires `pointerdown` (activity handler) and `click` (resume button) in that order, so `resumeLive` can
  run twice; the second call only re-triggers partial refreshes and `hx-sync="this:drop"` drops the duplicate request.
- `liveServerLive` is not reset when the stream closes, so it stays true until the next handshake. That only suppresses a
  timer for the few milliseconds before the handshake lands, and it keeps a live reconnect from arming a stale 3-minute
  window.

### Task 4

- A live-to-not-live flip (grading) swaps the shell but leaves `data-live-url` and the client's `liveURL` set. The server
  answers any reopen with `bye`, so the client pauses instead of looping, but the page keeps one obsolete stream URL
  until the next full load.
- The kickoff wake-up only fires on a visible tab. A wake that comes due while hidden waits for the next visibility
  resume, which opens the stream correctly.
- Kickoff timing depends on the browser clock agreeing with the server's `IsLive` window; the two-second delay covers
  normal skew but not a badly wrong device clock.

## Next-phase notes

### Task 3

- Wrap slip content in `#slip-shell` without moving `data-live-url` off the outer `<section>`; the EventSource and its
  pre-game/live tick cadence must survive the swap.
- The shell swap replaces the live header, so keep the existing `renderLiveStatus()` calls on `htmx:afterSwap` (they
  already cover it) instead of adding a second path.
- Replace `window.location.reload()` with the `htmx.ajax` shell swap and update `TestAppJSReloadsWhenLiveModeFlips` to
  the new behavior at the same time.
- Add `data-next-kickoff` to the page section only for `LockedIn && !LiveMode` slips, and reopen the stream when it
  fires so the server enters its live window.

### Task 4

- The Phase 3 flash work sits on `htmx:beforeSwap`/`afterSwap` snapshots. The shell swap runs inside `afterSwap`; keep
  `data-live-key` scoping to the swap target so a shell replacement does not flash every value at once.
- Reuse `renderLiveStatus()` after the shell swap; it already runs on the follow-up `afterSwap`.
- If a later phase removes `data-live-url` for graded slips in place, read the new shell's live state before reusing the
  current `liveURL`.

## Files touched

- `docs/concepts/live-updates.md`
- `docs/concepts/slips.md`
- `docs/reference/routes.md`
- `internal/web/pick_test.go`
- `internal/web/slips.go`
- `internal/web/slips_test.go`
- `internal/web/static_test.go`
- `web/static/app.js`
- `web/templates/partials.html`
- `web/templates/pick.html`
- `web/templates/slip.html`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: generate reused, lint 4.5s, test 9.6s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
