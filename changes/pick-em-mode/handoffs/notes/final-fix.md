## Commit

fix(pick-em): surface 409 errors, reuse helpers, and update docs

Locked Pick-Em pick refusals returned 409 without triggering an HTMX toast, and the member history page formatted zero kickoffs without guarding them. Reused existing `kickoffISO`, `formatOdds`, and `isHTMX` helpers and updated `data-refresh.md`, `pick-em.md`, and `routes.md` to match the implemented behavior.
