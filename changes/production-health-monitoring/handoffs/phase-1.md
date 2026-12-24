# Phase 1: Phase 1: Better signals from the app

## Done

### Task 1: Write `severity` beside `level` in production logs, with tests for every level and for…

- Production logs now write Cloud Logging's `severity` field beside zerolog's `level`.
- Severity mapping: trace and debug to DEBUG, info to INFO, warn to WARNING, error to ERROR, fatal and panic to CRITICAL.
- Dev console output is unchanged and carries no `severity` field.
- Tests cover every level in production and confirm unchanged dev output.

### Task 2: Record database and render time on the Record Book, member, Recap, Live, Pick'em, and…

- Record Book, member, Recap, Live, Pick'em, and Research handlers now record database time with `web.AddDBTiming`.
- Record Book and member pages render through `renderPageCtx`, and the Research render/partial helpers now record render time with `web.AddRenderTiming`.
- `TestMainPagesRecordPhaseTimings` covers `/record`, `/record/members/{id}`, `/recap`, `/live`, `/pickem`, and `/research` with nonzero and bounded database and render timings.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

Existing log queries still read `jsonPayload.level`, and that field stays. Log-based metric filters for app errors can use `severity` after this change deploys.

### Task 2

Service-backed reads such as `record.LoadSeason` and `research.LoadBet` are timed as database spans, matching the existing pattern for `analyzer.ReviewSlipFromStore` and `slips.EnsureWeekSlips`. Research's board load records board time separately via `AddBoardTiming`.

## Files touched

- `cmd/server/main.go`
- `cmd/server/main_test.go`
- `internal/web/live.go`
- `internal/web/phase_timings_test.go`
- `internal/web/pickem.go`
- `internal/web/recap.go`
- `internal/web/record.go`
- `internal/web/research.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: generate 400ms, mod 0s, lint reused, test reused, betterleaks 0s; skipped: gv-fix (no matching files), actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 1 of 3; verify failures: 1
