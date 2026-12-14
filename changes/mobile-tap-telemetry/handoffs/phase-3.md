# Phase 3: Phase 3: Collect bounded real-device browser timings

## Done

### Task 4: Add the HTMX, navigation, and paint timing module to `web/static/app.js`, including…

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

### Task 5: Add authenticated `POST /client-timing` with bounded strict JSON decoding, canonical…

- Added `POST /client-timing` in `internal/web/client_timing.go`. It caps the body at 4 KiB, requires
  `application/json`, decodes strictly (unknown fields, trailing documents, a bad schema version, and any missing or
  out-of-range value are refused), answers 204 with no body, and writes exactly one `client timing` Info log.
- The log carries only `kind`, a canonical `route`, `basis`, and the supplied durations. It never includes the user, a
  raw URL, a query string, an element, or an ID. A refused sample logs nothing.
- Mirrored the 25-label browser allowlist in Go, pinned `v` to `1`, and paired each kind with its milestones
  (`htmx` → `swap-paint`; `navigation` → `fcp` or `dcl`). Every measurement must be finite, nonnegative, and at most
  120000.
- Mounted the route with the other app routes, so it runs behind `CSRF` → `RequireUser` → `Scope`, and added a direct
  user check that fails closed with the existing `/login` or `HX-Redirect` response. Added only the exact
  `POST /client-timing` CSRF exemption and a `/client-timing` entry in `isNoiseRoute`, so the beacon's own request log
  stays at Debug while the sample stays at Info.
- Tests cover valid HTMX and navigation samples and their log fields, eighteen malformed or over-bounds bodies,
  privacy (no name, email, ID, or raw path), signed-out plain and HTMX requests, a shell built with no user seam
  (both response shapes, with nothing logged), the CSRF exemption plus a trailing slash and path prefix that still
  fail, mux-level auth, and the Debug request log. A package-internal test compares the Go allowlist against the labels
  parsed out of `web/static/app.js`.
- Documented the contract in `docs/reference/routes.md` (access, status codes, field table) and the CSRF rationale in
  `docs/concepts/access.md`.

## Deviations

### Task 4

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

### Task 5

- The handler also validates `basis` against `kind` and requires `v == 1`, which the design did not spell out. Both are
  metric labels and a schema marker, so pinning them keeps produced and accepted samples in step.
- Raised the `docs/reference/routes.md` line budget from 690 to 730 with a reason instead of splitting the file. It was
  already exactly at budget, and the beacon's payload contract belongs beside the route and middleware tables.
- Added the browser allowlist drift test beyond the task's named tests. Task 4's note required the two lists to match
  verbatim, and only a test keeps that true.
- `TestClientTimingLogsOneSamplePerBeacon` asserts the exact set of log keys, not just the expected values, so a future
  field cannot sneak a raw value into the sample unnoticed.

## Open issues

### Task 4

- Phase 1's code is missing from this worktree: `BenchmarkHome`, `BenchmarkGroupWeek`, `BenchmarkPickResultsGameTap`,
  `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and the local-dev bench docs are not
  present, although Phase 1 is marked done. Nothing in this task depends on them, but the design's baseline and
  `mise run bench` checks cannot pass from this tree until they are restored.
- Until the next task adds `POST /client-timing`, every tap's beacon answers 403 at the CSRF middleware (the route does
  not exist yet). There is no user-visible effect; local request logs will show the rejections.
- Real-phone verification of HTMX and full-page paint behavior is still outstanding and belongs to the deployment smoke
  check, not this task.

### Task 5

- Nothing in phase 3 consumes the samples yet. Until phase 4 adds the log-based metric, dashboard panels, and
  weekly-digest summary, they exist only as Cloud Logging lines.
- Phase 1's code is still absent from this worktree: `BenchmarkHome`, `BenchmarkGroupWeek`,
  `BenchmarkPickResultsGameTap`, `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and
  the local-dev bench docs. Unrelated to this task, but the design's baseline checks cannot run from this tree.
- Real-phone verification of the beacon, its paint timings, and its logs still needs a deployment; it belongs to the
  post-deploy smoke check.

## Next-phase notes

### Task 4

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

### Task 5

- Build the metric filter on `message="client timing"` (zerolog's key) with `duration_ms` present, and label by
  `kind`, `route`, and `basis`. Do not aggregate the beacon's HTTP request: it has `route="/client-timing"`, logs at
  Debug, and its duration is the beacon call, not the tap.
- `fcp_ms` is absent whenever `basis` is `dcl`, so the digest and metric must treat the two bases separately rather
  than averaging them together.
- The digest should exclude unrelated logs by requiring the exact `client timing` message and a numeric
  `duration_ms`; every accepted sample has both, and refused beacons write nothing.
- If the browser allowlist changes, update `clientTimingRoutes` in `internal/web/client_timing.go` and the patterns in
  `web/static/app.js` together. `TestClientTimingRouteAllowlistMatchesTheBrowser` fails on any drift.
- The endpoint is CSRF-exempt, so a manual replay needs a signed-in session cookie and `Content-Type: application/json`
  but no `HX-Request` header.
- The routes reference deliberately does not link to local-dev or deploy for client timing yet: those sections do not
  exist. Phase 4 should add the cross-references when it writes the production lookup steps.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `docs/concepts/access.md`
- `docs/reference/routes.md`
- `internal/auth/middleware.go`
- `internal/auth/middleware_test.go`
- `internal/web/client_timing.go`
- `internal/web/client_timing_test.go`
- `internal/web/client_timing_unit_test.go`
- `internal/web/routes.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix 100ms, generate 300ms, format reused, lint reused, test reused; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 0
