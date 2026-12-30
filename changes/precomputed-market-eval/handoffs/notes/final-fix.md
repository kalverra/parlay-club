# Final gate fix

## Fixes

- Paginate `GCSReportSource.latestName` with `fields=items(name),nextPageToken`, following `pageToken` until empty and
  keeping the greatest object name across pages. Added a fake-GCS test that serves truncated pages and verifies the
  newest object downloads.
- Run the shared `ReportCache` refresh under `context.WithoutCancel(ctx)` so one caller navigating away no longer
  fails waiters or records an error backoff. Added a test proving a canceled first caller does not poison the shared
  load.
- Split the nightly report-publication failure into its own GitHub issue step in `backup.yml`, keyed to the publish
  step's outcome with an explicit `failure()` status check so it runs after a failed publish, and excluded that failure
  from the replica-recovery issue.
- Updated `docs/concepts/analyzer.md` to document `--format snapshot`, `--out <path>`, and `--print-version`, wrapped to
  the repository's 120-character markdown line limit.

## Checks

- `good-vibes verify --exec -- actionlint`
- `good-vibes verify --exec -- good-vibes fix --no-checks`
- `go test -race ./...` via `good-vibes verify --exec`
- `rumdl check` on changed docs
- `good-vibes docs lint` (0 errors)

## Commit

fix(eval): harden report pagination and background refresh

The GCS reader stopped at the first 1,000-object list page, silently freezing the served report, and a canceled request could fail shared refreshes and trip the error backoff. Paginate the prefix listing, decouple the shared load from caller cancellation, and give report publication failures their own operator issue while documenting the snapshot CLI flags.
