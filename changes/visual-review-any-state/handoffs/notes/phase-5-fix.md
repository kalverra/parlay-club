## Done

- Layout text entries now record `wordCount` from the full normalized `rawText` before the 120-character sample cap, and `parseLayout` guards the new field.
- `isSqueezed` uses the measured `wordCount` for the one-word-per-line branch instead of recounting the truncated text sample, so long ordinary paragraphs no longer fire.
- Added a `phone-rules.test.ts` fixture for a paragraph longer than 120 characters rendering several lines at five words per line and asserting it is not squeezed.
- Retained the earlier layout fixes: rendered-rect width fallback for inline boxes, per-entry `inScrollContainer`, separate own and ancestor label facts, and the recorded one-word schedule column failure.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `LayoutText` now includes `wordCount` on every text entry; any new measurement fixtures or guards must include it.
- The recorded solo-week schedule column remains a real `squeezed` finding, so the first audit run should report it and either fix it or list it as an allowance with a reason.

## Commit

fix(scripts): count layout words before text sampling

The squeeze rule compared a word count from the 120-character display sample against the element's full line count, causing long ordinary paragraphs to be flagged as squeezed. Measuring the word count before sampling keeps the rule tied to the real text.
