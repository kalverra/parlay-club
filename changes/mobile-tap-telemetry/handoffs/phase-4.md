# Phase 4: Phase 4: Aggregate client timings in monitoring and the weekly digest

## Done

### Task 6: Add the labeled `parlay_client_interaction_ms` distribution and client p50/p95…

- Added the `parlay_client_interaction_ms` log-based distribution metric to `deploy/monitoring/apply.sh`. It filters on
  the `client timing` message and a present `duration_ms`, extracts the duration, and labels samples by `kind`, canonical
  `route`, and `basis`, with exponential buckets matching the other latency metrics.
- Added Client Tap Latency p50 and p95 panels to `deploy/monitoring/dashboard.json`, grouped by `kind`, `route`, and
  `basis` and placed beside the existing server latency panels. The dashboard now has 13 widgets.
- Added `deploy/monitoring/monitoring_test.go`, a test-only package that pulls the metric JSON out of `apply.sh` and
  checks the filter, value extractor, label extractors, label keys and types, bucket options, and that the script
  actually applies the metric. It also parses `dashboard.json` and checks both client panels' metric filters, grouped
  labels, legends, percentile aligners, and ms axis.
- Updated the panel count and metric list in `apply.sh`'s usage text and the count in `docs/runbooks/deploy.md`.

### Task 7: Summarize `client timing` logs by kind and normalized route in…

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

### Phase review fix

- `scripts/weekly-stats.py` now fetches `client timing` samples with their own log query
  (`resource.type`, service, `jsonPayload.message="client timing"`, and the same start time) and passes them to
  `build_report_from_data` as a separate `client_logs` argument. Client counts and percentiles get the full page budget
  instead of competing with every other Info line in the shared app-log pool.
- The fixture gained a `client_logs` key, and the fixture test passes it through. It also plants a valid-looking sample
  in `app_logs` and asserts the client summary still reports one sample, so the old shared-pool behavior cannot return
  unnoticed.
- Added `test_client_timing_bases_match_go`, which parses `clientTimingBases` out of `internal/web/client_timing.go`
  with the same block-splitting approach as the route test and compares each kind's basis set to
  `weekly_stats.CLIENT_TIMING_BASES`.

## Deviations

### Task 6

- The metric filter also scopes to `resource.labels.service_name="${SERVICE}"`, as every other metric in the script
  does. The design only named the message and `duration_ms` predicates; the service scope keeps the metric limited to
  this deployment.
- The validation test lives in `deploy/monitoring` as a test-only Go package so it runs under the existing
  `go test -short ./...` check. The metric definition stays an inline heredoc beside the others, and the test extracts
  that block instead of duplicating the config in a fixture.
- The task did not name docs, but the dashboard count in `docs/runbooks/deploy.md` would have gone stale, so it now says
  13 panels. The production lookup steps remain for the next task.

### Task 7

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

### Phase review fix

- None.

## Open issues

### Task 6

- The metric and its label values appear only after the next deploy and after a browser sends a valid beacon. Nothing
  will show in the dashboard until then.
- `apply.sh` has not been run against a project this pass; the checks cover JSON shape, shell syntax, and wiring, not
  the live Cloud Monitoring API accepting the descriptor.
- Phase 1's benchmark code is still absent from this worktree, so the design's baseline and `mise run bench` checks
  cannot pass from this tree. Unrelated to this task.
- Real-phone verification of tap samples, metric aggregation, and dashboard panels still needs a deployment; it belongs
  to the post-deploy smoke check.

### Task 7

- Phase 1's benchmark code is still missing from this worktree (`BenchmarkHome`, `BenchmarkGroupWeek`,
  `BenchmarkPickResultsGameTap`, `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and
  the benchmark lines phase 1 promised for `docs/guides/local-dev.md`). The workflow this task documents is correct, but
  running it here only measures the older board, db, and web benchmarks.
- Rejected counts are only a diagnostic. A route label added to `app.js` without updating the Go map or the Python mirror
  will show up as rejected samples in the digest, not as an error.
- Nothing has been deployed this pass, so the dashboard panels, metric, and digest table are unverified against live
  data. `deploy/monitoring/apply.sh` was not run.
- Real-phone verification of tap samples and their aggregation still belongs to the post-deploy smoke check.

### Phase review fix

- Phase 1's benchmark code is still absent from this worktree (`BenchmarkHome`, `BenchmarkGroupWeek`,
  `BenchmarkPickResultsGameTap`, `BenchmarkLoadBoardSignals`, the `./internal/analyzer` entry in `mise run bench`, and
  its local-dev benchmark lines). This fix does not depend on it, but the design's baseline checks cannot run here.
- The dashboard panels, metric, and digest table are still unverified against live data; nothing was deployed and
  `deploy/monitoring/apply.sh` was not run.

## Next-phase notes

### Task 6

- Weekly stats must match exactly `message="client timing"` with a numeric `duration_ms`, summarize by `kind` and
  canonical route, and keep `basis` separate. Never fold the beacon's own HTTP request (`route="/client-timing"`,
  Debug) into tap latency.
- The metric name is `parlay_client_interaction_ms`; its Cloud Monitoring type is
  `logging.googleapis.com/user/parlay_client_interaction_ms`. `fcp_ms` is absent when `basis` is `dcl`.
- If the browser allowlist changes, the metric's `route` label can grow new values automatically; no metric change is
  needed, but the digest's route list and docs should follow `internal/web/client_timing.go`.
- The deploy runbook's new dashboard and digest fields, and local-dev before/after instructions, are the remaining
  phase 4 docs work.

### Task 7

- The browser allowlist now lives in three places: `web/static/app.js`, `clientTimingRoutes` in
  `internal/web/client_timing.go`, and `CLIENT_TIMING_ROUTES` in `scripts/weekly-stats.py`. Changing a route means
  changing all three; two tests fail on drift.
- A manual production replay needs a signed-in session cookie and `Content-Type: application/json`, no `HX-Request`
  header. Find samples with `jsonPayload.message="client timing"` and read `request_ms`, `response_*`, `load_ms`, and
  `fcp_ms` from the line.
- Before closing this change, restore phase 1's benchmark code so the baseline in
  `changes/mobile-tap-telemetry/benchmark-baseline.txt` matches the tree, or drop the baseline claim from the closeout.

### Phase review fix

- This is the final phase of the change. Before closing, restore phase 1's benchmark code or drop the baseline claim
  from the closeout.
- Real-phone verification of tap samples and their aggregation remains part of the post-deploy smoke check.
- Route and basis allowlists still live in three places (`web/static/app.js`, `internal/web/client_timing.go`,
  `scripts/weekly-stats.py`); the route and basis drift tests now fail on any mismatch.

## Files touched

- `deploy/monitoring/apply.sh`
- `deploy/monitoring/dashboard.json`
- `deploy/monitoring/monitoring_test.go`
- `docs/guides/local-dev.md`
- `docs/reference/routes.md`
- `docs/runbooks/deploy.md`
- `scripts/weekly-stats.py`
- `scripts/weekly_stats_test.py`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, phase-4-review-2
- Verify: verify passed: gv-fix 100ms, format reused, lint reused, test reused, shellcheck reused, weekly-stats-test reused; skipped: generate (no matching files), actionlint (no matching files), hadolint (no matching files)
- Rounds used: 2 of 3; verify failures: 0
