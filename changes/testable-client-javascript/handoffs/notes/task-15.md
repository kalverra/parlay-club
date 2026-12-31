# Task 15: Add Phase 6 behavior tests and retire their Go source tests

## Done

- Added four browser behavior tests in `scripts/client-behavior.test.mjs`: scroll and disclosure open-state preservation across pick swaps, optimistic pick state and revert on rejection, dock pulse on add, and stake-chip sync between the tray sheet and dock.
- Deleted the five Phase 6 source-string Go tests from `internal/web/static_test.go` (`TestAppJSKeepsThePickSlateScroll`, `TestAppJSPreviewStakeSyncsTheDockAndSheet`, `TestAppJSReservesThePickDockHeight`, `TestAppJSOptimisticLegSelection`, and `TestAppJSPulsesConfirmationsAndMarksPendingTaps`).
- Marked all five rows retired in `changes/testable-client-javascript/source-test-map.md`, naming the unit and behavior replacements.
- Verified `mise run client-typecheck`, `client-lint`, `client-format`, and `client-test` pass, along with `go test -short ./internal/web/ ./web/` and the full 23-test `mise run client-behavior` suite.

## Deviations

- The behavior tests and Go test deletions landed with the Task 14 module move in this working tree, so this task required verification and note completion rather than new code changes.

## Open issues

None. Phase 6 client source tests are fully retired.

## Next-phase notes

- The behavior suite leaves the sandbox on the draft or pick-slate state after these tests; later tests should keep opening a scenario first.
- Use `openDraftPick(cdp, { game })` for pick-cell behavior because the shared current slip is already at its leg limit.

## Commit

test(client): cover pick state, dock, and stake behavior

Phase 6 now has executable browser coverage for scroll preservation, optimistic picks, dock pulses, and stake sync, allowing the old Go source-string assertions to be removed.
