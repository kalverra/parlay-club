## Done

- Bumped `eval.SnapshotVersion` from `v3` to `v4` so persisted market-eval snapshots with old Price tags are invalidated, and pinned `"v4"` in a test; stale fixture payloads now represent `v3`.
- Pinned that Good Price policy rows still print with zero slips in the text report, the eval report, and the market-eval web page, including a zero-slip Good Price row in the web sample report.
- Confirmed replayed settled slips report the new tags through both `replay.BuildRecordGrades` and the Record Book report: measured positive rows earn `Good Price`, measured hold alone stays `Fair Price`, estimated hold stays `Fair Price`, and heavy chalk stays `Rip Off`.
- Updated the affected eval, replay, and web tests, including the Record Book replay-grade report assertions for `Fair Price`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 6 still needs the before/after archive run (`go run ./cmd/eval --db <prod clone> --format text`), reporting tag mix, per-tag ROI, Parlay letter mix, and `Good Price` policy sample counts, and naming any shelf or Parlay letter-band follow-up without tuning constants.
- The new snapshot version is `v4`; any deploy check that prints or reads `eval/market-eval-<SnapshotVersion>/` will now look under `v4`.

## Commit

feat(eval): bump snapshot version to v4

Price tags now rest on measured evidence, so cached market-eval snapshots built under the old tags must be invalidated. The accompanying tests pin the version and prove empty Good Price policy rows still print and replayed Record Book tags follow the new rule.
