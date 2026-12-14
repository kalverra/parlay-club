# Task 5 note: Authenticated client timing beacon

## Done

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

- The handler also validates `basis` against `kind` and requires `v == 1`, which the design did not spell out. Both are
  metric labels and a schema marker, so pinning them keeps produced and accepted samples in step.
- Raised the `docs/reference/routes.md` line budget from 690 to 730 with a reason instead of splitting the file. It was
  already exactly at budget, and the beacon's payload contract belongs beside the route and middleware tables.
- Added the browser allowlist drift test beyond the task's named tests. Task 4's note required the two lists to match
  verbatim, and only a test keeps that true.
- `TestClientTimingLogsOneSamplePerBeacon` asserts the exact set of log keys, not just the expected values, so a future
  field cannot sneak a raw value into the sample unnoticed.

## Open issues

- Nothing in phase 3 consumes the samples yet. Until phase 4 adds the log-based metric, dashboard panels, and
  weekly-digest summary, they exist only as Cloud Logging lines.
- Phase 1's code is still absent from this worktree: `BenchmarkHome`, `BenchmarkGroupWeek`,
  `BenchmarkPickResultsGameTap`, `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and
  the local-dev bench docs. Unrelated to this task, but the design's baseline checks cannot run from this tree.
- Real-phone verification of the beacon, its paint timings, and its logs still needs a deployment; it belongs to the
  post-deploy smoke check.

## Next-phase notes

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

## Commit

feat(web): log bounded client timing beacons

Browser tap measurements now have an authenticated place to land, so production can show where a phone's wait goes.
The endpoint logs only canonical routes and numbers and refuses anything malformed or out of range.
