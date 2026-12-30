# Task 2 note

## Done

- Bumped `SnapshotVersion` from `v2` to `v3` in `internal/eval/cache.go`.
- Switched the GCS and file version-mismatch tests to send a `v2` payload and added a direct `v2` decode-miss assertion.
- Rewrote the loader description in `docs/concepts/analyzer.md` to cover roster-first player resolution and merged medians, trimming prose back to the 340-line budget.

## Deviations

None.

## Open issues

- `docs/concepts/analyzer.md` is now exactly at its 340-line budget, so Phase 2 and Phase 3 doc additions will need matching trims.

## Next-phase notes

- `SnapshotVersion` is now `v3`; later phases in this release keep `v3`.
- The pair correlation bullet in `docs/concepts/analyzer.md` still describes the Wilson interval until Phase 2 replaces it.

## Commit

feat(eval): bump snapshot version to v3

Merged prop rows change canonical legs, so older cached reports no longer match the archive. Bumping the version invalidates stale v2 payloads and the docs now describe the roster-first identity resolution behind the change.
