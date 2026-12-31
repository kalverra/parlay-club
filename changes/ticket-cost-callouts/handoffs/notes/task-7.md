## Done

- Added the `leg-link` partial and compact `leg-visual` size: closed rows show up to three overlapping 20px pictures without jersey numbers (or initials when no photo), a kind symbol, and the short label; opened rows show the sentence, named legs with owners, and the guide link.
- Wired findings and callouts through `leg-link` on the slip panel and tray, moved Note findings to neutral chips beside the cut, added one matching kind symbol after each named leg row, capped visible rows at three counting the callout, and hid extras behind `+N more`.
- Removed the tray's paragraph notes, per-leg finding and Rip Off repeats, and the straight-math line, along with their CSS; the cut receipt's same-game note is now the one place for that point.
- Added the screenshot slip fixture and render tests for one chip plus two rows, matching leg symbols, repeated-row dedupe, the three-row limit, compact initials fallback, teammate owners, and Versus privacy; updated docs and the phone audit now also checks the pick tray at 360/412/448 (96 checks passed across 16 routes).
- Added `Kind` to the analyzer callout so callout rows wear the same symbol family as findings; the grading guide's short-label chips now carry the symbol too.

## Deviations

- The design typed `Callout` without `Kind`; added it (with `book` for Rip Off and `crowded` for bloat) so the analyzer still owns the symbol kind rather than deriving it in templates.
- Note chips are plain neutral spans with a title/aria label, not disclosures, since the design asks for small chips beside the cut and no full sentence until tapped; only leg-link rows open.
- Updated `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` as well as the named `slips.md` and `phone-ui.md`, because their surface descriptions still named paragraph notes and the straight-math line.
- Raised `docs/concepts/slips.md`'s line budget from 940 to 960 with a reason, following the analyzer budget precedent; `good-vibes docs lint` reports zero errors.
- Added the pick-tray route to `scripts/phone-audit.mjs` so the changed tray is checked at all three phone widths going forward.

## Open issues

- On a revealed Versus slip, a finding that names another player's leg is intentionally dropped from the viewer's rows and callout by `ForTicket`; a player whose only conflict crosses tickets gets no callout after reveal.
- `leg-link` opened leg chips still link to `#slip-leg-{id}` even when a Co-Op teammate's leg is not in the tray list, so that anchor may not exist on the tray surface.
- The old `parlay-grade` partial and `ParlayGrade` remain for Phase 6 cleanup.

## Next-phase notes

- Phase 4's Fair Price badge removal should leave `leg-value-pill` and the new leg symbols untouched; the tray summary still renders the Price tag pill until Phase 4 changes it.
- Reusable view types: `LegLinkView` (with `Pics`, `MorePics`, `Callout`), `LintSymbolView`, and `CalloutView` embedding `LegLinkView`; `SlipReviewView` carries `Notes`, `Rows`, and `MoreRows` populated by `finalizeTicketCheck`.
- Render markers: `data-leg-link`, `data-leg-link-detail`, `data-leg-link-leg`, `data-leg-link-legs`, `data-leg-link-more`, `data-leg-link-more-list`, `data-leg-link-more-pics`, `data-note-chip`, `data-leg-symbol`, `data-leg-visual-compact`.
- `PickDockView` no longer has `HasSameGameLegs`/`SlipNotes` and `buildTrayLegs` returns two values; `legVisualsFor` resolves visuals for every visible finding leg via the slip media index.

## Commit

feat(web): render findings as leg-link picture rows

A finding should read as one compact row that opens into its reason and linked legs, not as paragraphs repeated under every leg. The slip panel and tray now share the leg-link rows, Note chips, and per-leg kind symbols, with a three-row cap and the straight-math line removed.
