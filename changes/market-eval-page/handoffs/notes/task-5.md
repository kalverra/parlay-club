## Done

- Added a "Scoped to This group" footer link to `/docs/market-eval?from=/record` inside the Record Book's "How the grades held up" section (`web/templates/record.html`).
- Added compact deep-dive cards linking to `/docs/market-eval?from=/me` on Profile (`web/templates/profile.html`) and `/docs/market-eval?from=/docs/grading` on Grading & Rules (`web/templates/analyzer_guide.html`), and regenerated `web/static/app.css`.
- Added handler tests in `internal/web/record_test.go` and `internal/web/market_eval_test.go` verifying link rendering and `← Back` round-trips for `/record`, `/me`, and `/docs/grading`.
- Updated `docs/concepts/docs-hub.md`, `docs/concepts/record-book.md`, and `docs/reference/routes.md` to document `GET /docs/market-eval` and the group-scoped cross-page links.

## Deviations

The task named `web/templates/docs_grading.html`, which does not exist; added the Grading & Rules link to `web/templates/analyzer_guide.html`, which serves both `/docs/grading` and `/analyzer/guide`.

## Open issues

None.

## Next-phase notes

None.
