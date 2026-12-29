### Done

- Updated `docs/concepts/analyzer.md` to document the deterministic Starter Bases engine, five styles, pools, constraints, deduplication, `OddsVersion`/kickoff cache invalidation, and the legacy Cleanest builds / Best Fits fallbacks.
- Updated `docs/concepts/slips.md` to describe Starter Bases across the slip hub, empty pick slate, empty single-game detail, and Build screen, including one-tap batch add, draft-backed starts, and the preserved legacy highlights paths.
- Updated `docs/reference/routes.md` to document `POST /slips/draft/legs/batch`, the expanded `GET /slips/{id}/highlights` Starter Bases behavior, and the empty-slate/game-detail/Build shelf behavior.
- Added the **Starter base** term to `GLOSSARY.md`.
- Verified with `good-vibes docs lint` (0 errors; same 23 pre-existing warnings).

### Deviations

- Raised the concept/reference line budgets in `analyzer.md`, `slips.md`, and `routes.md` with updated reasons to fit the new Starter Bases documentation, since the files were at or near their previous caps.

### Open issues

- None.

### Next-phase notes

- Living docs now match the implemented Starter Bases shelves and draft batch route; the docs details include the explicit-query/Boost legacy fallbacks so future changes should keep those documented accurately.

### Commit

docs: document Starter Bases and draft batch

Starter Bases now lead empty slip, pick-board, and Build screens, and solo players can start a draft from a base, so the living docs explain the new shelf and batch route alongside the legacy highlights fallbacks.
