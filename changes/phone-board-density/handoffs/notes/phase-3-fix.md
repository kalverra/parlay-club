## Done

- Changed the Live summary strip counts on the page canvas from `text-ink-muted` to `text-page-muted` in `web/templates/partials.html`, and asserted the token in `TestPageCanvasViewsUsePageInkTokens`.
- Changed the wrapped Preview stake chip group from `gap-1.5` to `gap-x-1.5 gap-y-2` so compact-chip `::after` hit areas no longer overlap between wrapped rows.
- Regenerated `web/static/app.css` and verified `go test -short ./...` and `golangci-lint run ./...` stay green.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Keep the `gap-y-2` floor on wrapped `.ui-chip--compact` groups so the `8px` expanded hit areas do not overlap.
- Use page tokens (`text-page-*`) for text placed directly on the page canvas after removing a card or surface background.

## Commit

fix(web): fix live summary contrast and chip hit overlap

The live counts now use the page-canvas ink token, and wrapped compact chip groups keep enough vertical gap that their expanded tap areas no longer collide.
