## Done

- Replaced `BadgeClass` with `DotClass` on `ProtectionAdviceView` in `internal/web/protection.go` so `take`, `borderline`, and `skip` verdicts map to `bg-positive`, `bg-warning`, and `bg-ink-muted` dot accents.
- Updated `#slip-export` in `web/templates/partials.html` to render `.Protection` as a compact neutral-surface (`border-line bg-surface`) single-row wrapping callout with the verdict dot, keeping the sportsbook buttons primary.
- Updated `TestExportCardProtectionAdvice` and added `TestExportCardNonInlineAndFallbackRetainBookDriftAndManualNotes` in `internal/web/export_test.go` to verify the calm protection callout and confirm non-inline (Live mode) and fallback (non-combined) export blocks retain book-attributed drift and manual notes.
- Updated `docs/concepts/export.md` to describe the neutral-surface protection callout, the inline `N line(s) moved since lock` summary, and the fallback/non-inline per-book drift and manual notes.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All Phase 3 tasks are complete; ready for close-out.
