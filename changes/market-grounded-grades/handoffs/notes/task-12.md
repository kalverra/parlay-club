## Done

- Updated `docs/guides/local-dev.md` under Offline grading evals with `mise run eval-prod` flags (`--mode`, `--season`, `--from-week`, `--to-week`, `--format`, `--export-lines`, `--write-gates`) and the export → train → gate workflow while keeping the guide within its line budget.
- Updated the `Offline evals and engine comparison` section of `docs/concepts/analyzer.md` to document suite provenance in Grading Results (`/docs/evals`), `--export-lines`, and `--write-gates` over weeks strictly after `CalWeeks`.
- Verified `good-vibes docs lint` passes with `0 error(s)` and refreshed `docs/llms.txt` via `good-vibes docs index`.

## Deviations

None.

## Open issues

- Phase 5 (`ml/export.py --real-lines`) has not landed yet, so the train step in `docs/guides/local-dev.md` documents `mise run train-v2` without `--real-lines`; Phase 5 should add `--real-lines` to the workflow example when it lands.

## Next-phase notes

- Phase 5 can extend the export → train → gate snippet in `docs/guides/local-dev.md` with `--real-lines` once `ml/export.py` accepts it.

## Commit

Document real-line eval export and gate workflow

Update local-dev and analyzer concept docs so operators can run the export, train, and gate workflow with mise run eval-prod and understand suite provenance in Grading Results.
