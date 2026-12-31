## Done

- Dropped the retired `?sig=` parameter from the `GET /slips/{id}/pick/shelf` row in `docs/reference/routes.md`.
- Changed the board signal strip's `aria-label` from "Signal filters" to "Signals" in `web/templates/partials.html` and updated the template assertion in `internal/web/static_test.go`.
- Reworded the `SignalFilter` const comment in `internal/board/board.go` to describe the signals the Signals screen tabs and board chips name, not a removed pick-board filter.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

fix(web): correct Signals chip label and shelf docs

The board's signal chips are now links to the Signals screen, so their label and docs no longer described the retired pick-board filter. The shelf route docs also still listed the ignored `sig` parameter.
