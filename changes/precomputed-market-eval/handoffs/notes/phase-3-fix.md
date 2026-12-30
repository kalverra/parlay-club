## Done

- Moved `openCacheTestStore`, `seedEvalFixture`, `archiveGameResp`, and `TestEvaluateSlateWithContextCancellation` from `internal/eval/cache_test.go` into `internal/eval/loader_internal_test.go`, then deleted the now-misnamed `cache_test.go`.
- Dropped the unused `time.Time` return from `seedEvalFixture` and removed its trailing `return kickoff`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

`internal/eval/loader_internal_test.go` now owns the shared loader fixture and cancellation test alongside the loader tests.

## Commit

test(eval): Consolidate loader fixture tests into loader_internal_test

`cache_test.go` no longer tested anything in `cache.go`, and `seedEvalFixture` returned a kickoff value its only caller ignored.
