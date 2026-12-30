# Phase 4 fix note

## Done

- Worded the dock button's accessible name as `legs on the ticket` on shared slips and appended the without-yours effect line when it shows, updating the Co-Op assertion.
- Removed the redundant `stakeLabel` parameter from `buildTicketView`; it now formats `StakeLabel` from `previewStake` beside the profit.
- Dropped the duplicate overflow assertion in `TestDockTileCapAndOverflow` and pinned `TicketView.Hidden` directly.
- Added a Co-Op handler test with only a teammate's legs asserting no dock or tray effect line, plus a `buildTicketView` table test for zero, one, and all viewer legs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- The draft tray still has the two-save controls (`commit-draft-lock` and `commit-draft`) and `Clear draft`; the later draft phase replaces them with one `Save slip` action.

## Commit

fix(ticket): align shared ticket effect labels

The shared-slip dock control hid the without-yours effect from assistive tech and counted teammates' legs as the viewer's own picks. The ticket stake label now derives from the same stake as the profit, and the without-yours cases are pinned in tests.
