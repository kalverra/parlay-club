## Done

- Updated `docs/concepts/slips.md` with a **Sharing** section documenting the header **Share** button, `#slip-share-dialog`, `#slip-share-card` (`loadHtml2Canvas()` PNG capture and `navigator.share` / clipboard / download fallbacks), and `GET /s/{token}` Pre-live, Live, and Settled views (bumping `budget.max_lines` from 640 to 665).
- Updated `docs/concepts/access.md` to list `GET /s/{token}` among the public routes outside `RequireUser`, `Scope`, and `kickOnPage`, gated by a 128-bit `share_token` capability secret.
- Updated `docs/reference/routes.md` with `GET /s/{token}` in Middleware and Public routes, plus `EnsureSlipShareToken` and share-sheet behavior under Slips.
- Updated `docs/reference/schema.md` for migration `0027_slip_share_token.sql` (version 27), `slips.share_token`, `idx_slips_share_token`, and bearer-secret conventions.
- Ran `good-vibes docs lint`, passing with 0 errors and no warnings on the updated docs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Document slip sharing, public route, and schema

Living docs now reflect the public read-only share route, header share sheet and card capture flow, and `slips.share_token` migration so future work and reviewers have accurate contracts.
