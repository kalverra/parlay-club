## Done

- Added the `hit-chance` and `combined-chance` glossary entries with `leg`, `leg-implied`, `live`, `combined`, and `combined-implied` context notes, percent examples, and no `AutoLink` phrases.
- Added `TermTipLink` and `TermTipView.Links`, and rendered extra links in `term_tip.html` above the glossary link while leaving cards without links byte-identical.
- Added registry and template tests, plus `/docs/terms.json` context assertions and updated the glossary term counts from 43 to 45.

## Deviations

- The design's context says the glossary has 43 entries; adding the two new entries makes 45, so the existing glossary count assertions in `docs_handlers_test.go` were updated to 45.

## Open issues

None.

## Next-phase notes

- The standalone card path in Task 2 will need to build `TermTipLink` content from the trigger's data attributes; `term_tip.html` currently renders `Links` as plain anchors inside the card body.
- The new entries deliberately have no `AutoLink` phrases, so annotating prose will not pick up "hit chance" or "combined chance" on its own.

## Commit

feat(glossary): add chance badge terms

Chance badges need one plain-language source for both the standalone card and the in-app receipts. Adding the two registry entries with their kind-specific context notes and a link slot on the shared term card lets later phases explain every badge without per-screen copy.
