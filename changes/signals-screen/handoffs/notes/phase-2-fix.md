# Phase 2 fix

## Done

- Showed the no-lines state only while a game in the slip's scope is still upcoming; all-kicked-off and empty scopes now fall through to the signal-empty state.
- Skipped `Hx-Push-Url` on `#signals-body`'s own `board-updated` refetch (`Hx-Trigger: signals-body`) so tray changes do not push history, with test coverage for both pushed and unpushed requests.
- Reused `isBoostField` inside `isSignalsBoardField` so new Boost parameters stay in Signals state and URLs.
- Removed the unused `SignalsBodyView` `SlipID`, `Total`, and `Limit` fields.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(signals): close phase 2 review gaps

The Signals screen now tells the truth when every game has kicked off, and a tray refetch no longer adds a history entry that breaks Back. Boost fields also share one owner so future goals cannot silently drop from the screen.
