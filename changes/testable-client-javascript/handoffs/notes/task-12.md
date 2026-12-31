# Task 12: Add `POST /dev/sandbox/publish`

## Done

- Added the sandbox-only `POST /dev/sandbox/publish` route in `cmd/server/sandbox.go`. It re-publishes the current seed's `week:{id}` and `slip:{id}` topics through the live hub and returns `204 No Content` without writing or rebuilding anything.
- Added `TestSandboxPublishSignalsCurrentTopicsWithoutWriting`, which verifies the route requires a signed-in HTMX request, emits both topics, and leaves the seed and row counts untouched.
- Added the publish route to `TestSandboxControlRoutesStayOffOutsideSandbox`, proving it answers `404` outside sandbox mode.

## Deviations

None.

## Open issues

- Task 13 still owns the Phase 5 behavior tests (status render, alive filter apply/remove/persistence, `bye` teardown on a graded slip, publish-driven refetch) and deleting the seven Phase 5 Go source tests, with their rows marked retired in `changes/testable-client-javascript/source-test-map.md`.

## Next-phase notes

- `POST /dev/sandbox/publish` sits behind the normal `RequireUser`, group-scope, and CSRF middleware: send the signed-in sandbox cookies and `HX-Request: true`, and expect `204` with no `HX-Refresh`.
- The route publishes the in-memory seed's current week and slip IDs, which stage switches update along with the rebuilt seed. A behavior test should trigger it after a fresh sandbox boot where the seed is populated.

## Commit

feat(sandbox): add publish route

Browser live-state tests need a way to wake an open page's SSE stream without rebuilding the sandbox. Publishing the current week and slip topics from a dev-only route gives tests a deterministic refetch trigger while leaving the seeded data untouched.
