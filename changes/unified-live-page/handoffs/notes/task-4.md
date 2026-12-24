## Done

- Updated `docs/concepts/live-updates.md` with the `/live/events` overview diagram, `ServeMany` behavior (deduplicated topics, empty `live-state` + `bye`, continuous live window with live-to-idle wind-down), `/live` client wiring, and slip-scoped `data-live-key` headers, trimming redundant code spans to stay under the concept span budget.
- Updated `docs/concepts/groups.md` to document `/live` as the cross-group view scoped via `group_members` (`ActiveSlipsForUser`) and note that opening a slip switches `pc_group`.
- Updated `docs/concepts/slips.md` to add the cross-group Live page summary covering Co-Op, Single-Player, revealed Versus (House-anchored leaderboard plus viewer's own live games or DNS fallback), and upcoming locked/pre-reveal cards.
- Updated `docs/reference/routes.md` with `GET /live`, `GET /live/panel`, `GET /live/events`, the six-tab bottom bar, and the continuous live-state/bye SSE contract.
- Verified `good-vibes docs lint` passes with 0 errors.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All tasks in the design are complete. Manual 375px phone-viewport verification of the six-tab bottom bar and multi-slip chart overlay toggles remains recommended before closing.
