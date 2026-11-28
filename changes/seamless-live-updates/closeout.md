# Close-out

## Overview

```mermaid
flowchart LR
  Page["Slip page or pick board (one EventSource)"] -->|"GET /slips/{id}/events"| Stream["live.Stream"]
  Stream -->|"first frame"| Handshake["live-state {live, deadlineSec}"]
  Stream -->|"?mode=pick, OPEN slips only"| Lines["60s KickPickLines tick (15m staleness, 50-credit floor)"]
  Stream -->|"25s in the live window"| ESPN["KickLive (free ESPN only)"]
  Lines --> Signal["slip-updated / board-updated"]
  ESPN --> Signal
  Signal --> Swap["HTMX partial swap"]
  Swap --> Flash["data-live-key diff -> 850ms flash"]
  Handshake --> Idle["Live-aware idle policy: no 3m freeze while live; status pill + resume"]
  Locked["Locked slip before kickoff"] -->|"data-next-kickoff within 6h"| Wake["Kickoff wake-up: reconnect at kickoff + 2s"]
  Wake --> Stream
  Swap -->|"data-live-mode flips"| Shell["In-place #slip-shell swap, stream stays open"]
```

## Consequences

- Easier: a visible live slip now stays connected hands-free until the server's 15-minute cap, and the header says whether it is live, reconnecting, or paused instead of freezing silently.
- Easier: an open pick board refreshes game lines on its own while someone is looking, bounded by the existing 15-minute staleness window and the 50-credit floor. Worst case is 3 Parlay credits per 15 minutes, and The Odds API is never called.
- Easier: a slip opened more than 30 minutes before kickoff reconnects itself at kickoff, and live-mode flips swap the shell in place rather than reloading the page, so the stream and its tick cadence survive the transition.
- Easier: changed odds, scores, and stats flash briefly, so an in-place update is noticeable without being jarring.
- Easier: every decision to spend pre-game credits passes one gate: `OPEN` plus `mode=pick` in the events handler. The tick itself is registered once in `cmd/server` and omitted in sandbox.
- Harder: two clocks now govern a stream, the server's live/idle window and the client's live-aware idle policy. If they disagree, a live page freezes or a dead stream stays billed.
- Harder: the pre-game tick rides on a user-held stream, so every new stream entry point has to decide deliberately whether it may spend odds credits.
- Harder: the slip body is now replaceable DOM. New interactive controls inside `#slip-shell` must delegate events or re-bind after a swap, and the leg sheet had to move outside the shell.
- Harder: change flashes depend on stable keys and a swap target with an `id`. A key that encodes the changing value, or an id-less target, loses the flash without an error.
- Revisit: the flash and pill were checked by template and static assertions, not by eye. Phone-width feel across the three themes is still unconfirmed.
- Revisit: a live-to-not-live transition (grading) swaps the shell but leaves `data-live-url` and the client's `liveURL` set, so the page keeps one obsolete stream URL until the next full load.
- Revisit: `docs/concepts/data-refresh.md` sits exactly at its 360-line budget.

## Alternatives considered

- Keep streams open without deadlines. Rejected because Cloud Run could no longer scale to zero and every open stream bills the instance. The 15-minute live cap plus immediate close on hidden tabs and `pagehide` keeps live viewing hands-free without that cost.
- Run a scheduled background poller for pre-game odds. Rejected because it spends credits and keeps an instance warm with nobody picking. Binding the tick to an active `OPEN` pick-board stream spends only while someone is watching.
- Refresh the selected game's props on the periodic tick. Rejected in favor of game lines only. Per-game props would tie the stream URL to the selected game, forcing a reconnect on every game switch, and would press on the 150-credit props floor. Props stay on demand through game selection and "Refresh odds."
- Let the client infer whether it got the live or idle deadline. Rejected in favor of the server's `live-state` frame, so the browser never guesses and the two policies stay in step.
- Reload the page when `data-live-mode` flips. Rejected because it flashes the page and drops the stream. Swapping `#slip-shell` in place keeps the EventSource, the pre-game tick, and the live tick connected.
- Flash every value after a swap, or diff by DOM position. Rejected because it flashes on navigation and game switches. Snapshotting stable `data-live-key` values inside the swap target flashes only values that actually changed.

## Implementation notes

- The design's example key included a book segment, but `PickRowView` has no book field. Keys use row identity (`game:market:team:player:side`) plus a `:price` or `:line` suffix, and the shared over/under line keys its group.
- The design named one `score:{gameID}` key. Score and clock are separate elements, so each carries its own key.
- Review found the row key copied at every template call site. It now comes from one `pickRowKey` helper in `render.go`, which covers both `PickRowView` and `LegHighlightView`. A key change should stay in that helper.
- The design did not place the leg sheet. It lives outside `#slip-shell` so a shell swap cannot orphan its dialog or close listener; the tag dialog looks up its elements on each call and closes from a delegated click.
- `slipPageData` crossed the cyclomatic limit, so the locked/live gate that decides `data-next-kickoff` lives in `lockedNextKickoff` rather than inline.
- The live pill dropped its `uppercase` class so `Reconnecting…` keeps ordinary casing.
- `liveServerLive` is not reset when a stream closes. It stays true until the next handshake, which briefly suppresses the idle timer and keeps a live reconnect from arming a stale 3-minute window.
- Matching a swap to its snapshot uses the target's `id`. A target without an id gets no flash rather than a guess, so future dynamic cells should keep an id.
- Under `prefers-reduced-motion` the animation never fires, so `.live-flash` removal falls back to a 1-second timer.
- `liveSwapRoot()` reads `htmx:afterSwap`'s `detail.elt` because `detail.target` is the detached old node for `outerHTML` swaps, which is what the pick board and slip panel use.
- The pre-game integration test pins the refresh clock, so it proves the staleness short-circuit but not a 15-minute expiry crossing. `internal/refresh` covers that cadence.
- The docs split is a judgment worth keeping: `live-updates.md` is the single narrative source for stream and client behavior, and routes, data refresh, and slips link to it. `data-refresh.md` is at its line budget, so the next addition there needs a trim.

## Follow-ups

- Run a manual phone-width pass at 375px on a real slip and pick board across Paper & Turf, RedZone, and 90s Almanac. Check that the live pill and resume button do not wrap, and that the 850ms flash feels right on odds, scores, and stats.
- Clear the live state on a live-to-not-live shell swap: remove `data-live-url` from the section and reset the client's `liveURL` so a graded slip stops carrying an obsolete stream URL until the next full load.
- Reset `liveServerLive` in `closeLive()` so a reopen never starts from a stale live flag.
- Trim `docs/concepts/data-refresh.md` below its 360-line budget before adding more to it.
- Consider deriving the kickoff wake-up from a server-sent remaining-seconds value instead of an ISO timestamp, so a badly wrong device clock cannot miss the wake-up.
