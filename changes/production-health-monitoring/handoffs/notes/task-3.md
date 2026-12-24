## Done

- All 12 log-based metrics now live in `deploy/monitoring/metrics/*.json` and all seven alert policies in `deploy/monitoring/policies/*.json`, including the previously inline `parlay_refresh_failures` metric.
- `apply.sh` renders `${SERVICE}` and `${CHANNEL_NAME}` placeholders from each file and applies them through the existing loops and `gcloud` commands; definitions are unchanged in meaning.
- Existing monitoring tests now read the JSON definition files directly, and the script assertions check the directory loops instead of inline heredoc calls.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`apply.sh` now has `render_definition` and `json_field` helpers that `--check` can reuse. The refresh policy names `parlay_refresh_failures` literally, and every metric/policy file carries only `${SERVICE}` and `${CHANNEL_NAME}` placeholders. Definition filenames are `metrics/<slug>.json` and `policies/<slug>.json`.

## Commit

refactor(monitoring): move metric and policy JSON to files

Metrics and policies were trapped in inline heredocs, so drift checks and tests had no stable files to read. Each definition now lives in its own JSON file that `apply.sh` renders and applies unchanged.
