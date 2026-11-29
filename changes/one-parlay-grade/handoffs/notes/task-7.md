# Task 7: Reword Process vs. Outcome to build wording

## Done

- The four Process vs. Outcome summaries now talk about the build: "Good build, and it paid.", "Good build, didn't
  land. That's variance.", "Shaky build, but it hit.", and "Shaky build, and it didn't land."
- `docs/concepts/record-book.md` and the matching analyzer concept section quote the new summaries and say the stamp
  reads the slip's one pre-kickoff Build grade instead of a price-only process.
- `GLOSSARY.md` redefines **Process vs. Outcome** to read the one grade and adds **Grade breakdown** with the four
  components, signed points, and the sum invariant.
- The analyzer and record web tests now pin the new copy.

## Deviations

- The task named only `docs/concepts/record-book.md`, but `docs/concepts/analyzer.md` quoted the old summaries verbatim.
  I reworded those quotes too so the docs do not contradict the code.
- The design gave build wording for the A–B rows only. I used "Shaky build" for the C–F rows to keep the pair parallel
  ("Good build" / "Shaky build") without turning the stamp into a blocking lecture.

## Open issues

- None.

## Next-phase notes

- Phase 4 starts from a clean UI and docs baseline; the eval report work only needs `PriceBands` and `SlipMonotonic`.
- `docs/concepts/analyzer.md` is still near its line ceiling, so Phase 4's eval-doc addition needs an equal cut or a
  move to `analyzer-rules.md`.
- `good-vibes docs lint` reports 0 errors and the same 79 pre-existing warnings.

## Commit

Reword Process vs. Outcome to build wording

The stamp still described a price process even though it now reads the slip's one build grade. Build wording keeps the
2x2 about the pick's construction and stops calling a fair ticket "fair price" after the grade moved.
