# Task 6: Retarget every Go test that read `static/app.js` to a helper that reads the TypeScript sources, and record which tests each later phase will delete with what replacement

## Done

- Recorded the full retirement map in `changes/testable-client-javascript/source-test-map.md`: all 51 Go tests that
  read client source, the phase that retires each source assertion, the named unit/behavior/template/ESLint replacement,
  and the four tests that split to keep their template or CSS assertions.
- Confirmed no Go test still reads `web/static/app.js` for script text; remaining references are the asset URL check in
  `layout_test.go` and the embedded-asset presence check in `web/embed_test.go`. Both `clientSource(t)` helper copies
  already read the sorted non-test TypeScript sources and stay until Phase 10 removes them.
- Listed the Phase 10 retarget of `TestMinimumTextSizeFloor` and the removal of the source helper copies, plus the
  template/CSS tests that stay untouched.

## Deviations

None.

## Open issues

- `clientSource(t)` is still duplicated as `internal/web/client_source_test.go` (package `web_test`) and
  `internal/web/client_source_internal_test.go` (package `web`); both copies are removed in Phase 10 after the last
  caller from the map is deleted.

## Next-phase notes

- Start each phase from the map's phase section: land every named replacement first, then delete that test's
  source-reading assertions. For split tests, keep the template assertion under the renamed Go test rather than
  deleting the whole function.
- Delete `clientTimingSection` with its last caller in Phase 9 and `engagementSection` with its last caller in Phase 9.
- Phase 10 must fail if any Go test still reads `web/client` or `web/static/app.js` for script text, and must point
  `TestMinimumTextSizeFloor` at `web/client/**/*.ts` without `clientSource`.

## Commit

docs(client): map source-test retirement

The remaining client phases need one place that pairs each Go test reading script source with the test that replaces it. The map keeps every deletion honest so each concern moves with executable coverage instead of dropping a guard.
