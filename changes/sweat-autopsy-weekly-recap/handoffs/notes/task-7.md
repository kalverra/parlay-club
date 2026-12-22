## Done

- Added `#recap-share-card` with club header (`Group · Week N Recap` and `Sunday Parlay Club`), **Share Recap** button (`data-share-card-image`, `data-share-target="#recap-share-card"`, `data-share-filename="recap-week-{{.WeekID}}.png"`, `data-share-feedback="#recap-share-feedback"`), and `#recap-share-feedback` in `web/templates/recap.html`.
- Extracted `slip-autopsy-body` and wrapped authenticated settled slip autopsies in `#slip-autopsy-share-card` with a **Share Autopsy** button (`data-share-target="#slip-autopsy-share-card"`, `data-share-filename="autopsy-slip-{{.SlipID}}.png"`, `data-share-feedback="#slip-autopsy-share-feedback"`) and `#slip-autopsy-share-feedback` in `web/templates/partials.html`, keeping `InShare` embeds compact without nested capture controls.
- Added handler assertions in `internal/web/recap_test.go` and `internal/web/share_test.go` verifying both `#recap-share-card` and `#slip-autopsy-share-card` exclude personal wagers, forms, `/manage` links, mutation controls, and capture buttons.
- Documented **Share Autopsy** and **Share Recap** in `docs/concepts/slips.md` and `docs/concepts/record-book.md` and trimmed `docs/concepts/record-book.md` back within its 250-line concept doc budget.

## Deviations

None.

## Open issues

None.

## Next-phase notes

All Phase 3 tasks are complete.
