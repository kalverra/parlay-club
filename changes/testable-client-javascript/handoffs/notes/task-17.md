# Task 17 note

## Done

- Added behavior tests for search keyboard navigation and active-option focus, adding a leg from search with dialog close, success toast, and dock refresh, and a failed `data-load-once` disclosure retrying once before stopping future requests.
- Deleted `TestAppJSWiresUniversalSearchDialog` and `TestAppJSReadsNavigationTrailMarkup`, and renamed the load-once Go test to `TestTemplatesPinLazyDisclosures` with only its template assertions kept.
- Marked all three Phase 7 rows retired in `changes/testable-client-javascript/source-test-map.md`.
- Verified `npm run typecheck:client`, the 112 client unit tests, `go test -short ./internal/web/ ./web/`, and all 26 behavior tests pass.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Phase 7 Go source-string tests are fully retired; no Phase 7 client source assertions remain.
- The new search-add behavior test adds one leg to the solo draft slip in the sandbox; later tests still open their own scenario first.
- The load-once behavior test uses `Network.setBlockedURLs` for the first failed preview request, then restores the default block list in its `finally` block.

## Commit

test(client): cover search and load-once retries

The last Phase 7 source-string tests pinned client internals instead of proving the browser behavior. Browser tests now prove search keyboard navigation, direct add, and a failed disclosure retry, so those Go assertions can retire.
