# Task 5 notes

## Done

- Pick-board odds and line cells, live game scores and clocks, leg stats and live hit chances, and the parlay's live
  chance now carry stable `data-live-key` attributes in `web/templates/partials.html`.
- `web/static/app.js` snapshots those keys inside the swap target on `htmx:beforeSwap`, then adds `.live-flash` on
  `htmx:afterSwap` only where a key that already existed changed. New keys from another game or filter never flash, and
  a shell swap discards the snapshot instead of flashing the whole page.
- `web/tailwind/input.css` adds an 850ms `live-flash` keyframe that fades `--accent-soft` and an `--accent` outline to
  transparent, with `prefers-reduced-motion: reduce` turning it off. `web/static/app.css` is regenerated.
- `internal/web/slips_test.go` and `pick_test.go` assert the rendered keys, while `static_test.go` asserts the diff
  wiring and the generated CSS animation.
- `docs/concepts/live-updates.md` describes the change flash and its reduced-motion guard.

## Deviations

- The design's example key includes a book segment, but `PickRowView` has no book field. Keys use the row identity
  (`game:market:team:player:side`) plus a `:price` or `:line` suffix; the shared over/under line gets a `pick-line:` key
  on its group.
- The design names one `score:{gameID}` key for scores and clocks. They are separate elements, so the score and the live
  clock each get their own key.
- Matching every pick price span also keyed the highlight-strip odds. That is harmless and gives those values the same
  flash.

## Open issues

- The flash is verified by template and static assertions only; its phone-width feel across the three themes still needs
  a manual look.
- Matching a swap to its snapshot uses the target's `id`. A swap target without an id falls back to no flash rather than
  a guess, so future dynamic cells should keep an id.
- Under reduced motion the animation never fires, so the class removal falls back to a 1-second timer.

## Next-phase notes

- Keep `data-live-key` values stable for a given selection and change only the rendered text. A key that encodes the line
  or price would never diff and would never flash.
- New live values should reuse the existing `leg-stat:`, `leg-prob:`, and `parlay-prob:` prefixes so the client diff and
  tests keep working.
- `liveSwapRoot()` prefers `htmx:afterSwap`'s `detail.elt` because `detail.target` is the detached old node for
  `outerHTML` swaps, which is what the pick board and slip panel use.

## Commit

Flash changed live odds, scores, and stats

Live values changed under the reader with no cue, so a moved line or a new score was easy to miss. A short client-side
diff now highlights only values that existed before the swap and changed, keeping navigation quiet.
