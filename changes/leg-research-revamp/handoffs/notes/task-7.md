# Task 7: Document GET /research/bet/preview and consolidated two-tier Research flow

## Done

- Updated `docs/concepts/slips.md` (`## Research`) to document the consolidated two-tier Research flow: Tier 1 explorer cards with `+ Add` and lazy-loaded `"Why this line?"` `<details>` previews (`GET /research/bet/preview`), and Tier 2 `GET /research/bet` with the shared *"Why this line is here"* thesis and expanded drivers above visualizations, without redundant *Full player sheet* / *Full game sheet* exit links.
- Updated `docs/reference/routes.md` (`### Research`) to add `GET /research/bet/preview` to the route table and contract prose, update explorer card disclosure behavior, and update `GET /research/bet` to reflect the shared thesis/drivers and removed sheet exit links while keeping standalone `/research/games/{id}` and `/research/players/{espnID}` documented.
- Verified `good-vibes docs lint` passes with 0 errors and zero warnings on the edited docs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
