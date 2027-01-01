---
id: live-updates
title: Live updates
type: concept
summary: How a slip page hears about changes through one SSE stream, and how the hub, deadlines, and client reconnect keep that stream cheap.
tags: [live, sse, hub, eventsource, deadlines, hub-topics]
---

# Live updates

## Overview

```mermaid
flowchart LR
  Page["Slip / Live"] -->|"GET /slips/{id}/events<br/>/live/events"| Stream["live.Stream"]
  Stream -->|"IsLive: connect + every 25s"| Tick["WithLiveTick -> KickLive"]
  Tick -->|"SyncLive (free ESPN only)"| Hub["Hub (slip:{id}, week:{weekID})"]
  Slips["internal/slips / internal/refresh"] -->|"Publish after commit"| Hub
  Hub -->|"slip-updated / board-updated"| Stream
  Stream -->|"SSE signal (data: {})"| Page
```

A slip page keeps one `EventSource` open. Events carry no HTML; they only say that something changed. The page then
refetches the partials it already shows, so every person gets fresh data without per-person HTML crossing the hub.

## Signals, not payloads

A change signal never includes slip data. It names a topic, and the browser reacts by asking HTMX to refresh.

- `slip-updated` refreshes the slip panel and its activity. Every committed slip mutation sends it, including a vote, so
  each open hub refetches its tallies.
- `board-updated` refreshes the game board.

This keeps the hub small, avoids leaking one person's view to another, and means a missed event does no harm: the next
refetch catches up.

## Hub (`internal/live`)

The hub is an in-memory fan-out keyed by string topics. It knows nothing about slips, weeks, or groups.

- `Subscribe(topic)` returns a receive-only channel and an unsubscribe func. The channel holds one signal.
- `Publish(topic)` never blocks. If a listener's buffer is already full, the signal is dropped because one wake-up is
  enough for a burst.
- Unsubscribe is safe to call more than once and removes the topic when its last listener leaves.
- The zero value `Hub` is ready to use.

Topics are plain strings:

| Topic           | Published by               | Meaning                             |
| --------------- | -------------------------- | ----------------------------------- |
| `slip:{id}`     | `internal/slips`           | A mutation committed on that slip   |
| `week:{weekID}` | `internal/refresh`         | Games or odds changed for that week |

`internal/slips` publishes `slip:{id}` once, after the transaction commits. A `Publisher` is one method,
`Publish(topic string)`, so `*live.Hub` satisfies it and tests can record topics. Group scoping later means prefixing a
group id; the hub does not need to change.

The hub lives in the process. It only works because the app runs as a single Cloud Run instance.

## Sandbox stages

The Sunday sandbox uses the same hub and the same signals. A stage change rebuilds the morning, runs the real refresh,
and records its scripted grades; the refresh publishes `week:{weekID}` when games or odds change, and the slip service
publishes `slip:{id}` for each committed lock or grade. The acting browser reloads from the route's `HX-Refresh`, while
other connected clients refetch committed state after those signals.

A reset publishes an explicit final `week:{weekID}` and `slip:{id}` after its writes commit. Deleting and recreating
equivalent rows need not look like a source change, so the explicit signal tells every subscriber that the baseline is
ready. The same explicit signal follows a stage that rebuilds the slip. Signals are still sent only after the writes
commit; auth cookies and SSE deadlines stay on real time even while the stage clock moves.

## Streams (`GET /slips/{id}/events` and `GET /live/events`)

`live.Stream.ServeSlip` serves one connection for one slip and its week.

- If the slip is already `GRADED`, the handler sends `event: bye` and returns at once without opening a stream.
- It subscribes to `slip:{id}` and `week:{weekID}` and unsubscribes when the request ends.
- Its first frame is a live-state event carrying `{"live":<bool>,"deadlineSec":<int>}`, sent as soon as the headers
  flush. The browser learns which deadline the server chose (900 seconds while live, 180 otherwise) instead of guessing.
