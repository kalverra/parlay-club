## Done

- Added `?` help bubbles to the Hit chance and Value receipts (`#hit-chance`, `#value-grade`), the Parlay receipt (`#parlay-grade`), the pacing line (`#sweat-pacing`), and every construction banner (`#lint-<code>`).
- Added a `/docs/grading` handler test that walks `analyzer.Catalog()` and checks every entry's anchor, label, rule, and points, plus unique IDs, resolving in-page links, the docs tab state, and the back link.
- Kept the older `/analyzer/guide` bookmark covered by a route test over the four section anchors.
- Extended the help-bubble test to require the four new guide anchors and a lint anchor, and restored the pick-tray screen to its sweep.
- Updated `docs/concepts/docs-hub.md` and the guide section of `docs/reference/routes.md` so the documented bubble targets and catalog-driven page match the code.

## Deviations

- Task 13 had already rebuilt `/docs/grading` from `Catalog()`, so this task finished the guide copy, the bubble sweep, and the handler tests instead of rebuilding the page again. The "three outputs" heading counted four cards, so it now reads "The grades and pacing".
- The new bubbles sit inside receipts and banners, never in a `<summary>`, to keep the pills tappable at phone width. They use static `/docs/grading#...` links because the shared receipt partial has no slip path; `docs-hub.md` now says only bubbles that know the screen append `?from=`.

## Open issues

- The nfelo chip still carries a `#term-nfelo` bubble until Phase 6 removes the chip and the glossary term.
- `docs/reference/analyzer-rules.md` still errors in `good-vibes docs lint` at 601 lines and still names `diagnostics.go`, `internal/modelv2`, and its gates file; the next docs task owns that rewrite.
- The 375 px sandbox pass for the new receipt bubbles has not run in this worktree.

## Next-phase notes

- `analyzer.Catalog()` drives the guide rows and the handler test now walks the same slice, so a new scoring or lint code gets test coverage as soon as it gets a catalog entry.
- Task 15 should rewrite `docs/reference/analyzer-rules.md` to the new outputs and linter, trim `docs/reference/odds-math.md`, and fix the glossary and architecture terms. The guide section of `routes.md` and the docs-hub bubble table are already current.
- The bubble test targets stayed at `#hit-chance`, `#value-grade`, `#parlay-grade`, `#sweat-pacing`, and any `lint-` anchor; keep those anchors if the guide template changes.

## Commit

Point grading help bubbles at the new anchors

The slip, tray, and pick screens still linked to rubric anchors that no longer exist, so their `?` bubbles sent people to the top of the page. The catalog-driven guide gives each new grade and lint code a stable target, and the handler test now keeps every catalog row on the page.
