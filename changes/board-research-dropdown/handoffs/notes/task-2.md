## Done

- Updated `docs/concepts/slips.md` to document that pick-board options and `"Cleanest builds"` / `"Best fits"` highlight rows render a `"Research ▾"` `<details>` disclosure that lazy-loads `GET /research/bet/preview` on first tap (falling back to a direct `"Research →"` link when no preview URL is set).
- Updated `docs/reference/routes.md` under the Pick board section to describe the `bet-research-control` `<details>` disclosure (`hx-trigger="click once"`, `open:basis-full` on phone, fallback to `Research ->`) on pick-board options and `"Top plays in this game"` highlight rows while keeping the file under its 600-line budget.
- Verified with `good-vibes docs lint` that both edited docs have zero errors and zero warnings.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Phase 1 is complete; ready for close-out.

## Commit

Document pick-board inline research dropdown

Keep the living concept and route docs aligned with the pick board's switch from direct research links to the lazy-loaded inline preview disclosure.
