# Task 4 notes

## Done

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

- The design wraps slip content but does not say where the leg sheet goes. It stays in the section, outside
  `#slip-shell`, so the shell swap does not orphan the sheet's cached element and close listener.
- `slipPageData` grew past the cyclomatic limit, so the locked/live gate lives in `lockedNextKickoff` rather than inline.
- Docs budgets forced shorter prose in `slips.md` and `live-updates.md`; the mechanics still read the same.

## Open issues

- A live-to-not-live flip (grading) swaps the shell but leaves `data-live-url` and the client's `liveURL` set. The server
  answers any reopen with `bye`, so the client pauses instead of looping, but the page keeps one obsolete stream URL
  until the next full load.
- The kickoff wake-up only fires on a visible tab. A wake that comes due while hidden waits for the next visibility
  resume, which opens the stream correctly.
- Kickoff timing depends on the browser clock agreeing with the server's `IsLive` window; the two-second delay covers
  normal skew but not a badly wrong device clock.

## Next-phase notes

- The Phase 3 flash work sits on `htmx:beforeSwap`/`afterSwap` snapshots. The shell swap runs inside `afterSwap`; keep
  `data-live-key` scoping to the swap target so a shell replacement does not flash every value at once.
- Reuse `renderLiveStatus()` after the shell swap; it already runs on the follow-up `afterSwap`.
- If a later phase removes `data-live-url` for graded slips in place, read the new shell's live state before reusing the
  current `liveURL`.

## Commit

Wake slip streams at kickoff and swap shells

Locked slips sat on an idle stream chosen before kickoff, so the live window never started without a reload. The page now
reconnects at kickoff and swaps its body in place when live mode changes, keeping the stream connected through the
transition.