- It sends `event: slip-updated` or `event: board-updated` with `data: {}`.
- It sends a `: ping` comment every 25 seconds so proxies keep the connection open.
- When configured with `WithLiveTick` (25 seconds calling `KickLive` in production, omitted in sandbox mode) and the
  week is in its live window, it invokes the tick callback on connect and every 25 seconds while the stream remains
  open, stopping its timer on client disconnect, `bye` deadline, or `Shutdown`.
- When configured with a pre-game odds tick and opened with the PreGameOdds option, it invokes the callback every
  interval but not on connect, because opening the pick board already refreshes lines. The handler sets the option only
  for an `OPEN` slip requested with `mode=pick`. The timer stops with the stream on disconnect, `bye`, or `Shutdown`.
  Production passes 60 seconds calling KickPickLines and omits the option in sandbox mode.
- It sets `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive`, and
  `X-Accel-Buffering: no`, and flushes every frame.

`live.Stream.ServeMany` serves `GET /live/events` over one SSE connection spanning every active or live-eligible slip
and week across the user's joined groups (via ActiveSlipsForUser).

- It deduplicates slip and week IDs. When both are empty, it sends a live-state event with live false and deadlineSec 0,
  followed by bye, and returns immediately.
- It subscribes to every slip and week topic and unsubscribes cleanly on disconnect, deadline, or `Shutdown`.
- The `/live` handler enables continuous live mode. While any tracked week is in its live window, the stream sends live
  true with deadlineSec 0, skips the 15-minute live cutoff, and runs the live tick once per live week on connect and
  every 25 seconds.
- On each live tick (or ping when no live tick is configured), if every tracked week has left its live window, the
  stream stops the live tick, sends live-state with live false and deadlineSec 180, and arms the standard 3-minute idle
  deadline plus 15-minute hard cap, ending with bye so forgotten tabs wind down cleanly after games finish.

### Deadlines

An open stream keeps the instance billed, so every stream ends itself.

- **Single-slip live window:** when a game in the week is live or kicks off soon, `ServeSlip` may live 15 minutes. The
  window is fixed from the start; events do not extend it.
- **Continuous multi-slip live window (`/live/events`):** ServeMany with continuous live mode stays open with no
  15-minute cutoff while any tracked week is live, then transitions to the idle rules below once all tracked weeks leave
  their live window.
- **Otherwise (idle):** the stream closes after 3 minutes without an event, or after a 15-minute hard cap from connect.
  Each slip-updated or board-updated signal resets the 3-minute idle timer, never the 15-minute hard cap.

At either deadline the server sends `event: bye` and returns. The `bye` tells the client this was planned, not a
failure, so it pauses and waits for user interaction, window focus, or the tab to become visible instead of reconnecting
at once.

### Shutdown

When the instance stops, the server calls `Stream.Shutdown` before `http.Server.Shutdown` begins. The call closes the
stream's `done` channel once, and every open `ServeSlip` or `ServeMany` returns at its next loop step without sending
`bye`. The browser's `EventSource` then reconnects on its own after the usual retry delay, landing on the replacement
instance. `bye` stays reserved for the stream's own deadlines. Calling `Shutdown` twice is safe, and a stream that
starts after it returns is closed at once.

This order matters. `http.Server.Shutdown` waits for active handlers but does not cancel their request contexts, so an
open stream would hold the drain until its deadline expired. Ending the streams first leaves the whole stop inside the 8
second budget that Litestream needs to sync; see [Persistence](persistence.md). The refresh drain runs after the HTTP
drain, on the same budget. See [Data refresh](data-refresh.md).

The `IsLive` func passed to `live.NewStream` is `refresh.Service.LiveWindow`: a week is live when a game is live or a
scheduled game kicks off within 30 minutes. A read error falls back to the idle deadline. The stream takes its timers
from a `Clock` interface, so tests can fire deadlines by hand. See [Data refresh](data-refresh.md).

