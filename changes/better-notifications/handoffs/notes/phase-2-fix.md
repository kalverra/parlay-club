## Done

- Co-Op home counts now cover the whole slip (won legs out of all slip legs, at least members × `LegsPerMember`) while
  Versus counts stay owner-only; updated `ownerHome`, its tests for both modes, and the "After a bust" docs bullet.
- Slip-opened push sends are now timed outside the home page's DB timing window.
- Removed duplicate `notifySlipsOpened` grouping and local delivery/send loops by reusing `Event.GroupID`, `pushDelivery`,
  and `sendDeliveries`, and removed the unreachable empty-members check.
- `createSlip` now goes through the shared `notifySlipsOpened` helper.
- Turned on `friend_pick` for the Versus "skip all picks in" recipient test so a leak would fail it, and dropped the
  misspelled `leggsClean` helper while rewriting the home-count test.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Versus and Co-Op home counts now differ intentionally: Co-Op reports the whole slip's record, Versus reports only the
owner's legs. All tests pass with `go test -short ./...`.

## Commit

fix(push): correct slip alerts and home counts

Co-Op members need the whole slip's home record, not just their own legs, and the review found duplicate grouping and
delivery code plus notification time leaking into DB timing. Consolidating the send paths and fixing the tests keeps the
phase's behavior aligned with the design.
