## Done

- Extended `cmd/eval` with `--format snapshot`, writing a compact `eval.SnapshotPayload` with `eval.SnapshotVersion`, a UTC `ComputedAt`, and the full market-wide `Report`.
- Added `--out <path>` to write the snapshot JSON to a file (0600) instead of stdout, and `--print-version` to print `eval.SnapshotVersion` without requiring `--db`.
- Added flag validation that `--out` requires `--format snapshot` and that `--format snapshot` cannot be combined with `--picks`.
- Added tests for `--print-version`, snapshot output to both file and stdout, compact JSON, `FileReportSource.Load` round-trip and unchanged-key behavior, and the new flag validation cases.

## Deviations

None.

## Open issues

- `docs/concepts/analyzer.md` and `docs/reference/external-picks.md` still list only `text|json` formats; doc updates remain scheduled for later phases.
- Workflows (`backup.yml`, `deploy.yml`) and `mise.toml` still need to invoke the new flags in Phase 4.

## Next-phase notes

- `cmd/eval --format snapshot --out <path>` writes no stdout output and creates the file with mode `0600`; `--format snapshot` without `--out` writes compact JSON plus a trailing newline to stdout.
- `--print-version` short-circuits before `--db` validation and prints only the version string, so workflows can capture it with `go run ./cmd/eval --print-version`.
- The emitted payload includes `version`, `computed_at`, and `report`, matching `eval.SnapshotPayload` and loading cleanly through `eval.NewFileReportSource(path).Load`.

## Commit

feat(eval): emit snapshot artifacts from CLI

The nightly backup and deploy workflows need a versioned, self-contained market-eval artifact they can publish without duplicating the CLI contract. Adding snapshot output and a version query to `cmd/eval` keeps the report format in one place and lets workflows discover the active snapshot version instead of hardcoding it.
