# Task 4 note: Browser tap, paint, and navigation timings

## Done

- Added a self-contained client timing module to `web/static/app.js`. It records the pointer or key that started an
  interaction and pairs it with the matching HTMX GET request in a `WeakMap` keyed by the request's xhr. After the swap
  it waits two animation frames and reports tap-to-paint from the settled element.
- Full-page taps store an absolute start in `sessionStorage` under `pc_tap_start` with the destination path and canonical
  route. The next page consumes it exactly once and reports tap-to-FCP, plus response start, response download, DOM
  content loaded, load, and FCP.
- Both kinds send one `navigator.sendBeacon` to `POST /client-timing` with a `v: 1` payload: `kind`, a canonical `route`,
  a `basis`, and bounded optional durations. There is no retry and no fetch fallback, and the payload never carries a raw
  URL, query string, ID, element text, or user detail.
- Sampling is user-initiated only. A single allowlist of user trigger types decides: non-GET requests, HTMX background
  refreshes (live signals, reveals, history restores, page loads), stale tap starts, unknown routes, cross-origin and
  same-path links, modified clicks, and swaps whose settled element is gone all emit nothing.
- Extended `internal/web/static_test.go` with seven source tests covering the HTMX pairing and settled-element liveness,
  the navigation phase set and paint fallback, background-request exclusion, canonical labels, the single bounded beacon,
  stale-entry handling, and payload privacy.

## Deviations

- Pending HTMX samples are keyed by the request's xhr in a `WeakMap` rather than by the swap target. htmx fires
  `htmx:afterSwap` once per swapped element and out-of-band swaps reuse the same xhr, so target keying would either
  duplicate or lose samples; the xhr key gives exactly one sample per request.
- Liveness comes from the element htmx dispatched `afterSwap` on, not from `detail.target`. With `hx-swap="outerHTML"` —
  which the pick results and pick detail partials use — `detail.target` is the detached old node, so checking it would
  drop every tap this change exists to measure. A swap with no connected settled element is still skipped.
- The navigation sample is sent at `load` with a five-second cap instead of as soon as FCP is known. That is what makes
  the load phase reportable; the FCP timestamp itself comes from the buffered paint entry, so tap-to-FCP stays correct.
- The canonical route allowlist now lives in the browser module (25 GET routes). Task 5 must mirror it verbatim, because
  the handler is the only place that can reject a label the browser should never have sent.

## Open issues

- Phase 1's code is missing from this worktree: `BenchmarkHome`, `BenchmarkGroupWeek`, `BenchmarkPickResultsGameTap`,
  `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and the local-dev bench docs are not
  present, although Phase 1 is marked done. Nothing in this task depends on them, but the design's baseline and
  `mise run bench` checks cannot pass from this tree until they are restored.
- Until the next task adds `POST /client-timing`, every tap's beacon answers 403 at the CSRF middleware (the route does
  not exist yet). There is no user-visible effect; local request logs will show the rejections.
- Real-phone verification of HTMX and full-page paint behavior is still outstanding and belongs to the deployment smoke
  check, not this task.

## Next-phase notes

- The beacon handler must accept exactly this payload: `v` (number, `1`), `kind` (`htmx` or `navigation`), `route` (a
  canonical label from the allowlist), `basis` (`swap-paint`, `fcp`, or `dcl`), and the optional numeric fields
  `duration_ms` (required), `request_ms`, `response_start_ms`, `response_download_ms`, `dom_content_loaded_ms`, `load_ms`,
  and `fcp_ms`. Absent fields are simply omitted by `JSON.stringify`, so the decoder must allow any subset of the
  optional ones.
- Canonical labels to allow: `/`, `/groups/{id}/week`, `/record`, `/record/members/{id}`, `/research`, `/games`,
  `/games/{id}/props`, `/players/{id}`, `/slips/new`, `/slips/new/games`, `/slips/{id}`, `/slips/{id}/pick`,
  `/slips/{id}/pick/results`, `/slips/{id}/pick/slate`, `/slips/{id}/pick/detail`, `/slips/{id}/pick/swap`,
  `/slips/{id}/pick/dock`, `/slips/{id}/pick/players/{id}`, `/slips/{id}/tray`, `/slips/{id}/panel`,
  `/slips/{id}/highlights`, `/slips/{id}/export`, `/slips/{id}/activity`, `/slips/{id}/share-card`,
  `/slips/{id}/wagers/me`.
- The beacon body is a `Blob` of type `application/json`, so it cannot carry `HX-Request`; the exact-path CSRF exemption
  is required. The HTMX sample uses `duration_ms` for tap-to-swap-paint and `request_ms` for the request itself;
  navigation uses `duration_ms` for tap-to-paint with `basis` naming the milestone.
- `fcp_ms` is omitted when `basis` is `dcl`, so the weekly digest and metric can group by `basis` without mixing the two
  measurements.

## Commit

fix(web): keep HTMX tap samples through outerHTML swaps

The pick results and pick detail taps swap with outerHTML, so the request target is already detached when the sample is
built; reading liveness from the settled element keeps the taps this telemetry exists to measure.