## Client (`web/static/app.js`)

For OPEN and LOCKED slips, the page marks its body with `data-live-url`; `GRADED` slips omit it. An open pick board adds
`?mode=pick`, the one stream that may run the pre-game odds tick; a locked pick board and the slip page use the plain
URL. The cross-group `/live` page sets `data-live-url="/live/events"` whenever live or upcoming locked/pre-reveal slips
exist (and `data-next-kickoff` when upcoming non-live slips wait for kickoff). When `data-live-url` is present, the
client opens one `EventSource`.

- `slip-updated` and `board-updated` call `htmx.trigger(document.body, ...)`. Partials listen with
  `hx-trigger="slip-updated from:body"`.
- The first frame, `live-state`, carries `{"live":<bool>,"deadlineSec":<int>}`. While it reports `live: true`, the
  client drops its own inactivity timer and keeps the stream open on a visible tab until the tab hides, the server's
  15-minute `bye` arrives (on single-slip `ServeSlip`), or a follow-up `live-state` with `live: false` arrives (on
  continuous `/live/events`) and winds the stream down to `bye`. When it reports `live: false`, a 3-minute inactivity
  timer resets on `pointerdown`, `keydown`, `scroll`, `touchstart`, and `htmx:beforeRequest` (captured so non-bubbling
  container scrolls count). When it fires on a visible tab, the client closes the stream and pauses until the next
  interaction or focus.
- The slip header and pick board carry a status control: LIVE (or Auto-updating on the pick board) while connected,
  Reconnecting… after a transient drop, and a Paused · Resume button once the stream is paused. Tapping it reopens the
  stream at once. Every HTMX swap re-applies the current state, so a fresh partial never resets the control.
- `bye` closes the stream without retrying and marks a visible tab as idle-paused.
- When the tab becomes hidden or `pagehide` fires, the stream closes. When the tab becomes visible again, the window
  gets focus, or the user interacts after an idle pause, the client reopens the stream and triggers both refresh events
  to cover anything missed. A reconnect after a network drop refreshes them too.
- A LOCKED slip before kickoff also renders `data-next-kickoff`, the earliest upcoming scheduled kickoff among its legs.
  When that time is within six hours, the client arms one timer for kickoff plus two seconds. On fire while the tab is
  visible, it closes the idle stream and reconnects so the server chooses its live window and starts the 25-second
  KickLive tick, then refetches the partials. The wake-up is not armed once the slip is live.
- The slip body lives in `#slip-shell`. When a panel swap reports a different `data-live-mode`, the client updates the
  outer section and swaps the shell in place with an HTMX Ajax call instead of reloading the page. The event stream and
  its cadence stay connected, so kickoff and grading transitions do not flash the page or drop the stream.
- Values that move on their own carry `data-live-key`: pick-board odds and lines, live game scores and clocks, leg stats
  and live hit chances, and the parlay's live chance. On `/live` the board renders one card per game with unprefixed
  game keys (`score:<gameID>`, `clock:<gameID>`, `situation:<gameID>`), and `app.js` keeps the `Alive only` filter and
  open research disclosures across `#live-panel` swaps. Before a swap the client snapshots those keys inside the swap
  target, and after the swap it adds `.live-flash` only where an existing key's text changed. New keys (another game or
  filter) never flash, and `prefers-reduced-motion` turns the 850ms fade off.
- After every `htmx:afterSwap`, `<time>` elements are formatted in local time with `Intl.DateTimeFormat`.

Closing on hide matters on iOS Safari, which drops background connections and would otherwise leave a dead stream.

## Guardrails

- An open stream keeps the instance billed, so keep the deadlines, idle pause, and visibility close.
- Set the anti-buffering headers and flush every write, or Cloud Run and proxies hold events back.
- Publish once per committed mutation. Publishing inside a transaction can tell clients about a write that rolls back.
- Keep per-person data out of events. Send a signal and let the page fetch its own view.
