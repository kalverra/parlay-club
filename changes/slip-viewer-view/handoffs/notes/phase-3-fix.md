## Done

- Removed the duplicate DB timing from `siblingSlips`; its caller already times the whole call.
- Simplified `loadGroupWeekOverviews` slip dedupe to append active week slips directly and check recent slips only.
- Documented that only active week views in `loadGroupWeekOverviews` carry reliable games, `Next`, `LiveMode`, and `Revealed`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(web): drop duplicate timing and clarify overview loads

The sibling shortcut already reported its own query time, and the overview loader's view fields are only reliable for the active week.
