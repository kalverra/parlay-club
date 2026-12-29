## Done

- Added `TermTipView`, `glossaryBySlug`, and `termTip(slug, label, from)` in `internal/web/docs.go`, reading directly from `glossaryEntries` and sanitizing `from` via `safeReturnPath`.
- Registered `termTip` in `templateFuncs()` and `term-tip` in `partialFiles` in `internal/web/render.go`.
- Added the reusable `term-tip` `<details>`/`<summary>` partial in `web/templates/partials.html` with a dotted-underline trigger, layman's blurb, example, and `/docs/glossary#term-<slug>` link (degrading to plain `<span>` text for unknown slugs).
- Added `TestTermTipHelper` and `TestTermTipPartialRendersAndEscapes` in `internal/web/docs_test.go`, and expanded `TestDocsGlossaryRendersEveryAnchorAndFilters` in `internal/web/docs_handlers_test.go` to verify all 20 `#term-<slug>` anchors render on `/docs/glossary`.
- Fixed a flaky `FetchedAt` clock-skew bug in `TestResearchBetAndPreviewExactLineAltsAndMultiTDs` (`internal/web/research_test.go`) where calling `time.Now().UTC()` a second time after `seedBetResearchPlayer` could cause `db.CurrentOdds` to drop the seeded DK/FD primary `PASS_YDS` rows and return 404.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Templates in Phases 2–4 can invoke `{{template "term-tip" (termTip "ev" "+EV" "/research")}}` (or pass `""` as the label to use the entry's full `Term`). Remember to use `key-numbers` (plural) for key numbers.
