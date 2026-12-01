# Task 6 notes

## Done

- Rewrote `docs/concepts/analyzer.md` around the review: hit chance and its four neutral tints, the Value grade table and
  letters, the Parlay grade rows, sweat pacing, and the construction linter with its 14 rules and fail-soft behavior.
- Documented what the slip panel and pick tray render: two `<details>` pills per leg, the Parlay card with its
  `#construction-review` link, pacing, and the banners, including the tray's own-leg filter and its refresh events.
- Rewrote the slip panel's leg row, the hub's review summary, the tray, the live view, and the grading section in
  `docs/concepts/slips.md`; removed the On pace chip paragraph and the role-chip/signal-pill/drawer copy.
- Changed the `AGENTS.md` tone example to a linter heads-up ("Heads up: favorite and the under. Those two want different
  games").
- Regenerated `docs/llms.txt` from the new front matter; only the Analyzer and Slips summaries changed.

## Deviations

- The docs still describe the old `EngineV2` Build Grade on the board, the highlights strip, the research bet page, and
  the Record Book, because those surfaces have not switched yet. `analyzer.md` keeps a compact Build Grades section so
  the existing `#build-grades-and-3-layer-progressive-disclosure` links in the rules reference and Docs hub still
  resolve.
- `slips.md` was already over its 640-line budget. The new copy was tightened to stay within it.
- The `docs index` regeneration also rewrote the unrelated Deploy summary in `docs/llms.txt`; that line was restored so
  the change stays scoped to the two docs.

## Open issues

- `docs/reference/analyzer-rules.md` still documents the old warnings and `EngineV2`; `analyzer.md` links to it only as
  that older engine's reference. The docs-hub phase should fold in `analyzer.Catalog()` and retire the stale parts.
- `/docs/grading` still renders `RuleDocs()`, so the new value and lint codes are not in the in-app guide yet.
- The slip panel still prints the human `Vegas Implied` percentage beside the new chance pill. The docs describe both
  until a later surface pass removes one.

## Next-phase notes

- When the board and research switch, delete the Build Grades section from `analyzer.md#surfaces-on-the-older-engine`
  and point those surfaces at `ReviewSlip`; the highlights paragraph in `slips.md` moves at the same time.
- When the docs hub renders `Catalog()`, the value, parlay, and lint tables in `analyzer.md` can shrink to links, which
  should free enough lines to describe the new surfaces in more detail.
- `slips.md` has no line headroom left; budget any addition against a removal in the same edit.

## Commit

Document the review on the slip and tray

The concept docs now describe hit chance, Value grades, the Parlay grade, pacing, and the construction linter instead of
the old Build Grade drawer on these surfaces. AGENTS.md shows a linter finding as the tone example so new copy starts
from the advisory banner voice.
