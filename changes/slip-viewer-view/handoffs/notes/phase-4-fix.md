## Done

- `loadLeg` now calls `resolveVisibleLeg` for the single leg lookup, group membership, and `slips.LegVisible` check, then `loadSlip` for active-group handling; the guard allowlist keeps only `resolveVisibleLeg`.
- The route walk now sets `game` and `player_id` alongside the other query values, so `pick/detail` and the research player override actually run.
- The after-reveal walk also asserts the `/research/players/{espnID}` response contains the leg's line.
- Added a test where a signed-in user outside a Co-Op slip's group requests the research player override and does not see the leg's line.
- Updated `ARCHITECTURE.md` to list the full query value set.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(web): share leg guard and deepen route walk

The leg privacy rule lived in both loadLeg and research overrides, and the route walk skipped query keys the handlers actually read. Unifying the guard and seeding those keys makes the leak checks real.
