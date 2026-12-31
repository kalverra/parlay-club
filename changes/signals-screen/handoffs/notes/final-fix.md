## Commit

docs(routes): add the Signals screen's header parent

The header navigation parent table omitted `/slips/{id}/pick/signals` even though the screen back-links to the pick board, or to `/build` on a Build visit. Added the missing row so the route reference matches `signalsPage` and the navigation test.
