## Done

- Extended `scripts/weekly-stats.py` with a `client timing` summary. `analyze_client_timing` reads only the exact sample
  message, requires a finite numeric `duration_ms` within the handler's 120-second cap, and groups by kind, canonical
  route, and basis into count, p50, p95, and max. A new `client` report section carries the rows plus a rejected count.
- The text digest gained a **Client taps** table and a rejected-sample line, kept separate from the Cloud Run route
  latency table so beacon HTTP time can never read as tap time. Empty windows print `(no client timing samples)`.
- Added `CLIENT_TIMING_BASES` and `CLIENT_TIMING_ROUTES` to the script as mirrors of `internal/web/client_timing.go`.
  A sample with an unknown route, unknown kind, or a basis the kind cannot have is counted as rejected, never labeled.
- Fixture tests cover three HTMX taps (exact percentiles), a navigation tap on `fcp`, one on `dcl` with no `fcp_ms`, a
  wrong basis-for-kind, a missing duration, a string duration, a negative duration, an unknown route, an unknown kind,
  and unrelated `http request` / `slow sqlite` logs. A drift test parses the Go allowlist and compares it to the Python
  one, so the two lists cannot silently diverge.
- `docs/guides/local-dev.md` documents the six-run `-count=6` before/after commands, the `benchstat` comparison,
  environment metadata to record, and which comparisons are meaningless. `docs/runbooks/deploy.md` gained a **Client tap
  lookup** section (dashboard panels, digest table, `gcloud logging read` filter, basis separation, and the warning that
  the beacon's own request is Debug) and a phone smoke-check bullet in **Verify**. `docs/reference/routes.md` now links
  its beacon section to that lookup.

## Deviations

- The digest groups by `kind` + `route` + `basis`, not just kind and route. `fcp` and `dcl` are different milestones, and
  the metric is labeled the same way, so one extra column keeps them from being averaged together.
- Routes are validated against a Python mirror of the handler allowlist instead of being normalized with
  `normalize_route`. The handler only ever writes canonical labels, so an unknown label means drift or a spoofed log,
  and normalizing would hide that. The drift test keeps the mirror honest.
- The local-dev comparison command uses `./internal/...` rather than naming the phase-1 benchmarks. Those benchmarks are
  still absent from this worktree, so a command naming them would silently measure nothing here; the generic pattern
  picks up whatever the tree has, including the analyzer benchmark once it returns.
- Kept the new `docs/reference/routes.md` link inside its existing paragraph; the file stays exactly at its 730-line
  budget. Raised the deploy runbook budget from 250 to 300 lines and named the lookup queries in the reason.
- Amended the design's phase 4 digest sentence to say "kind, normalized route, and basis", because the digest and the
  metric must keep `fcp` and `dcl` apart.

## Open issues

- Phase 1's benchmark code is still missing from this worktree (`BenchmarkHome`, `BenchmarkGroupWeek`,
  `BenchmarkPickResultsGameTap`, `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and
  the benchmark lines phase 1 promised for `docs/guides/local-dev.md`). The workflow this task documents is correct, but
  running it here only measures the older board, db, and web benchmarks.
- Rejected counts are only a diagnostic. A route label added to `app.js` without updating the Go map or the Python mirror
  will show up as rejected samples in the digest, not as an error.
- Nothing has been deployed this pass, so the dashboard panels, metric, and digest table are unverified against live
  data. `deploy/monitoring/apply.sh` was not run.
- Real-phone verification of tap samples and their aggregation still belongs to the post-deploy smoke check.

## Next-phase notes

- The browser allowlist now lives in three places: `web/static/app.js`, `clientTimingRoutes` in
  `internal/web/client_timing.go`, and `CLIENT_TIMING_ROUTES` in `scripts/weekly-stats.py`. Changing a route means
  changing all three; two tests fail on drift.
- A manual production replay needs a signed-in session cookie and `Content-Type: application/json`, no `HX-Request`
  header. Find samples with `jsonPayload.message="client timing"` and read `request_ms`, `response_*`, `load_ms`, and
  `fcp_ms` from the line.
- Before closing this change, restore phase 1's benchmark code so the baseline in
  `changes/mobile-tap-telemetry/benchmark-baseline.txt` matches the tree, or drop the baseline claim from the closeout.

## Commit

feat(stats): add client tap table to digest

Browser taps now log as `client timing`, so the weekly digest has to read them without folding them into request
latency. Keeping the table by kind, route, and basis makes a paint regression visible in the weekly review, and the
deploy runbook now says where to find the raw samples.
