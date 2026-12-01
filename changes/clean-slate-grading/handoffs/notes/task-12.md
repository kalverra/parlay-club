## Done

- Rewrote `docs/concepts/record-book.md` around `replay.Cache`, `RecordGrades`, Parlay and Value letters, and Process
  vs. Outcome reading the Parlay grade, with the pill and badge labels updated.
- Removed the Eval Results screen from `docs/concepts/docs-hub.md`, leaving the three-section switcher and a section on
  the `301` redirects from `/docs/evals` and `/analyzer/results` to `/docs/grading`.
- Deleted the offline eval and eval-prod sections from `docs/guides/local-dev.md`, removed the remaining `eval-prod`
  references, and updated the guide front matter.
- Changed the `evals` area summary in `good-vibes.toml` to Record Book archive replay plus the retired pipeline's
  history, then regenerated the docs index.
- Updated the stale eval references in `docs/reference/routes.md`, `docs/concepts/analyzer.md`, and
  `docs/concepts/archive.md`.

## Deviations

- The task named only `record-book.md`, `docs-hub.md`, the guides and runbooks, and the TOML summary. `routes.md`,
  `analyzer.md`, and `archive.md` also described the removed eval cache, Grading Results pages, or `cmd/eval`. Leaving
  them would have shipped docs that contradict the routes and replay package, so I updated those references too.
- No runbook mentioned evals, so the runbook part of the task was a no-op.

## Open issues

- `good-vibes docs lint` still errors on `docs/reference/analyzer-rules.md` at 601 lines against its 600-line budget.
  Phase 5 rewrites that doc.
- `/docs/grading` still renders the old engine rubric, warning rules, and nfelo chip until Phase 5 and Phase 6, so the
  grading section of `docs-hub.md` and the help-bubble table still describe the current page rather than the target one.
- `docs/reference/routes.md` still describes the old analyzer guide pillars and warning groups until Phase 5 rebuilds
  that page.
- The docs-only change did not run the 375 px sandbox pass.

## Next-phase notes

- Phase 5 changes the `/docs/grading` anchors (`#build-grades`, `#pillars`, `#leg-grades`, `#slip-grade`, `#rules`,
  `#rule-<id>`) and removes the warning card and nfelo chip. Update the grading bullet and help-bubble table in
  `docs/concepts/docs-hub.md`, plus the analyzer guide section in `docs/reference/routes.md`, at the same time.
- Run `good-vibes docs index` after Phase 5 and Phase 6 front-matter changes. The index also picked up earlier staged
  doc summaries in this worktree, which is expected.
- `docs/decisions/areas/evals.txt` is generated from the ADR list, so the new area summary appears in
  `docs/decisions/llms.txt` but the ADR links themselves stay as history.

## Commit

Replace eval docs with Record Book replay

The eval screens are gone, so the docs should describe the replay that still grades settled slips and the redirects old
bookmarks follow. This keeps the Record Book, Docs hub, and local guide aligned with the running app.
