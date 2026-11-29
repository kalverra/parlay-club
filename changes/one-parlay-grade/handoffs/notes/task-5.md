# Task 5: Document the one grade

## Done

- `docs/reference/analyzer-rules.md` replaces the Reach cap section with Reach points: the `Rraw` curve, the three
  `V2Config` constants, the slip, standalone-leg, and marginal leg-on-slip charges, and the `Wishful Build` /
  `Scratch-Off` descriptors. The score table now shows Price efficiency, Script, Reach, and Cap per context, and the
  breakdown row order includes `reach` (zero rows included).
- The leg-fit material is rewritten around the one grade: `attachLegFits` overwrites `Letter`, `Score`, and
  `Breakdown`, while `LegFit` keeps only context. `ScoreLeg` still returns the standalone grade for the board, explorer,
  research, and eval bands.
- `docs/concepts/analyzer.md` drops the shown-letter and fit-pill lines, names the one letter per leg and slip, and
  describes the "Slip grade" / "Leg grade" drawer header. It also shrinks from 333 to 289 lint-counted lines, under the
  290-line budget.
- `docs/concepts/slips.md` updates the highlights path, the pick-row pill, the tray pill, and the game-detail fit strip
  to the in-context grade and score.
- `GLOSSARY.md` redefines **Build grade** as the one grade, redefines **Leg fit** as the same components read in context,
  removes **Reach cap**, and drops the cap wording from **Reach** and **On pace**.

## Deviations

- The task named only `analyzer-rules.md`, `analyzer.md`, `slips.md`, and `GLOSSARY.md`. I also fixed the remaining
  stale lines in `docs/reference/odds-math.md`, `docs/concepts/record-book.md`, and `slips.md`'s game-detail section,
  because they still described the Reach-capped shown letter or a fit score.
- To meet the analyzer concept-doc budget I pruned mechanics that the reference doc already owns: the numbered fair-
  reference list became one paragraph, and the prop-model, overlay, model-lean, and offline-eval sections were
  compressed. The "Docs hub and help bubbles" section was removed (its links and `?from=` detail remain in the Docs hub
  concept doc and the Related list), and the Tone section was cut to one sentence.
- `analyzer-rules.md` was pushed back over budget by the new Reach prose, so the Probability provenance bullet lost the
  duplicated `parlay.FormatImpliedReality` sentence, which `docs/reference/odds-math.md` already owns.

## Open issues

- The analyzer guide copy in `internal/web/analyzer.go` (`guidePillars`) still says Reach caps the shown letter. Phase 3
  owns the guide page rewrite.
- `HeaderLabel` at the template call sites still reads "Slip build grade" / "Leg build grade" for the non-drawer
  research breakdown header. It is not the drawer title, which this run already changed.
- The drawer does not render the breakdown rows yet; Phase 3 adds the tappable rows. The docs describe the grade's
  component rows, not a row UI that does not exist.
- `good-vibes docs lint` reports no errors. Its 79 remaining warnings are pre-existing (front-matter fields on old
  runbooks, missing closed dates on ADRs). `rumdl check` still reports pre-existing MD013 reflow warnings across the
  docs tree; every line added here stays under 120 characters.

## Next-phase notes

- Phase 3 should render the breakdown rows in the drawer header block and rewrite `guidePillars` in
  `internal/web/analyzer.go` to describe Reach points instead of the cap.
- When the rows land, update the Layer 2 bullet in `docs/concepts/analyzer.md` and the breakdown paragraph in
  `docs/reference/analyzer-rules.md` to say the drawer shows the rows and their scroll anchors.
- The concept doc is now at its 290-line ceiling (289 counted). Any Phase 3 addition there needs an equal cut or it
  must move to `analyzer-rules.md`, which sits exactly at its own 600-line body limit.

## Commit

Document one grade for legs and slips

The docs still taught a separate fit letter and a Reach cap on the shown letter. Rewriting them around Reach points and
the one in-context grade keeps the reference, concepts, and glossary matching what the analyzer now reports.
