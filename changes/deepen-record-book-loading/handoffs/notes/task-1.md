## Done

- Added `Store.PickEmUsersForGroupSeason` in `internal/db/pickem.go`, using a `UNION` of `group_members` and `pickem_picks` joined with `weeks` to return current members and departed pickers for a group and season in one query, ordered by user ID.
- Added `TestPickEmUsersForGroupSeason` in `internal/db/pickem_test.go` covering active members without picks, departed pickers with multiple picks (deduplicated), cross-season isolation, and cross-group isolation.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`Store.PickEmUsersForGroupSeason(ctx, groupID, season)` is ready for `record.Service.LoadPickEmSeason` in Task 2.
